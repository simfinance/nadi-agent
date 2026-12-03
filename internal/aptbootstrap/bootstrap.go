package aptbootstrap

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"nadi-agent/internal/provision"
)

const (
	requestProtocolVersion = 1
	maximumRequestBytes    = 100 << 20
	maximumSourceBytes     = 16 << 10
	maximumKeyringBytes    = 1 << 20
	maximumBootstrapBytes  = 64 << 20
	maximumCommandOutput   = 64 << 10

	packageName    = "nadi-provision-helper"
	helperPath     = "/usr/libexec/nadi/nadi-provision"
	aptGetPath     = "/usr/bin/apt-get"
	dpkgQueryPath  = "/usr/bin/dpkg-query"
	dpkgPath       = "/usr/bin/dpkg"
	sourceListPath = "/etc/apt/sources.list.d/nadi.list"
	keyringPath    = "/usr/share/keyrings/nadi-archive-keyring.gpg"
	listsRoot      = "/var/lib/nadi-apt-bootstrap/lists"
	cacheRoot      = "/var/cache/nadi-apt-bootstrap"
	aptRequestFlag = "--request-stdin"
)

type Request struct {
	ProtocolVersion       int    `json:"protocol_version"`
	ManifestBase64        string `json:"manifest_base64"`
	SignatureBase64       string `json:"signature_base64"`
	BootstrapBinaryBase64 string `json:"bootstrap_binary_base64"`
	KeyringBase64         string `json:"keyring_base64"`
	SourceBase64          string `json:"source_base64"`
}

type Result struct {
	ProtocolVersion int    `json:"protocol_version"`
	Success         bool   `json:"success"`
	PackageName     string `json:"package_name"`
	PackageVersion  string `json:"package_version"`
	Architecture    string `json:"architecture"`
}

type Runner interface {
	Run(context.Context, string, []string, []string) ([]byte, error)
}

type commandRunner struct{}

func (commandRunner) Run(
	ctx context.Context,
	path string,
	args []string,
	environment []string,
) ([]byte, error) {
	command := exec.CommandContext(ctx, path, args...)
	command.Env = environment

	output := &limitedBuffer{}
	command.Stdout = output
	command.Stderr = output

	if err := command.Run(); err != nil {
		return output.Bytes(), fmt.Errorf("%s failed: %w: %s", filepath.Base(path), err, output.String())
	}

	return output.Bytes(), nil
}

type Config struct {
	EffectiveUID   func() int
	VerifyRelease  func([]byte, string) (provision.ReleaseManifest, error)
	ExpectedUID    uint32
	APTUID         uint32
	APTGID         uint32
	SourceList     string
	Keyring        string
	ListsDirectory string
	CacheDirectory string
	AptGet         string
	DpkgQuery      string
	Dpkg           string
	Helper         string
	Runner         Runner
}

type Bootstrap struct {
	config Config
}

func DefaultConfig() Config {
	return Config{
		EffectiveUID: func() int {
			return os.Geteuid()
		},
		ExpectedUID:    0,
		SourceList:     sourceListPath,
		Keyring:        keyringPath,
		ListsDirectory: listsRoot,
		CacheDirectory: cacheRoot,
		AptGet:         aptGetPath,
		DpkgQuery:      dpkgQueryPath,
		Dpkg:           dpkgPath,
		Helper:         helperPath,
		Runner:         commandRunner{},
		VerifyRelease:  provision.VerifySignedRelease,
	}
}

func New(config Config) (*Bootstrap, error) {
	if config.EffectiveUID == nil {
		return nil, errors.New("effective UID provider is required")
	}

	if config.Runner == nil {
		config.Runner = commandRunner{}
	}

	if config.VerifyRelease == nil {
		config.VerifyRelease = provision.VerifySignedRelease
	}

	for name, path := range map[string]string{
		"APT source list": config.SourceList,
		"APT keyring":     config.Keyring,
		"APT lists path":  config.ListsDirectory,
		"APT cache path":  config.CacheDirectory,
		"APT executable":  config.AptGet,
		"dpkg-query":      config.DpkgQuery,
		"dpkg executable": config.Dpkg,
		"gpgv executable": "/usr/bin/gpgv",
		"helper path":     config.Helper,
	} {
		if path == "" || !filepath.IsAbs(path) {
			return nil, fmt.Errorf("%s path must be absolute", name)
		}
	}

	return &Bootstrap{config: config}, nil
}

func (b *Bootstrap) Run(ctx context.Context, input io.Reader) (Result, error) {
	if b.config.EffectiveUID() != 0 {
		return Result{}, errors.New("NADI APT bootstrap must run as root through the fixed sudo authorization")
	}

	request, err := decodeRequest(input)
	if err != nil {
		return Result{}, err
	}

	manifestJSON, err := base64.StdEncoding.DecodeString(request.ManifestBase64)
	if err != nil || len(manifestJSON) == 0 {
		return Result{}, errors.New("signed release manifest payload is invalid")
	}

	manifest, err := b.config.VerifyRelease(manifestJSON, request.SignatureBase64)
	if err != nil {
		return Result{}, fmt.Errorf("verify signed Central release manifest: %w", err)
	}

	if !ValidatePackageVersion(manifest.Version) {
		return Result{}, errors.New("verified release version is not a safe Debian package version")
	}

	artifact, err := provision.SelectReleaseArtifact(manifest, runtime.GOARCH)
	if err != nil {
		return Result{}, err
	}

	bootstrapArtifact, err := provision.SelectHostBootstrapArtifact(manifest, runtime.GOARCH)
	if err != nil {
		return Result{}, err
	}

	bootstrapBinary, err := base64.StdEncoding.DecodeString(request.BootstrapBinaryBase64)
	if err != nil || len(bootstrapBinary) == 0 || len(bootstrapBinary) > maximumBootstrapBytes {
		return Result{}, errors.New("host bootstrap binary payload is invalid")
	}

	keyring, err := base64.StdEncoding.DecodeString(request.KeyringBase64)
	if err != nil || len(keyring) == 0 || len(keyring) > maximumKeyringBytes {
		return Result{}, errors.New("host bootstrap APT keyring payload is invalid")
	}

	source, err := base64.StdEncoding.DecodeString(request.SourceBase64)
	if err != nil || len(source) == 0 || len(source) > maximumSourceBytes {
		return Result{}, errors.New("host bootstrap APT source payload is invalid")
	}

	if err := b.installAPTTrustConfiguration(manifest, bootstrapArtifact, bootstrapBinary, keyring, source); err != nil {
		return Result{}, err
	}

	if err := b.validateAPTTrustConfiguration(); err != nil {
		return Result{}, err
	}

	if err := b.ensureAPTListsDirectory(); err != nil {
		return Result{}, err
	}

	if err := b.rejectHelperDowngrade(ctx, manifest.Version, artifact.Architecture); err != nil {
		return Result{}, err
	}

	environment := []string{
		"PATH=/usr/bin:/bin",
		"LANG=C",
		"LC_ALL=C",
		"DEBIAN_FRONTEND=noninteractive",
		"APT_CONFIG=/dev/null",
	}

	aptOptions := []string{
		"-o", "Dir::Etc::sourcelist=" + b.config.SourceList,
		"-o", "Dir::Etc::sourceparts=-",
		"-o", "Dir::Etc::main=/dev/null",
		"-o", "Dir::Etc::parts=-",
		"-o", "Dir::Etc::preferences=/dev/null",
		"-o", "Dir::Etc::preferencesparts=-",
		"-o", "Dir::State::lists=" + b.config.ListsDirectory,
		"-o", "Dir::Cache::pkgcache=" + filepath.Join(b.config.CacheDirectory, "pkgcache.bin"),
		"-o", "Dir::Cache::srcpkgcache=" + filepath.Join(b.config.CacheDirectory, "srcpkgcache.bin"),
		"-o", "Dir::Cache::archives=" + filepath.Join(b.config.CacheDirectory, "archives"),
	}

	updateArgs := append(append([]string{}, aptOptions...), "update")
	if _, err := b.config.Runner.Run(ctx, b.config.AptGet, updateArgs, environment); err != nil {
		return Result{}, fmt.Errorf("update the isolated NADI APT index: %w", err)
	}

	installArgs := append(append([]string{}, aptOptions...),
		"install",
		"--assume-yes",
		"--no-install-recommends",
		"--no-remove",
		packageName+"="+manifest.Version,
	)
	if _, err := b.config.Runner.Run(ctx, b.config.AptGet, installArgs, environment); err != nil {
		return Result{}, fmt.Errorf("install the exact signed NADI helper package: %w", err)
	}

	if err := b.verifyInstalledPackage(ctx, manifest.Version, artifact, environment); err != nil {
		return Result{}, err
	}

	return Result{
		ProtocolVersion: requestProtocolVersion,
		Success:         true,
		PackageName:     packageName,
		PackageVersion:  manifest.Version,
		Architecture:    artifact.Architecture,
	}, nil
}

func decodeRequest(input io.Reader) (Request, error) {
	if input == nil {
		return Request{}, errors.New("bootstrap request stdin is required")
	}

	content, err := io.ReadAll(io.LimitReader(input, maximumRequestBytes+1))
	if err != nil {
		return Request{}, fmt.Errorf("read bootstrap request: %w", err)
	}

	if len(content) == 0 || len(content) > maximumRequestBytes {
		return Request{}, errors.New("bootstrap request is empty or exceeds the allowed size")
	}

	if err := rejectDuplicateJSONKeys(content); err != nil {
		return Request{}, fmt.Errorf("bootstrap request JSON is ambiguous: %w", err)
	}

	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()

	var request Request
	if err := decoder.Decode(&request); err != nil {
		return Request{}, fmt.Errorf("decode bootstrap request: %w", err)
	}

	if err := ensureJSONEOF(decoder); err != nil {
		return Request{}, fmt.Errorf("bootstrap request has trailing data: %w", err)
	}

	if request.ProtocolVersion != requestProtocolVersion {
		return Request{}, errors.New("unsupported bootstrap request protocol version")
	}

	if request.ManifestBase64 == "" || request.SignatureBase64 == "" ||
		request.BootstrapBinaryBase64 == "" || request.KeyringBase64 == "" || request.SourceBase64 == "" {
		return Request{}, errors.New("bootstrap request is missing signed release or host trust material")
	}

	return request, nil
}

func rejectDuplicateJSONKeys(content []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()

	if err := consumeJSONValue(decoder); err != nil {
		return err
	}

	return ensureJSONEOF(decoder)
}

func consumeJSONValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}

	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}

	switch delimiter {
	case '{':
		seen := make(map[string]struct{})

		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}

			key, ok := keyToken.(string)
			if !ok {
				return errors.New("JSON object key is not a string")
			}

			if _, exists := seen[key]; exists {
				return fmt.Errorf("duplicate JSON key %q", key)
			}

			seen[key] = struct{}{}

			if err := consumeJSONValue(decoder); err != nil {
				return err
			}
		}

		_, err := decoder.Token()
		return err

	case '[':
		for decoder.More() {
			if err := consumeJSONValue(decoder); err != nil {
				return err
			}
		}

		_, err := decoder.Token()
		return err

	default:
		return errors.New("unexpected JSON delimiter")
	}
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any

	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("JSON contains trailing values")
		}

		return err
	}

	return nil
}

func (b *Bootstrap) installAPTTrustConfiguration(
	manifest provision.ReleaseManifest,
	bootstrapArtifact provision.ReleaseArtifact,
	bootstrapBinary []byte,
	keyring []byte,
	source []byte,
) error {
	if err := verifyBytes(bootstrapBinary, bootstrapArtifact.SHA256, "host bootstrap binary payload"); err != nil {
		return err
	}

	executablePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve the running NADI bootstrap executable: %w", err)
	}

	if err := provision.VerifyReleaseArtifact(executablePath, bootstrapArtifact); err != nil {
		return fmt.Errorf("verify the root-owned running NADI bootstrap executable: %w", err)
	}

	if manifest.HostBootstrap == nil {
		return errors.New("Central release manifest does not contain host bootstrap trust assets")
	}

	if err := verifyBytes(keyring, manifest.HostBootstrap.Keyring.SHA256, "APT archive keyring"); err != nil {
		return err
	}

	if err := verifyBytes(source, manifest.HostBootstrap.Source.SHA256, "APT source definition"); err != nil {
		return err
	}

	if err := validateAPTSourceDefinition(source, b.config.Keyring, manifest.Version); err != nil {
		return err
	}

	if err := validateOpenPGPKeyring(keyring); err != nil {
		return err
	}

	if err := atomicRootFile(b.config.Keyring, keyring, 0644, 0); err != nil {
		return fmt.Errorf("install verified NADI APT archive keyring: %w", err)
	}

	if err := atomicRootFile(b.config.SourceList, source, 0644, 0); err != nil {
		return fmt.Errorf("install verified NADI APT source: %w", err)
	}

	return nil
}

func verifyBytes(content []byte, expectedDigest string, label string) error {
	if !regexp.MustCompile(`^[a-f0-9]{64}package aptbootstrap

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"crypto/sha256"
	"encoding/hex"
	"path"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"nadi-agent/internal/provision"
)

const (
	requestProtocolVersion = 1
	maximumRequestBytes    = 2 << 20
	maximumSourceBytes     = 16 << 10
	maximumKeyringBytes    = 1 << 20
	maximumCommandOutput   = 64 << 10

	packageName    = "nadi-provision-helper"
	helperPath     = "/usr/libexec/nadi/nadi-provision"
	aptGetPath     = "/usr/bin/apt-get"
	dpkgQueryPath  = "/usr/bin/dpkg-query"
	dpkgPath       = "/usr/bin/dpkg"
	sourceListPath = "/etc/apt/sources.list.d/nadi.list"
	keyringPath    = "/usr/share/keyrings/nadi-archive-keyring.gpg"
	listsRoot      = "/var/lib/nadi-apt-bootstrap/lists"
	cacheRoot      = "/var/cache/nadi-apt-bootstrap"
	aptRequestFlag = "--request-stdin"
)

type Request struct {
	ProtocolVersion       int    `json:"protocol_version"`
	ManifestBase64        string `json:"manifest_base64"`
	SignatureBase64       string `json:"signature_base64"`
	BootstrapBinaryBase64 string `json:"bootstrap_binary_base64"`
	KeyringBase64         string `json:"keyring_base64"`
	SourceBase64          string `json:"source_base64"`
}

type Result struct {
	ProtocolVersion int    `json:"protocol_version"`
	Success         bool   `json:"success"`
	PackageName     string `json:"package_name"`
	PackageVersion  string `json:"package_version"`
	Architecture    string `json:"architecture"`
}

type Runner interface {
	Run(context.Context, string, []string, []string) ([]byte, error)
}

type commandRunner struct{}

func (commandRunner) Run(
	ctx context.Context,
	path string,
	args []string,
	environment []string,
) ([]byte, error) {
	command := exec.CommandContext(ctx, path, args...)
	command.Env = environment

	output := &limitedBuffer{}
	command.Stdout = output
	command.Stderr = output

	if err := command.Run(); err != nil {
		return output.Bytes(), fmt.Errorf("%s failed: %w: %s", filepath.Base(path), err, output.String())
	}

	return output.Bytes(), nil
}

type Config struct {
	EffectiveUID   func() int
	VerifyRelease  func([]byte, string) (provision.ReleaseManifest, error)
	ExpectedUID    uint32
	APTUID         uint32
	APTGID         uint32
	SourceList     string
	Keyring        string
	ListsDirectory string
	CacheDirectory string
	AptGet         string
	DpkgQuery      string
	Dpkg           string
	Helper         string
	Runner         Runner
}

type Bootstrap struct {
	config Config
}

func DefaultConfig() Config {
	return Config{
		EffectiveUID: func() int {
			return os.Geteuid()
		},
		ExpectedUID:    0,
		SourceList:     sourceListPath,
		Keyring:        keyringPath,
		ListsDirectory: listsRoot,
		CacheDirectory: cacheRoot,
		AptGet:         aptGetPath,
		DpkgQuery:      dpkgQueryPath,
		Dpkg:           dpkgPath,
		Helper:         helperPath,
		Runner:         commandRunner{},
		VerifyRelease:  provision.VerifySignedRelease,
	}
}

func New(config Config) (*Bootstrap, error) {
	if config.EffectiveUID == nil {
		return nil, errors.New("effective UID provider is required")
	}

	if config.Runner == nil {
		config.Runner = commandRunner{}
	}

	if config.VerifyRelease == nil {
		config.VerifyRelease = provision.VerifySignedRelease
	}

	for name, path := range map[string]string{
		"APT source list": config.SourceList,
		"APT keyring":     config.Keyring,
		"APT lists path":  config.ListsDirectory,
		"APT cache path":  config.CacheDirectory,
		"APT executable":  config.AptGet,
		"dpkg-query":      config.DpkgQuery,
		"dpkg executable": config.Dpkg,
		"gpgv executable": "/usr/bin/gpgv",
		"helper path":     config.Helper,
	} {
		if path == "" || !filepath.IsAbs(path) {
			return nil, fmt.Errorf("%s path must be absolute", name)
		}
	}

	return &Bootstrap{config: config}, nil
}

func (b *Bootstrap) Run(ctx context.Context, input io.Reader) (Result, error) {
	if b.config.EffectiveUID() != 0 {
		return Result{}, errors.New("NADI APT bootstrap must run as root through the fixed sudo authorization")
	}

	request, err := decodeRequest(input)
	if err != nil {
		return Result{}, err
	}

	manifestJSON, err := base64.StdEncoding.DecodeString(request.ManifestBase64)
	if err != nil || len(manifestJSON) == 0 {
		return Result{}, errors.New("signed release manifest payload is invalid")
	}

	manifest, err := b.config.VerifyRelease(manifestJSON, request.SignatureBase64)
	if err != nil {
		return Result{}, fmt.Errorf("verify signed Central release manifest: %w", err)
	}

	if !ValidatePackageVersion(manifest.Version) {
		return Result{}, errors.New("verified release version is not a safe Debian package version")
	}

	artifact, err := provision.SelectReleaseArtifact(manifest, runtime.GOARCH)
	if err != nil {
		return Result{}, err
	}

	bootstrapArtifact, err := provision.SelectHostBootstrapArtifact(manifest, runtime.GOARCH)
	if err != nil {
		return Result{}, err
	}

	bootstrapBinary, err := base64.StdEncoding.DecodeString(request.BootstrapBinaryBase64)
	if err != nil || len(bootstrapBinary) == 0 || len(bootstrapBinary) > 64<<20 {
		return Result{}, errors.New("host bootstrap binary payload is invalid")
	}

	keyring, err := base64.StdEncoding.DecodeString(request.KeyringBase64)
	if err != nil || len(keyring) == 0 || len(keyring) > maximumKeyringBytes {
		return Result{}, errors.New("host bootstrap APT keyring payload is invalid")
	}

	source, err := base64.StdEncoding.DecodeString(request.SourceBase64)
	if err != nil || len(source) == 0 || len(source) > maximumSourceBytes {
		return Result{}, errors.New("host bootstrap APT source payload is invalid")
	}

	if err := b.installAPTTrustConfiguration(manifest, bootstrapArtifact, bootstrapBinary, keyring, source); err != nil {
		return Result{}, err
	}

	if err := b.validateAPTTrustConfiguration(); err != nil {
		return Result{}, err
	}

	if err := b.ensureAPTListsDirectory(); err != nil {
		return Result{}, err
	}

	if err := b.rejectHelperDowngrade(ctx, manifest.Version, artifact.Architecture); err != nil {
		return Result{}, err
	}

	environment := []string{
		"PATH=/usr/bin:/bin",
		"LANG=C",
		"LC_ALL=C",
		"DEBIAN_FRONTEND=noninteractive",
		"APT_CONFIG=/dev/null",
	}

	aptOptions := []string{
		"-o", "Dir::Etc::sourcelist=" + b.config.SourceList,
		"-o", "Dir::Etc::sourceparts=-",
		"-o", "Dir::Etc::main=/dev/null",
		"-o", "Dir::Etc::parts=-",
		"-o", "Dir::Etc::preferences=/dev/null",
		"-o", "Dir::Etc::preferencesparts=-",
		"-o", "Dir::State::lists=" + b.config.ListsDirectory,
		"-o", "Dir::Cache::pkgcache=" + filepath.Join(b.config.CacheDirectory, "pkgcache.bin"),
		"-o", "Dir::Cache::srcpkgcache=" + filepath.Join(b.config.CacheDirectory, "srcpkgcache.bin"),
		"-o", "Dir::Cache::archives=" + filepath.Join(b.config.CacheDirectory, "archives"),
	}

	updateArgs := append(append([]string{}, aptOptions...), "update")
	if _, err := b.config.Runner.Run(ctx, b.config.AptGet, updateArgs, environment); err != nil {
		return Result{}, fmt.Errorf("update the isolated NADI APT index: %w", err)
	}

	installArgs := append(append([]string{}, aptOptions...),
		"install",
		"--assume-yes",
		"--no-install-recommends",
		"--no-remove",
		packageName+"="+manifest.Version,
	)
	if _, err := b.config.Runner.Run(ctx, b.config.AptGet, installArgs, environment); err != nil {
		return Result{}, fmt.Errorf("install the exact signed NADI helper package: %w", err)
	}

	if err := b.verifyInstalledPackage(ctx, manifest.Version, artifact, environment); err != nil {
		return Result{}, err
	}

	return Result{
		ProtocolVersion: requestProtocolVersion,
		Success:         true,
		PackageName:     packageName,
		PackageVersion:  manifest.Version,
		Architecture:    artifact.Architecture,
	}, nil
}

func decodeRequest(input io.Reader) (Request, error) {
	if input == nil {
		return Request{}, errors.New("bootstrap request stdin is required")
	}

	content, err := io.ReadAll(io.LimitReader(input, maximumRequestBytes+1))
	if err != nil {
		return Request{}, fmt.Errorf("read bootstrap request: %w", err)
	}

	if len(content) == 0 || len(content) > maximumRequestBytes {
		return Request{}, errors.New("bootstrap request is empty or exceeds the allowed size")
	}

	if err := rejectDuplicateJSONKeys(content); err != nil {
		return Request{}, fmt.Errorf("bootstrap request JSON is ambiguous: %w", err)
	}

	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()

	var request Request
	if err := decoder.Decode(&request); err != nil {
		return Request{}, fmt.Errorf("decode bootstrap request: %w", err)
	}

	if err := ensureJSONEOF(decoder); err != nil {
		return Request{}, fmt.Errorf("bootstrap request has trailing data: %w", err)
	}

	if request.ProtocolVersion != requestProtocolVersion {
		return Request{}, errors.New("unsupported bootstrap request protocol version")
	}

	if request.ManifestBase64 == "" || request.SignatureBase64 == "" ||
		request.BootstrapBinaryBase64 == "" || request.KeyringBase64 == "" || request.SourceBase64 == "" {
		return Request{}, errors.New("bootstrap request is missing signed release or host trust material")
	}

	return request, nil
}

func rejectDuplicateJSONKeys(content []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()

	if err := consumeJSONValue(decoder); err != nil {
		return err
	}

	return ensureJSONEOF(decoder)
}

func consumeJSONValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}

	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}

	switch delimiter {
	case '{':
		seen := make(map[string]struct{})

		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}

			key, ok := keyToken.(string)
			if !ok {
				return errors.New("JSON object key is not a string")
			}

			if _, exists := seen[key]; exists {
				return fmt.Errorf("duplicate JSON key %q", key)
			}

			seen[key] = struct{}{}

			if err := consumeJSONValue(decoder); err != nil {
				return err
			}
		}

		_, err := decoder.Token()
		return err

	case '[':
		for decoder.More() {
			if err := consumeJSONValue(decoder); err != nil {
				return err
			}
		}

		_, err := decoder.Token()
		return err

	default:
		return errors.New("unexpected JSON delimiter")
	}
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any

	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("JSON contains trailing values")
		}

		return err
	}

	return nil
}

).MatchString(expectedDigest) {
		return fmt.Errorf("%s digest is malformed", label)
	}

	digest := sha256.Sum256(content)
	actual := hex.EncodeToString(digest[:])
	if actual != expectedDigest {
		return fmt.Errorf("%s SHA-256 digest does not match the signed Central manifest", label)
	}

	return nil
}

func validateAPTSourceDefinition(content []byte, keyringPath string, version string) error {
	if len(content) == 0 || len(content) > maximumSourceBytes {
		return errors.New("NADI APT source definition is empty or too large")
	}

	channel := "stable"
	if strings.Contains(version, "-") {
		channel = "rc"
	}

	expected := fmt.Sprintf(
		"deb [signed-by=%s] https://simfinance.github.io/nadi-agent/apt %s main\n",
		keyringPath,
		channel,
	)

	if string(content) != expected {
		return errors.New("NADI APT source definition does not match the fixed HTTPS repository and release channel")
	}

	return nil
}

func validateOpenPGPKeyring(content []byte) error {
	if len(content) == 0 || len(content) > maximumKeyringBytes {
		return errors.New("NADI OpenPGP archive keyring is empty or exceeds the allowed size")
	}

	if bytes.Contains(content, []byte("PRIVATE KEY")) ||
		bytes.Contains(content, []byte("BEGIN PGP PRIVATE")) {
		return errors.New("NADI APT keyring must not contain private key material")
	}

	if !bytes.Contains(content, []byte("PGP PUBLIC KEY BLOCK")) &&
		!bytes.HasPrefix(content, []byte{0x99}) &&
		!bytes.HasPrefix(content, []byte{0xc6}) &&
		!bytes.HasPrefix(content, []byte{0x95}) {
		return errors.New("NADI OpenPGP archive keyring does not contain a recognized public-key encoding")
	}

	return nil
}

func atomicRootFile(pathname string, content []byte, mode os.FileMode, expectedUID uint32) error {
	parent := filepath.Dir(pathname)

	if err := validateTrustedParents(parent, expectedUID); err != nil {
		return fmt.Errorf("trusted parent directory validation failed: %w", err)
	}

	metadata, err := os.Lstat(parent)
	if err != nil {
		return err
	}

	if metadata.Mode()&os.ModeSymlink != 0 || !metadata.IsDir() {
		return errors.New("APT trust destination parent must be a real directory")
	}

	temporaryDirectory, err := os.MkdirTemp(parent, ".nadi-trust-")
	if err != nil {
		return err
	}

	defer os.RemoveAll(temporaryDirectory)

	if err := os.Chown(temporaryDirectory, int(expectedUID), 0); err != nil {
		return err
	}

	if err := os.Chmod(temporaryDirectory, 0700); err != nil {
		return err
	}

	temporaryPath := filepath.Join(temporaryDirectory, filepath.Base(pathname))
	file, err := os.OpenFile(temporaryPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}

	if _, err := file.Write(content); err != nil {
		file.Close()
		return err
	}

	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}

	if err := file.Close(); err != nil {
		return err
	}

	if err := os.Chown(temporaryPath, int(expectedUID), 0); err != nil {
		return err
	}

	if err := os.Chmod(temporaryPath, mode); err != nil {
		return err
	}

	if err := os.Rename(temporaryPath, pathname); err != nil {
		return err
	}

	directory, err := os.Open(parent)
	if err != nil {
		return err
	}

	err = directory.Sync()
	directory.Close()

	return err
}

func (b *Bootstrap) validateAPTTrustConfiguration() error {
	if err := validateTrustedFile(b.config.SourceList, b.config.ExpectedUID, maximumSourceBytes); err != nil {
		return fmt.Errorf("NADI APT source is not trusted: %w", err)
	}

	if err := validateTrustedFile(b.config.Keyring, b.config.ExpectedUID, maximumKeyringBytes); err != nil {
		return fmt.Errorf("NADI APT archive keyring is not trusted: %w", err)
	}

	for label, path := range map[string]string{
		"APT executable":  b.config.AptGet,
		"dpkg-query":      b.config.DpkgQuery,
		"dpkg executable": b.config.Dpkg,
	} {
		if err := validateTrustedExecutable(path, b.config.ExpectedUID); err != nil {
			return fmt.Errorf("%s is not trusted: %w", label, err)
		}
	}

	source, err := os.ReadFile(b.config.SourceList)
	if err != nil {
		return fmt.Errorf("read NADI APT source: %w", err)
	}

	activeLines := 0
	for _, line := range strings.Split(string(source), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) != 5 || fields[0] != "deb" {
			return errors.New("NADI APT source must contain exactly one HTTPS binary repository entry")
		}

		if fields[1] != "[signed-by="+b.config.Keyring+"]" {
			return errors.New("NADI APT source must use the dedicated NADI Signed-By keyring")
		}

		repositoryURL, err := url.ParseRequestURI(fields[2])
		if err != nil || repositoryURL.Scheme != "https" || repositoryURL.Host == "" || repositoryURL.User != nil || repositoryURL.RawQuery != "" || repositoryURL.Fragment != "" || fields[3] == "" || fields[4] != "main" {
			return errors.New("NADI APT source must use one credential-free HTTPS main component repository")
		}

		activeLines++
	}

	if activeLines != 1 {
		return errors.New("NADI APT source must contain exactly one active repository entry")
	}

	return nil
}

func (b *Bootstrap) ensureAPTListsDirectory() error {
	if err := ensureRootOwnedDirectory(b.config.ListsDirectory, b.config.ExpectedUID); err != nil {
		return fmt.Errorf("prepare isolated NADI APT index directory: %w", err)
	}

	partialDirectory := filepath.Join(b.config.ListsDirectory, "partial")
	if err := ensureRootOwnedDirectory(b.config.CacheDirectory, b.config.ExpectedUID); err != nil {
		return fmt.Errorf("prepare isolated NADI APT cache directory: %w", err)
	}

	aptUID, aptGID, err := b.aptSandboxIdentity()
	if err != nil {
		return err
	}

	if err := ensureOwnedDirectory(partialDirectory, aptUID, aptGID, b.config.ExpectedUID); err != nil {
		return fmt.Errorf("prepare NADI APT lists partial directory: %w", err)
	}

	archivesDirectory := filepath.Join(b.config.CacheDirectory, "archives")
	if err := ensureRootOwnedDirectory(archivesDirectory, b.config.ExpectedUID); err != nil {
		return fmt.Errorf("prepare isolated NADI APT archive directory: %w", err)
	}

	archivesPartialDirectory := filepath.Join(archivesDirectory, "partial")
	if err := ensureOwnedDirectory(archivesPartialDirectory, aptUID, aptGID, b.config.ExpectedUID); err != nil {
		return fmt.Errorf("prepare NADI APT archive partial directory: %w", err)
	}

	return nil
}

func (b *Bootstrap) rejectHelperDowngrade(ctx context.Context, requestedVersion string, requestedArchitecture string) error {
	environment := []string{
		"PATH=/usr/bin:/bin",
		"LANG=C",
		"LC_ALL=C",
	}

	output, err := b.config.Runner.Run(
		ctx,
		b.config.DpkgQuery,
		[]string{"-W", "-f=${Version}\t${Architecture}", packageName},
		environment,
	)
	if err != nil {
		if isExitCode(err, 1) && strings.Contains(strings.ToLower(string(output)), "no packages found matching") {
			return nil
		}

		return fmt.Errorf("inspect installed NADI helper package version: %w", err)
	}

	installedMetadata := strings.Split(strings.TrimSpace(string(output)), "\t")
	if len(installedMetadata) != 2 || installedMetadata[0] == "" || installedMetadata[1] == "" {
		return errors.New("installed NADI helper package metadata is malformed")
	}

	installedVersion := installedMetadata[0]
	if installedMetadata[1] != requestedArchitecture {
		return errors.New("installed NADI helper architecture does not match the signed Agent release")
	}

	output, err = b.config.Runner.Run(
		ctx,
		b.config.Dpkg,
		[]string{"--compare-versions", installedVersion, "gt", requestedVersion},
		environment,
	)
	if err == nil {
		return fmt.Errorf(
			"refusing to downgrade the installed NADI helper from %s to %s",
			installedVersion,
			requestedVersion,
		)
	}

	if !isExitCode(err, 1) {
		return fmt.Errorf("compare installed and requested NADI helper versions: %w", err)
	}

	return nil
}

func (b *Bootstrap) verifyInstalledPackage(
	ctx context.Context,
	expectedVersion string,
	expectedArtifact provision.ReleaseArtifact,
	environment []string,
) error {
	output, err := b.config.Runner.Run(
		ctx,
		b.config.DpkgQuery,
		[]string{"-W", "-f=${Version}\t${Architecture}", packageName},
		environment,
	)
	if err != nil {
		return fmt.Errorf("verify installed NADI helper package metadata: %w", err)
	}

	fields := strings.Split(strings.TrimSpace(string(output)), "\t")
	if len(fields) != 2 || fields[0] != expectedVersion || fields[1] != expectedArtifact.Architecture {
		return errors.New("installed NADI helper package version or architecture does not match the signed Agent release")
	}

	if err := validateTrustedExecutable(b.config.Helper, b.config.ExpectedUID); err != nil {
		return fmt.Errorf("installed NADI helper executable is not trusted: %w", err)
	}

	metadata, err := os.Lstat(b.config.Helper)
	if err != nil {
		return fmt.Errorf("inspect installed NADI helper executable: %w", err)
	}

	if metadata.Mode().Perm() != 0755 {
		return errors.New("installed NADI helper executable mode must be exactly 0755")
	}

	if err := provision.VerifyReleaseArtifact(b.config.Helper, expectedArtifact); err != nil {
		return fmt.Errorf("installed NADI helper bytes do not match the signed Agent release: %w", err)
	}

	return nil
}

func validateTrustedFile(path string, expectedUID uint32, maximumSize int64) error {
	if err := validateTrustedParents(filepath.Dir(path), expectedUID); err != nil {
		return err
	}

	metadata, err := os.Lstat(path)
	if err != nil {
		return err
	}

	if metadata.Mode()&os.ModeSymlink != 0 || !metadata.Mode().IsRegular() {
		return errors.New("path must be a regular non-symlink file")
	}

	if metadata.Size() < 1 || metadata.Size() > maximumSize {
		return errors.New("file size is outside the allowed limit")
	}

	if stat, ok := metadata.Sys().(*syscall.Stat_t); !ok || stat.Uid != expectedUID {
		return errors.New("file owner does not match the trusted owner")
	}

	if metadata.Mode().Perm()&0022 != 0 {
		return errors.New("file must not be writable by group or other users")
	}

	return nil
}

func validateTrustedExecutable(path string, expectedUID uint32) error {
	if err := validateTrustedFile(path, expectedUID, 64<<20); err != nil {
		return err
	}

	metadata, err := os.Lstat(path)
	if err != nil {
		return err
	}

	if metadata.Mode().Perm()&0111 != 0111 {
		return errors.New("executable must have all execute bits set")
	}

	return nil
}

func validateTrustedParents(path string, expectedUID uint32) error {
	cleanPath := filepath.Clean(path)
	if !filepath.IsAbs(cleanPath) {
		return errors.New("trusted path must be absolute")
	}

	current := string(filepath.Separator)
	for _, segment := range strings.Split(strings.TrimPrefix(cleanPath, string(filepath.Separator)), string(filepath.Separator)) {
		if segment == "" {
			continue
		}

		current = filepath.Join(current, segment)
		metadata, err := os.Lstat(current)
		if err != nil {
			return err
		}

		if metadata.Mode()&os.ModeSymlink != 0 || !metadata.IsDir() {
			return fmt.Errorf("parent %s must be a real directory", current)
		}

		stat, ok := metadata.Sys().(*syscall.Stat_t)
		if !ok || !isTrustedOwner(stat.Uid, expectedUID) {
			return fmt.Errorf("parent %s is not owned by the trusted owner", current)
		}

		if metadata.Mode().Perm()&0022 != 0 {
			return fmt.Errorf("parent %s is writable by group or other users", current)
		}
	}

	return nil
}

func (b *Bootstrap) aptSandboxIdentity() (uint32, uint32, error) {
	if b.config.APTUID != 0 && b.config.APTGID != 0 {
		return b.config.APTUID, b.config.APTGID, nil
	}

	account, err := user.Lookup("_apt")
	if err != nil {
		return 0, 0, fmt.Errorf("lookup the Debian APT sandbox account: %w", err)
	}

	uid, err := strconv.ParseUint(account.Uid, 10, 32)
	if err != nil || uid == 0 {
		return 0, 0, errors.New("Debian APT sandbox account has an invalid UID")
	}

	return uint32(uid), 0, nil
}

func ensureOwnedDirectory(path string, expectedUID uint32, expectedGID uint32, trustedParentUID uint32) error {
	if err := validateTrustedParents(filepath.Dir(path), trustedParentUID); err != nil {
		return err
	}

	metadata, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}

		if err := os.Chown(path, int(expectedUID), int(expectedGID)); err != nil {
			return err
		}

		if err := os.Chmod(path, 0700); err != nil {
			return err
		}

		metadata, err = os.Lstat(path)
	}

	if err != nil {
		return err
	}

	if metadata.Mode()&os.ModeSymlink != 0 || !metadata.IsDir() {
		return errors.New("APT sandbox directory must be a real directory")
	}

	stat, ok := metadata.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != expectedUID || stat.Gid != expectedGID {
		return errors.New("APT sandbox directory owner or group is invalid")
	}

	if metadata.Mode().Perm() != 0700 {
		return errors.New("APT sandbox directory mode must be exactly 0700")
	}

	return nil
}

func ensureRootOwnedDirectory(path string, expectedUID uint32) error {
	cleanPath := filepath.Clean(path)
	if !filepath.IsAbs(cleanPath) {
		return errors.New("directory path must be absolute")
	}

	current := string(filepath.Separator)
	for _, segment := range strings.Split(strings.TrimPrefix(cleanPath, string(filepath.Separator)), string(filepath.Separator)) {
		if segment == "" {
			continue
		}

		current = filepath.Join(current, segment)
		metadata, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(current, 0755); err != nil && !errors.Is(err, os.ErrExist) {
				return err
			}

			metadata, err = os.Lstat(current)
		}

		if err != nil {
			return err
		}

		if metadata.Mode()&os.ModeSymlink != 0 || !metadata.IsDir() {
			return fmt.Errorf("%s must be a real directory", current)
		}

		stat, ok := metadata.Sys().(*syscall.Stat_t)
		if !ok || !isTrustedOwner(stat.Uid, expectedUID) {
			return fmt.Errorf("%s is not owned by the trusted owner", current)
		}

		if metadata.Mode().Perm()&0022 != 0 {
			return fmt.Errorf("%s is writable by group or other users", current)
		}
	}

	return nil
}

type limitedBuffer struct {
	content []byte
}

func (buffer *limitedBuffer) Write(content []byte) (int, error) {
	originalLength := len(content)
	remaining := maximumCommandOutput - len(buffer.content)
	if remaining > 0 {
		if len(content) > remaining {
			content = content[:remaining]
		}
		buffer.content = append(buffer.content, content...)
	}

	return originalLength, nil
}

func (buffer *limitedBuffer) Bytes() []byte {
	return append([]byte(nil), buffer.content...)
}

func (buffer *limitedBuffer) String() string {
	return string(buffer.content)
}

func isTrustedOwner(actualUID uint32, expectedUID uint32) bool {
	return actualUID == 0 || actualUID == expectedUID
}

func ValidatePackageVersion(version string) bool {
	if version == "" || strings.ContainsAny(version, " \t\r\n/") {
		return false
	}

	for _, character := range version {
		if !(character >= '0' && character <= '9') &&
			!(character >= 'A' && character <= 'Z') &&
			!(character >= 'a' && character <= 'z') &&
			!strings.ContainsRune(".+~-", character) {
			return false
		}
	}

	return version[0] >= '0' && version[0] <= '9'
}

func isExitCode(err error, expected int) bool {
	var exitError *exec.ExitError
	return errors.As(err, &exitError) && exitError.ExitCode() == expected
}

package aptbootstrap

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"nadi-agent/internal/provision"
)

type recordedCommand struct {
	path string
	args []string
	env  []string
}

type fakeRunner struct {
	calls        []recordedCommand
	queryCount   int
	version      string
	architecture string
}

func (runner *fakeRunner) Run(
	_ context.Context,
	path string,
	args []string,
	environment []string,
) ([]byte, error) {
	runner.calls = append(runner.calls, recordedCommand{
		path: path,
		args: append([]string{}, args...),
		env:  append([]string{}, environment...),
	})

	if strings.HasSuffix(path, "dpkg-query") {
		runner.queryCount++

		if runner.queryCount == 1 {
			return []byte("dpkg-query: no packages found matching nadi-provision-helper\\n"), exitCodeOne()
		}

		return []byte(runner.version + "\t" + runner.architecture), nil
	}

	return nil, nil
}

func exitCodeOne() error {
	command := exec.Command("/bin/false")
	return command.Run()
}

func TestDecodeRequestRejectsUnknownFields(t *testing.T) {
	request := []byte(`{
		"protocol_version": 1,
		"manifest_base64": "e30=",
		"signature_base64": "c2ln",
		"package_name": "arbitrary-package"
	}`)

	if _, err := decodeRequest(bytes.NewReader(request)); err == nil {
		t.Fatal("expected unknown request field to be rejected")
	}
}

func TestDecodeRequestRejectsDuplicateKeys(t *testing.T) {
	request := []byte(`{
		"protocol_version": 1,
		"protocol_version": 1,
		"manifest_base64": "e30=",
		"signature_base64": "c2ln"
	}`)

	if _, err := decodeRequest(bytes.NewReader(request)); err == nil {
		t.Fatal("expected duplicate request key to be rejected")
	}
}

func TestDecodeRequestRejectsTrailingJSON(t *testing.T) {
	request := []byte(`{"protocol_version":1,"manifest_base64":"e30=","signature_base64":"c2ln"} {}`)

	if _, err := decodeRequest(bytes.NewReader(request)); err == nil {
		t.Fatal("expected trailing JSON value to be rejected")
	}
}

func TestDecodeRequestRejectsUnsupportedProtocol(t *testing.T) {
	request := []byte(`{"protocol_version":2,"manifest_base64":"e30=","signature_base64":"c2ln"}`)

	if _, err := decodeRequest(bytes.NewReader(request)); err == nil {
		t.Fatal("expected unsupported protocol version to be rejected")
	}
}

func TestDecodeRequestRejectsOversizedInput(t *testing.T) {
	input := bytes.NewReader(bytes.Repeat([]byte("x"), maximumRequestBytes+1))

	if _, err := decodeRequest(input); err == nil {
		t.Fatal("expected oversized request to be rejected")
	}
}

func TestDecodeRequestRequiresEverySignedHostBootstrapAsset(t *testing.T) {
	request := Request{
		ProtocolVersion: requestProtocolVersion,
		ManifestBase64:  base64.StdEncoding.EncodeToString([]byte("{}")),
		SignatureBase64: base64.StdEncoding.EncodeToString([]byte("signature")),
	}

	content, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	if _, err := decodeRequest(bytes.NewReader(content)); err == nil {
		t.Fatal("bootstrap request without signed binary, keyring, and source assets must be rejected")
	}
}

func TestValidatePackageVersion(t *testing.T) {
	valid := []string{
		"0.7.6-rc.1",
		"1.2.3",
		"1.2.3+build.4",
		"12.0.0-preview-1",
	}

	for _, version := range valid {
		if !ValidatePackageVersion(version) {
			t.Errorf("expected version %q to be accepted", version)
		}
	}

	invalid := []string{
		"",
		"-1.2.3",
		"1.2.3 package",
		"1.2.3/../../tmp",
		"1.2.3\n--allow-unauthenticated",
		"1.2.3;id",
	}

	for _, version := range invalid {
		if ValidatePackageVersion(version) {
			t.Errorf("expected version %q to be rejected", version)
		}
	}
}

func TestVerifyRunningBootstrapExecutableRejectsTestRunnerBinary(t *testing.T) {
	digest := sha256.Sum256([]byte("not the current executable"))

	err := verifyRunningBootstrapExecutable(provision.ReleaseArtifact{
		SHA256: hex.EncodeToString(digest[:]),
	})
	if err == nil {
		t.Fatal("running executable must not be accepted when its digest differs from the signed artifact")
	}
}

func TestVerifyBootstrapPayloadBeforeInstallingSignedTrustAssets(t *testing.T) {
	root := createTrustedTestDirectory(t)
	expectedUID := uint32(os.Geteuid())

	sourcePath := filepath.Join(root, "nadi.list")
	keyringPath := filepath.Join(root, "nadi-archive-keyring.gpg")
	bootstrapBinary := []byte("signed bootstrap payload")
	keyring := bytes.Repeat([]byte{0x99}, 128)
	source := []byte(fmt.Sprintf(
		"deb [signed-by=%s] https://simfinance.github.io/nadi-agent/apt rc main\n",
		keyringPath,
	))

	bootstrapDigest := sha256.Sum256(bootstrapBinary)
	keyringDigest := sha256.Sum256(keyring)
	sourceDigest := sha256.Sum256(source)

	manifest := provision.ReleaseManifest{
		Version: "0.7.6-rc.1",
		HostBootstrap: &provision.HostBootstrap{
			Keyring: provision.ReleaseAsset{
				Filename: "nadi-archive-keyring.gpg",
				SHA256:   hex.EncodeToString(keyringDigest[:]),
			},
			Source: provision.ReleaseAsset{
				Filename: "nadi.list",
				SHA256:   hex.EncodeToString(sourceDigest[:]),
			},
		},
	}

	artifact := provision.ReleaseArtifact{
		OS:           "linux",
		Architecture: "amd64",
		SHA256:       hex.EncodeToString(bootstrapDigest[:]),
	}

	bootstrap, err := New(Config{
		EffectiveUID:   func() int { return 0 },
		ExpectedUID:    expectedUID,
		SourceList:     sourcePath,
		Keyring:        keyringPath,
		ListsDirectory: filepath.Join(root, "lists"),
		CacheDirectory: filepath.Join(root, "cache"),
		AptGet:         "/usr/bin/apt-get",
		DpkgQuery:      "/usr/bin/dpkg-query",
		Dpkg:           "/usr/bin/dpkg",
		Helper:         filepath.Join(root, "helper"),
	})
	if err != nil {
		t.Fatalf("create bootstrap: %v", err)
	}

	if err := verifyBytes(bootstrapBinary, artifact.SHA256, "host bootstrap binary payload"); err != nil {
		t.Fatalf("verify host bootstrap binary payload: %v", err)
	}

	if err := bootstrap.installAPTTrustConfiguration(
		manifest,
		artifact,
		bootstrapBinary,
		keyring,
		source,
	); err == nil {
		t.Fatal("installAPTTrustConfiguration must independently reject a non-release running executable")
	}
}

func TestInstallAPTTrustConfigurationRejectsChangedBundleAsset(t *testing.T) {
	root := createTrustedTestDirectory(t)
	keyring := bytes.Repeat([]byte{0x99}, 128)
	source := []byte("deb [signed-by=/usr/share/keyrings/nadi-archive-keyring.gpg] https://simfinance.github.io/nadi-agent/apt rc main\n")

	manifest := provision.ReleaseManifest{
		Version: "0.7.6-rc.1",
		HostBootstrap: &provision.HostBootstrap{
			Keyring: provision.ReleaseAsset{SHA256: strings.Repeat("a", 64)},
			Source:  provision.ReleaseAsset{SHA256: strings.Repeat("b", 64)},
		},
	}

	bootstrap, err := New(Config{
		EffectiveUID:   func() int { return 0 },
		ExpectedUID:    uint32(os.Geteuid()),
		SourceList:     filepath.Join(root, "nadi.list"),
		Keyring:        filepath.Join(root, "nadi-archive-keyring.gpg"),
		ListsDirectory: filepath.Join(root, "lists"),
		CacheDirectory: filepath.Join(root, "cache"),
		AptGet:         "/usr/bin/apt-get",
		DpkgQuery:      "/usr/bin/dpkg-query",
		Dpkg:           "/usr/bin/dpkg",
		Helper:         filepath.Join(root, "helper"),
	})
	if err != nil {
		t.Fatalf("create bootstrap: %v", err)
	}

	artifact := provision.ReleaseArtifact{
		OS:           "linux",
		Architecture: "amd64",
		SHA256:       strings.Repeat("c", 64),
	}

	err = bootstrap.installAPTTrustConfiguration(
		manifest,
		artifact,
		[]byte("bootstrap"),
		keyring,
		source,
	)
	if err == nil {
		t.Fatal("changed bundle digest must be rejected")
	}

	if _, err := os.Lstat(bootstrap.config.Keyring); !os.IsNotExist(err) {
		t.Fatal("APT keyring must not be written when a trust asset digest fails")
	}
}

func TestRunRejectsNonRootCallerBeforeReadingRequest(t *testing.T) {
	bootstrap, err := New(Config{
		EffectiveUID: func() int {
			return 1001
		},
		ExpectedUID:    0,
		SourceList:     "/etc/apt/sources.list.d/nadi.list",
		Keyring:        "/usr/share/keyrings/nadi-archive-keyring.gpg",
		ListsDirectory: "/var/lib/nadi-apt-bootstrap/lists",
		CacheDirectory: "/var/cache/nadi-apt-bootstrap",
		AptGet:         "/usr/bin/apt-get",
		DpkgQuery:      "/usr/bin/dpkg-query",
		Dpkg:           "/usr/bin/dpkg",
		Helper:         "/usr/libexec/nadi/nadi-provision",
	})
	if err != nil {
		t.Fatalf("create bootstrap: %v", err)
	}

	if _, err := bootstrap.Run(context.Background(), strings.NewReader("not-json")); err == nil {
		t.Fatal("expected non-root caller to be rejected before request parsing")
	}
}

func TestValidateAPTTrustConfigurationRequiresDedicatedSignedByKeyring(t *testing.T) {
	root := createTrustedTestDirectory(t)
	expectedUID := uint32(os.Geteuid())

	sourcePath := filepath.Join(root, "nadi.list")
	keyringPath := filepath.Join(root, "nadi-archive-keyring.gpg")
	aptGetPath := filepath.Join(root, "apt-get")
	dpkgQueryPath := filepath.Join(root, "dpkg-query")
	dpkgPath := filepath.Join(root, "dpkg")

	writeTrustedTestFile(t, keyringPath, []byte("test-keyring"))
	writeTrustedTestFile(t, aptGetPath, []byte("#!/bin/sh\nexit 0\n"), 0755)
	writeTrustedTestFile(t, dpkgQueryPath, []byte("#!/bin/sh\nexit 0\n"), 0755)
	writeTrustedTestFile(t, dpkgPath, []byte("#!/bin/sh\nexit 0\n"), 0755)
	writeTrustedTestFile(t, sourcePath, []byte("deb https://packages.example.test/nadi stable main\n"))

	bootstrap, err := New(Config{
		EffectiveUID: func() int {
			return 0
		},
		ExpectedUID:    expectedUID,
		SourceList:     sourcePath,
		Keyring:        keyringPath,
		ListsDirectory: filepath.Join(root, "lists"),
		CacheDirectory: filepath.Join(root, "cache"),
		AptGet:         aptGetPath,
		DpkgQuery:      dpkgQueryPath,
		Dpkg:           dpkgPath,
		Helper:         filepath.Join(root, "helper"),
	})
	if err != nil {
		t.Fatalf("create bootstrap: %v", err)
	}

	if err := bootstrap.validateAPTTrustConfiguration(); err == nil {
		t.Fatal("expected repository without the dedicated Signed-By keyring to be rejected")
	}
}

func TestVerifyBytesRejectsMismatch(t *testing.T) {
	content := []byte("trusted asset")
	digest := sha256.Sum256(content)
	expected := hex.EncodeToString(digest[:])

	if err := verifyBytes(content, expected, "test asset"); err != nil {
		t.Fatalf("expected matching digest: %v", err)
	}

	if err := verifyBytes(content, strings.Repeat("a", 64), "test asset"); err == nil {
		t.Fatal("expected mismatched digest to be rejected")
	}
}

func TestValidateAPTSourceDefinitionAcceptsOnlyFixedRCAndStableSources(t *testing.T) {
	if err := validateAPTSourceDefinition(
		[]byte("deb [signed-by=/usr/share/keyrings/nadi-archive-keyring.gpg] https://simfinance.github.io/nadi-agent/apt rc main\n"),
		"/usr/share/keyrings/nadi-archive-keyring.gpg",
		"0.7.6-rc.1",
	); err != nil {
		t.Fatalf("valid RC source rejected: %v", err)
	}

	if err := validateAPTSourceDefinition(
		[]byte("deb [signed-by=/usr/share/keyrings/nadi-archive-keyring.gpg] https://simfinance.github.io/nadi-agent/apt stable main\n"),
		"/usr/share/keyrings/nadi-archive-keyring.gpg",
		"0.7.6",
	); err != nil {
		t.Fatalf("valid stable source rejected: %v", err)
	}

	invalid := []string{
		"deb [trusted=yes] https://simfinance.github.io/nadi-agent/apt rc main\n",
		"deb [signed-by=/tmp/key.gpg] https://simfinance.github.io/nadi-agent/apt rc main\n",
		"deb [signed-by=/usr/share/keyrings/nadi-archive-keyring.gpg] http://simfinance.github.io/nadi-agent/apt rc main\n",
		"deb [signed-by=/usr/share/keyrings/nadi-archive-keyring.gpg] https://evil.example/nadi-agent/apt rc main\n",
		"deb [signed-by=/usr/share/keyrings/nadi-archive-keyring.gpg] https://simfinance.github.io/nadi-agent/apt stable main\n",
	}

	for _, source := range invalid {
		if err := validateAPTSourceDefinition([]byte(source), "/usr/share/keyrings/nadi-archive-keyring.gpg", "0.7.6-rc.1"); err == nil {
			t.Errorf("expected invalid RC source to be rejected: %q", source)
		}
	}
}

func TestValidateAPTSourceDefinitionRejectsAdditionalLines(t *testing.T) {
	content := []byte("deb [signed-by=/usr/share/keyrings/nadi-archive-keyring.gpg] https://simfinance.github.io/nadi-agent/apt rc main\n# extra\n")

	if err := validateAPTSourceDefinition(content, "/usr/share/keyrings/nadi-archive-keyring.gpg", "0.7.6-rc.1"); err == nil {
		t.Fatal("additional source definition lines must be rejected")
	}
}

func TestInstallAPTTrustConfigurationRejectsUntrustedDigests(t *testing.T) {
	root := createTrustedTestDirectory(t)
	keyringPath := filepath.Join(root, "nadi-archive-keyring.gpg")
	sourcePath := filepath.Join(root, "nadi.list")
	keyring := bytes.Repeat([]byte{0x99}, 128)
	source := []byte("deb [signed-by=" + keyringPath + "] https://simfinance.github.io/nadi-agent/apt rc main\n")

	bootstrap, err := New(Config{
		EffectiveUID:   func() int { return 0 },
		ExpectedUID:    0,
		SourceList:     sourcePath,
		Keyring:        keyringPath,
		ListsDirectory: filepath.Join(root, "lists"),
		CacheDirectory: filepath.Join(root, "cache"),
		AptGet:         "/usr/bin/apt-get",
		DpkgQuery:      "/usr/bin/dpkg-query",
		Dpkg:           "/usr/bin/dpkg",
		Helper:         filepath.Join(root, "helper"),
	})
	if err != nil {
		t.Fatalf("create bootstrap: %v", err)
	}

	manifest := provision.ReleaseManifest{
		Version: "0.7.6-rc.1",
		HostBootstrap: &provision.HostBootstrap{
			Keyring: provision.ReleaseAsset{SHA256: strings.Repeat("a", 64)},
			Source:  provision.ReleaseAsset{SHA256: strings.Repeat("b", 64)},
		},
	}

	artifact := provision.ReleaseArtifact{
		SHA256: strings.Repeat("c", 64),
	}

	if err := bootstrap.installAPTTrustConfiguration(manifest, artifact, []byte("binary"), keyring, source); err == nil {
		t.Fatal("untrusted bootstrap digest must be rejected")
	}

	if _, err := os.Lstat(keyringPath); !os.IsNotExist(err) {
		t.Fatal("keyring must not be written when the bundle digest is invalid")
	}
}

func TestAtomicRootFileWritesExpectedModeAndContent(t *testing.T) {
	root := createTrustedTestDirectory(t)
	parent := filepath.Join(root, "trusted")
	if err := os.Mkdir(parent, 0755); err != nil {
		t.Fatalf("create parent: %v", err)
	}

	path := filepath.Join(parent, "nadi.list")
	content := []byte("trusted content\n")
	if err := atomicRootFile(path, content, 0644, uint32(os.Geteuid())); err != nil {
		t.Fatalf("atomic write: %v", err)
	}

	actual, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}

	if !bytes.Equal(actual, content) {
		t.Fatal("atomic write content mismatch")
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat file: %v", err)
	}

	if info.Mode().Perm() != 0644 {
		t.Fatalf("file mode = %04o, want 0644", info.Mode().Perm())
	}
}

func createTrustedTestDirectory(t *testing.T) string {
	t.Helper()

	directory, err := os.MkdirTemp(".", "nadi-apt-bootstrap-test-")
	if err != nil {
		t.Fatalf("create test directory: %v", err)
	}

	absolute, err := filepath.Abs(directory)
	if err != nil {
		t.Fatalf("resolve test directory: %v", err)
	}

	t.Cleanup(func() {
		_ = os.RemoveAll(absolute)
	})

	return absolute
}

func writeTrustedTestFile(t *testing.T, path string, content []byte, modes ...os.FileMode) {
	t.Helper()

	mode := os.FileMode(0644)
	if len(modes) == 1 {
		mode = modes[0]
	}

	if err := os.WriteFile(path, content, mode); err != nil {
		t.Fatalf("write test file %s: %v", path, err)
	}

	if err := os.Chmod(path, mode); err != nil {
		t.Fatalf("chmod test file %s: %v", path, err)
	}
}

func containsArgument(arguments []string, expected string) bool {
	for _, argument := range arguments {
		if argument == expected {
			return true
		}
	}

	return false
}

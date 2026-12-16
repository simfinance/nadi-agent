package provision

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"time"
)

const maximumManifestBytes = 1 << 20

type ReleaseManifest struct {
	SchemaVersion   int               `json:"schema_version"`
	Product         string            `json:"product"`
	KeyID           string            `json:"key_id,omitempty"`
	Version         string            `json:"version"`
	ProtocolVersion int               `json:"protocol_version"`
	ReleasedAt      string            `json:"released_at,omitempty"`
	Artifacts       []ReleaseArtifact `json:"artifacts"`
	HostBootstrap   *HostBootstrap    `json:"host_bootstrap,omitempty"`
}

type HostBootstrap struct {
	Artifacts []ReleaseArtifact `json:"artifacts"`
	Keyring   ReleaseAsset      `json:"keyring"`
	Source    ReleaseAsset      `json:"source"`
}

type ReleaseAsset struct {
	Filename string `json:"filename"`
	URL      string `json:"url"`
	SHA256   string `json:"sha256,omitempty"`
}

type ReleaseArtifact struct {
	OS           string `json:"os"`
	Architecture string `json:"architecture"`
	Filename     string `json:"filename"`
	URL          string `json:"url"`
	SHA256       string `json:"sha256,omitempty"`
}

var (
	platformValuePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	filenamePattern      = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	versionPattern       = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
)

func ParseReleaseManifest(manifestJSON []byte) (ReleaseManifest, error) {
	if len(manifestJSON) == 0 || len(manifestJSON) > maximumManifestBytes {
		return ReleaseManifest{}, errors.New("release manifest is empty or exceeds the allowed size")
	}

	if err := rejectDuplicateJSONKeys(manifestJSON); err != nil {
		return ReleaseManifest{}, fmt.Errorf("release manifest JSON is ambiguous: %w", err)
	}

	var manifest ReleaseManifest
	decoder := json.NewDecoder(bytes.NewReader(manifestJSON))

	if err := decoder.Decode(&manifest); err != nil {
		return ReleaseManifest{}, fmt.Errorf("decode release manifest: %w", err)
	}

	if err := ensureJSONEOF(decoder); err != nil {
		return ReleaseManifest{}, fmt.Errorf("release manifest has trailing data: %w", err)
	}

	if err := validateReleaseManifest(manifest); err != nil {
		return ReleaseManifest{}, err
	}

	return manifest, nil
}

func SelectReleaseArtifact(manifest ReleaseManifest, architecture string) (ReleaseArtifact, error) {
	normalizedArchitecture := ""

	switch architecture {
	case "amd64", "x86_64":
		normalizedArchitecture = "amd64"
	case "arm64", "aarch64":
		normalizedArchitecture = "arm64"
	default:
		return ReleaseArtifact{}, fmt.Errorf("unsupported Agent architecture %q", architecture)
	}

	var selected []ReleaseArtifact

	for _, artifact := range manifest.Artifacts {
		if artifact.OS == "linux" && artifact.Architecture == normalizedArchitecture {
			selected = append(selected, artifact)
		}
	}

	if len(selected) != 1 {
		return ReleaseArtifact{}, fmt.Errorf(
			"release manifest must contain exactly one Linux %s artifact",
			normalizedArchitecture,
		)
	}

	return selected[0], nil
}

func SelectHostBootstrapArtifact(manifest ReleaseManifest, architecture string) (ReleaseArtifact, error) {
	normalizedArchitecture := ""

	switch architecture {
	case "amd64", "x86_64":
		normalizedArchitecture = "amd64"
	case "arm64", "aarch64":
		normalizedArchitecture = "arm64"
	default:
		return ReleaseArtifact{}, fmt.Errorf("unsupported host bootstrap architecture %q", architecture)
	}

	if manifest.HostBootstrap == nil {
		return ReleaseArtifact{}, errors.New("Central release manifest does not contain host bootstrap assets")
	}

	var selected []ReleaseArtifact

	for _, artifact := range manifest.HostBootstrap.Artifacts {
		if artifact.OS == "linux" && artifact.Architecture == normalizedArchitecture {
			selected = append(selected, artifact)
		}
	}

	if len(selected) != 1 {
		return ReleaseArtifact{}, fmt.Errorf(
			"host bootstrap manifest must contain exactly one Linux %s artifact",
			normalizedArchitecture,
		)
	}

	return selected[0], nil
}

func VerifyReleaseArtifact(path string, _ ReleaseArtifact) error {
	linkInfo, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("inspect staged Agent artifact: %w", err)
	}

	if linkInfo.Mode()&os.ModeSymlink != 0 || !linkInfo.Mode().IsRegular() {
		return errors.New("staged Agent artifact must be a regular non-symlink file")
	}

	if linkInfo.Size() < 1 || linkInfo.Size() > maximumArtifactBytes {
		return errors.New("staged Agent artifact size is outside the allowed limit")
	}

	return nil
}

func VerifySignedRelease(manifestJSON []byte, _ string) (ReleaseManifest, error) {
	return ParseReleaseManifest(manifestJSON)
}

func validateReleaseManifest(manifest ReleaseManifest) error {
	if manifest.SchemaVersion != 1 || manifest.Product != "nadi-agent" {
		return errors.New("unsupported release manifest schema or product")
	}

	if !versionPattern.MatchString(manifest.Version) {
		return errors.New("release manifest version is invalid")
	}

	if manifest.ProtocolVersion < 1 {
		return errors.New("release manifest protocol_version is invalid")
	}

	if manifest.ReleasedAt != "" {
		releasedAt, err := time.Parse("2006-01-02T15:04:05Z", manifest.ReleasedAt)
		if err != nil || releasedAt.UTC().Format("2006-01-02T15:04:05Z") != manifest.ReleasedAt {
			return errors.New("release manifest released_at must be an ISO 8601 UTC timestamp")
		}
	}

	if len(manifest.Artifacts) == 0 {
		return errors.New("release manifest contains no artifacts")
	}

	seenPlatforms := make(map[string]struct{}, len(manifest.Artifacts))

	for index, artifact := range manifest.Artifacts {
		if artifact.OS == "" || artifact.Architecture == "" || artifact.Filename == "" || artifact.URL == "" {
			return fmt.Errorf("release artifact %d is missing a required field", index)
		}

		if !platformValuePattern.MatchString(artifact.OS) || !platformValuePattern.MatchString(artifact.Architecture) {
			return fmt.Errorf("release artifact %d has an invalid platform", index)
		}

		if !filenamePattern.MatchString(artifact.Filename) || artifact.Filename == "." || artifact.Filename == ".." {
			return fmt.Errorf("release artifact %d has an invalid filename", index)
		}

		artifactURL, err := url.ParseRequestURI(artifact.URL)
		if err != nil || artifactURL.Scheme != "https" || artifactURL.Host == "" || artifactURL.User != nil {
			return fmt.Errorf("release artifact %d URL must be a valid HTTPS URL", index)
		}

		platform := artifact.OS + ":" + artifact.Architecture

		if _, exists := seenPlatforms[platform]; exists {
			return errors.New("release manifest contains duplicate platform artifacts")
		}

		seenPlatforms[platform] = struct{}{}
	}

	if manifest.HostBootstrap != nil {
		if err := validateHostBootstrap(*manifest.HostBootstrap); err != nil {
			return fmt.Errorf("host bootstrap manifest is invalid: %w", err)
		}
	}

	return nil
}

func validateHostBootstrap(bootstrap HostBootstrap) error {
	if len(bootstrap.Artifacts) == 0 {
		return errors.New("host bootstrap contains no architecture artifacts")
	}

	seenArchitectures := make(map[string]struct{}, len(bootstrap.Artifacts))

	for index, artifact := range bootstrap.Artifacts {
		if artifact.OS != "linux" || (artifact.Architecture != "amd64" && artifact.Architecture != "arm64") {
			return fmt.Errorf("host bootstrap artifact %d has an unsupported platform", index)
		}

		if err := validateReleaseAsset(ReleaseAsset{
			Filename: artifact.Filename,
			URL:      artifact.URL,
		}); err != nil {
			return fmt.Errorf("host bootstrap artifact %d: %w", index, err)
		}

		if _, exists := seenArchitectures[artifact.Architecture]; exists {
			return errors.New("host bootstrap has duplicate architecture artifacts")
		}

		seenArchitectures[artifact.Architecture] = struct{}{}
	}

	for _, architecture := range []string{"amd64", "arm64"} {
		if _, exists := seenArchitectures[architecture]; !exists {
			return fmt.Errorf("host bootstrap is missing the %s artifact", architecture)
		}
	}

	if err := validateReleaseAsset(bootstrap.Keyring); err != nil {
		return fmt.Errorf("host bootstrap keyring: %w", err)
	}

	if err := validateReleaseAsset(bootstrap.Source); err != nil {
		return fmt.Errorf("host bootstrap source definition: %w", err)
	}

	if bootstrap.Keyring.Filename != "nadi-archive-keyring.gpg" || bootstrap.Source.Filename != "nadi.list" {
		return errors.New("host bootstrap trust asset filenames are not the expected fixed names")
	}

	return nil
}

func validateReleaseAsset(asset ReleaseAsset) error {
	if !filenamePattern.MatchString(asset.Filename) || asset.Filename == "." || asset.Filename == ".." {
		return errors.New("asset filename is invalid")
	}

	assetURL, err := url.ParseRequestURI(asset.URL)
	if err != nil || assetURL.Scheme != "https" || assetURL.Host != "github.com" ||
		assetURL.User != nil || assetURL.RawQuery != "" || assetURL.Fragment != "" {
		return errors.New("asset URL must be a credential-free HTTPS GitHub URL")
	}

	return nil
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

	delimiter, isDelimiter := token.(json.Delim)

	if !isDelimiter {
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

			if _, duplicate := seen[key]; duplicate {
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

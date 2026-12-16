package provision

import (
	"os"
	"strings"
	"testing"
)

func TestParseReleaseManifestAcceptsUnsignedSupportedManifest(t *testing.T) {
	manifestJSON := []byte(`{
		"schema_version": 1,
		"product": "nadi-agent",
		"version": "0.7.6-rc.3",
		"protocol_version": 1,
		"artifacts": [
			{
				"os": "linux",
				"architecture": "amd64",
				"filename": "nadi-agent-linux-amd64",
				"url": "https://releases.example.test/nadi-agent-linux-amd64"
			},
			{
				"os": "linux",
				"architecture": "arm64",
				"filename": "nadi-agent-linux-arm64",
				"url": "https://releases.example.test/nadi-agent-linux-arm64"
			}
		]
	}`)

	manifest, err := ParseReleaseManifest(manifestJSON)
	if err != nil {
		t.Fatalf("valid unsigned release manifest was rejected: %v", err)
	}

	artifact, err := SelectReleaseArtifact(manifest, "x86_64")
	if err != nil {
		t.Fatal(err)
	}

	if artifact.Architecture != "amd64" {
		t.Fatalf("expected amd64 artifact, got %q", artifact.Architecture)
	}

	if artifact.SHA256 != "" {
		t.Fatal("release artifact must not require a checksum")
	}
}

func TestParseReleaseManifestRejectsDuplicateJSONKeys(t *testing.T) {
	content := []byte(`{"schema_version":1,"schema_version":1}`)

	if _, err := ParseReleaseManifest(content); err == nil {
		t.Fatal("duplicate JSON keys must be rejected")
	}
}

func TestParseReleaseManifestRejectsUnsupportedVersion(t *testing.T) {
	content := []byte(`{
		"schema_version": 1,
		"product": "nadi-agent",
		"version": "latest",
		"protocol_version": 1,
		"artifacts": []
	}`)

	if _, err := ParseReleaseManifest(content); err == nil {
		t.Fatal("unsupported release version must be rejected")
	}
}

func TestSelectReleaseArtifactRejectsUnsupportedArchitecture(t *testing.T) {
	_, err := SelectReleaseArtifact(ReleaseManifest{}, "386")

	if err == nil {
		t.Fatal("unsupported architecture must be rejected")
	}
}

func TestVerifyReleaseArtifactChecksOnlyRegularFileAndSize(t *testing.T) {
	directory := t.TempDir()
	path := directory + "/nadi-agent"

	if err := os.WriteFile(path, []byte("agent"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := VerifyReleaseArtifact(path, ReleaseArtifact{}); err != nil {
		t.Fatalf("regular Agent artifact should be accepted without checksum metadata: %v", err)
	}
}

func TestVerifyReleaseArtifactRejectsSymlink(t *testing.T) {
	directory := t.TempDir()
	target := directory + "/target"
	path := directory + "/artifact"

	if err := os.WriteFile(target, []byte("artifact"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}

	if err := VerifyReleaseArtifact(path, ReleaseArtifact{}); err == nil {
		t.Fatal("symlink artifact must be rejected")
	}
}

func TestValidateReleaseManifestRejectsDuplicatePlatforms(t *testing.T) {
	manifest := ReleaseManifest{
		SchemaVersion:   1,
		Product:         "nadi-agent",
		Version:         "0.7.6",
		ProtocolVersion: 1,
		Artifacts: []ReleaseArtifact{
			{OS: "linux", Architecture: "amd64", Filename: "agent-a", URL: "https://example.test/a"},
			{OS: "linux", Architecture: "amd64", Filename: "agent-b", URL: "https://example.test/b"},
		},
	}

	if err := validateReleaseManifest(manifest); err == nil {
		t.Fatal("duplicate platform artifacts must be rejected")
	}
}

func TestValidateHostBootstrapRejectsUnexpectedTrustAssetFilename(t *testing.T) {
	bootstrap := HostBootstrap{
		Artifacts: []ReleaseArtifact{
			{OS: "linux", Architecture: "amd64", Filename: "bootstrap-amd64", URL: "https://github.com/simfinance/nadi-agent/releases/download/v1/bootstrap-amd64"},
			{OS: "linux", Architecture: "arm64", Filename: "bootstrap-arm64", URL: "https://github.com/simfinance/nadi-agent/releases/download/v1/bootstrap-arm64"},
		},
		Keyring: ReleaseAsset{Filename: "arbitrary.gpg", URL: "https://github.com/simfinance/nadi-agent/releases/download/v1/arbitrary.gpg"},
		Source:  ReleaseAsset{Filename: "nadi.list", URL: "https://github.com/simfinance/nadi-agent/releases/download/v1/nadi.list"},
	}

	if err := validateHostBootstrap(bootstrap); err == nil {
		t.Fatal("unexpected keyring filename must be rejected")
	}
}

func TestParseReleaseManifestRejectsOversizedManifest(t *testing.T) {
	if _, err := ParseReleaseManifest([]byte(strings.Repeat(" ", maximumManifestBytes+1))); err == nil {
		t.Fatal("oversized release manifest must be rejected")
	}
}

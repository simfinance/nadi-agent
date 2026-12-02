package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nadi-agent/internal/provision"
)

func TestFormatReleaseMetadataUsesTabDelimitedFields(t *testing.T) {
	manifest := provision.ReleaseManifest{
		Version: "1.2.3",
	}
	artifact := provision.ReleaseArtifact{
		Architecture: "amd64",
		Filename:     "nadi-agent-linux-amd64",
		SHA256:       strings.Repeat("a", 64),
	}

	got := formatReleaseMetadata(manifest, artifact)
	want := "1.2.3\tamd64\tnadi-agent-linux-amd64\t" + strings.Repeat("a", 64) + "\n"

	if got != want {
		t.Fatalf("formatReleaseMetadata() = %q, want %q", got, want)
	}
}

func TestReadRegularFileAcceptsRegularFile(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "manifest.json")
	want := []byte("{\"schema_version\":1}")

	if err := os.WriteFile(path, want, 0600); err != nil {
		t.Fatal(err)
	}

	got, err := readRegularFile(path, 1024)
	if err != nil {
		t.Fatalf("readRegularFile() rejected a regular file: %v", err)
	}

	if string(got) != string(want) {
		t.Fatalf("readRegularFile() = %q, want %q", got, want)
	}
}

func TestReadRegularFileRejectsRelativePath(t *testing.T) {
	if _, err := readRegularFile("manifest.json", 1024); err == nil {
		t.Fatal("readRegularFile() accepted a relative path")
	}
}

func TestReadRegularFileRejectsSymlink(t *testing.T) {
	directory := t.TempDir()
	target := filepath.Join(directory, "target")
	path := filepath.Join(directory, "manifest.json")

	if err := os.WriteFile(target, []byte("manifest"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}

	if _, err := readRegularFile(path, 1024); err == nil {
		t.Fatal("readRegularFile() accepted a symlink")
	}
}

func TestReadRegularFileRejectsDirectory(t *testing.T) {
	directory := t.TempDir()

	if _, err := readRegularFile(directory, 1024); err == nil {
		t.Fatal("readRegularFile() accepted a directory")
	}
}

func TestReadRegularFileRejectsEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty")

	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := readRegularFile(path, 1024); err == nil {
		t.Fatal("readRegularFile() accepted an empty file")
	}
}

func TestReadRegularFileRejectsOversizedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large")

	if err := os.WriteFile(path, []byte("12345"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := readRegularFile(path, 4); err == nil {
		t.Fatal("readRegularFile() accepted a file larger than its limit")
	}
}

func TestReadRegularFileRejectsNonPositiveLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input")

	if err := os.WriteFile(path, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := readRegularFile(path, 0); err == nil {
		t.Fatal("readRegularFile() accepted a non-positive size limit")
	}
}

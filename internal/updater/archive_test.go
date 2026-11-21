// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type archiveEntry struct {
	name     string
	mode     int64
	body     string
	typeflag byte
	linkname string
}

func TestVerifySHA256(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	filename := filepath.Join(dir, "archive.tar.gz")
	content := []byte("hello go")
	if err := os.WriteFile(filename, content, 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	sum := sha256.Sum256(content)
	expected := hex.EncodeToString(sum[:])

	if err := verifySHA256(filename, expected); err != nil {
		t.Fatalf("verifySHA256() error = %v", err)
	}
	if err := verifySHA256(filename, "0000000000000000000000000000000000000000000000000000000000000000"); err == nil {
		t.Fatal("verifySHA256() error = nil, want mismatch")
	}
	if err := verifySHA256(filename, "not-a-checksum"); err == nil {
		t.Fatal("verifySHA256() error = nil, want invalid metadata error")
	}
}

func TestExtractTarGz(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks on Windows requires additional privileges")
	}

	archive := makeArchive(t, []archiveEntry{
		{name: "go/", mode: 0o755, typeflag: tar.TypeDir},
		{name: "go/bin/", mode: 0o755, typeflag: tar.TypeDir},
		{name: "go/bin/go", mode: 0o755, body: "#!/bin/sh\necho go version go9.9.9 linux/amd64\n", typeflag: tar.TypeReg},
		{name: "go/bin/go-link", mode: 0o777, typeflag: tar.TypeSymlink, linkname: "go"},
		{name: "README", mode: 0o644, body: "read me\n", typeflag: tar.TypeReg},
	})

	destination := t.TempDir()
	if err := extractTarGz(context.Background(), archive, destination); err != nil {
		t.Fatalf("extractTarGz() error = %v", err)
	}

	content, err := os.ReadFile(filepath.Join(destination, "go", "bin", "go"))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(content) != "#!/bin/sh\necho go version go9.9.9 linux/amd64\n" {
		t.Fatalf("extracted content = %q", content)
	}

	info, err := os.Stat(filepath.Join(destination, "go", "bin", "go"))
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("extracted mode = %o, want 755", info.Mode().Perm())
	}

	target, err := os.Readlink(filepath.Join(destination, "go", "bin", "go-link"))
	if err != nil {
		t.Fatalf("Readlink() error = %v", err)
	}
	if target != "go" {
		t.Fatalf("symlink target = %q, want %q", target, "go")
	}
}

func TestExtractTarGzRejectsTraversal(t *testing.T) {
	t.Parallel()

	archive := makeArchive(t, []archiveEntry{
		{name: "../evil", mode: 0o644, body: "nope", typeflag: tar.TypeReg},
	})

	destination := t.TempDir()
	if err := extractTarGz(context.Background(), archive, destination); err == nil {
		t.Fatal("extractTarGz() error = nil, want traversal error")
	}
	if _, err := os.Stat(filepath.Join(destination, "..", "evil")); !os.IsNotExist(err) {
		t.Fatalf("traversal file exists or stat failed unexpectedly: %v", err)
	}
}

func makeArchive(t *testing.T, entries []archiveEntry) string {
	t.Helper()

	var buffer bytes.Buffer
	compressed := gzip.NewWriter(&buffer)
	writer := tar.NewWriter(compressed)

	for _, entry := range entries {
		header := &tar.Header{
			Name:     entry.name,
			Mode:     entry.mode,
			Typeflag: entry.typeflag,
			Linkname: entry.linkname,
			Size:     int64(len(entry.body)),
		}
		if entry.typeflag != tar.TypeReg {
			header.Size = 0
		}
		if err := writer.WriteHeader(header); err != nil {
			t.Fatalf("WriteHeader() error = %v", err)
		}
		if entry.body != "" {
			if _, err := writer.Write([]byte(entry.body)); err != nil {
				t.Fatalf("Write() error = %v", err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("tar Close() error = %v", err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatalf("gzip Close() error = %v", err)
	}

	filename := filepath.Join(t.TempDir(), "archive.tar.gz")
	if err := os.WriteFile(filename, buffer.Bytes(), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return filename
}

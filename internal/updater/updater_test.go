// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRunInstallsToolchain(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test archive uses a Unix shell script")
	}

	archivePath := makeArchive(t, []archiveEntry{
		{name: "go/", mode: 0o755, typeflag: tar.TypeDir},
		{name: "go/bin/", mode: 0o755, typeflag: tar.TypeDir},
		{
			name:     "go/bin/go",
			mode:     0o755,
			body:     "#!/bin/sh\necho go version go9.9.9 linux/amd64\n",
			typeflag: tar.TypeReg,
		},
	})
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	sum := sha256.Sum256(archive)
	checksum := hex.EncodeToString(sum[:])

	const filename = "go9.9.9.linux-amd64.tar.gz"
	feed, err := json.Marshal([]release{
		{
			Version: "go9.9.9",
			Stable:  true,
			Files: []releaseFile{
				{
					Filename: filename,
					OS:       "linux",
					Arch:     "amd64",
					Version:  "go9.9.9",
					SHA256:   checksum,
					Size:     int64(len(archive)),
					Kind:     "archive",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/dl":
			if _, err := writer.Write(feed); err != nil {
				t.Errorf("write feed: %v", err)
			}
		case "/dl/" + filename:
			if _, err := writer.Write(archive); err != nil {
				t.Errorf("write archive: %v", err)
			}
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	workdir := t.TempDir()
	t.Chdir(workdir)
	target := filepath.Join(t.TempDir(), "go")

	var stdout, stderr bytes.Buffer
	u := &updater{
		opts: options{
			assumeYes:  true,
			force:      true,
			want:       "go9.9.9",
			goroot:     target,
			osOverride: "linux",
			arch:       "amd64",
		},
		in:             strings.NewReader(""),
		out:            &stdout,
		errOut:         &stderr,
		client:         server.Client(),
		releasesURL:    server.URL + "/dl?mode=json",
		releasesURLAll: server.URL + "/dl?mode=json&include=all",
		downloadBase:   server.URL + "/dl",
	}

	code, err := u.run(context.Background())
	if err != nil {
		t.Fatalf("run() error = %v\nstderr:\n%s", err, stderr.String())
	}
	if code != 0 {
		t.Fatalf("run() code = %d, want 0", code)
	}

	content, err := os.ReadFile(filepath.Join(target, "bin", "go"))
	if err != nil {
		t.Fatalf("ReadFile(installed binary) error = %v", err)
	}
	if !strings.Contains(string(content), "go9.9.9") {
		t.Fatalf("installed binary content = %q", content)
	}
	if _, err := os.Stat(filepath.Join(workdir, filename)); err != nil {
		t.Fatalf("downloaded archive was not kept: %v", err)
	}
	if !strings.Contains(stdout.String(), "Installed: go version go9.9.9 linux/amd64") {
		t.Fatalf("stdout missing install report:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "Done. Run 'go version' to confirm.") {
		t.Fatalf("stdout missing completion message:\n%s", stdout.String())
	}
}

func TestRunHelp(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"--help"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("Run() code = %d, want 0", code)
	}
	if stdout.String() != usageText {
		t.Fatalf("Run() help output = %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("Run() stderr = %q, want empty", stderr.String())
	}
}

func TestRunInvalidOption(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"--bogus"}, strings.NewReader(""), &stdout, &stderr)
	if code != 2 {
		t.Fatalf("Run() code = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "unknown option: --bogus") {
		t.Fatalf("Run() stderr = %q", stderr.String())
	}
}

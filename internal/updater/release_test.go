// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import "testing"

func TestSelectRelease(t *testing.T) {
	t.Parallel()

	releases := []release{
		{
			Version: "go1.29rc1",
			Stable:  false,
			Files: []releaseFile{
				{Filename: "go1.29rc1.linux-amd64.tar.gz", OS: "linux", Arch: "amd64", Kind: "archive"},
			},
		},
		{
			Version: "go1.28.1",
			Stable:  true,
			Files: []releaseFile{
				{Filename: "go1.28.1.darwin-arm64.tar.gz", OS: "darwin", Arch: "arm64", Kind: "archive"},
			},
		},
		{
			Version: "go1.28.0",
			Stable:  true,
			Files: []releaseFile{
				{Filename: "go1.28.0.linux-amd64.tar.gz", OS: "linux", Arch: "amd64", Kind: "archive"},
				{Filename: "go1.28.0.linux-amd64.zip", OS: "linux", Arch: "amd64", Kind: "installer"},
			},
		},
	}

	tests := []struct {
		name     string
		os       string
		arch     string
		want     string
		filename string
		ok       bool
	}{
		{name: "latest stable for platform", os: "linux", arch: "amd64", filename: "go1.28.0.linux-amd64.tar.gz", ok: true},
		{name: "other platform", os: "darwin", arch: "arm64", filename: "go1.28.1.darwin-arm64.tar.gz", ok: true},
		{name: "pinned pre-release", os: "linux", arch: "amd64", want: "go1.29rc1", filename: "go1.29rc1.linux-amd64.tar.gz", ok: true},
		{name: "pinned missing", os: "linux", arch: "amd64", want: "go1.20.0"},
		{name: "platform missing", os: "plan9", arch: "amd64"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, ok := selectRelease(releases, test.os, test.arch, test.want)
			if ok != test.ok {
				t.Fatalf("selectRelease() ok = %v, want %v", ok, test.ok)
			}
			if got.Filename != test.filename {
				t.Fatalf("selectRelease() filename = %q, want %q", got.Filename, test.filename)
			}
		})
	}
}

// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import "testing"

func TestVersionCmp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		left  string
		right string
		want  int
	}{
		{left: "1.27.4", right: "1.27.4", want: 0},
		{left: "go1.27.4", right: "1.27.4", want: 0},
		{left: "1.9", right: "1.10", want: -1},
		{left: "1.27", right: "1.27.0", want: 0},
		{left: "1.27.1", right: "1.27", want: 1},
		{left: "1.28rc1", right: "1.27.9", want: 1},
		{left: "devel", right: "1.27.4", want: -1},
	}

	for _, test := range tests {
		t.Run(test.left+"_"+test.right, func(t *testing.T) {
			t.Parallel()

			if got := versionCmp(test.left, test.right); got != test.want {
				t.Fatalf("versionCmp(%q, %q) = %d, want %d", test.left, test.right, got, test.want)
			}
		})
	}
}

func TestValidNumericVersion(t *testing.T) {
	t.Parallel()

	tests := map[string]bool{
		"":          true,
		"1.27.4":    true,
		"1.28rc1":   false,
		"devel":     false,
		"1.27.4.1":  true,
		"1.27.4\n":  false,
		"1.27.4-x":  false,
		"1.27.4.1x": false,
	}

	for version, want := range tests {
		t.Run(version, func(t *testing.T) {
			t.Parallel()

			if got := validNumericVersion(version); got != want {
				t.Fatalf("validNumericVersion(%q) = %v, want %v", version, got, want)
			}
		})
	}
}

func TestHumanSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		bytes int64
		want  string
	}{
		{bytes: 0, want: "0 B"},
		{bytes: 1023, want: "1023 B"},
		{bytes: 1024, want: "1.0 KB"},
		{bytes: 70680823, want: "67.4 MB"},
		{bytes: 1024 * 1024 * 1024, want: "1.0 GB"},
	}

	for _, test := range tests {
		if got := humanSize(test.bytes); got != test.want {
			t.Fatalf("humanSize(%d) = %q, want %q", test.bytes, got, test.want)
		}
	}
}

// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"errors"
	"testing"
)

func TestParseArgs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want options
	}{
		{
			name: "defaults",
			args: nil,
			want: options{},
		},
		{
			name: "short flags",
			args: []string{"-c", "-n", "-y", "-f"},
			want: options{checkOnly: true, dryRun: true, assumeYes: true, force: true},
		},
		{
			name: "long flags",
			args: []string{"--check", "--dry-run", "--yes", "--force"},
			want: options{checkOnly: true, dryRun: true, assumeYes: true, force: true},
		},
		{
			name: "separate values",
			args: []string{"--version", "1.26.11", "--goroot", "/opt/go/", "--os", "darwin", "--arch", "arm64"},
			want: options{want: "go1.26.11", goroot: "/opt/go", osOverride: "darwin", arch: "arm64"},
		},
		{
			name: "equals values",
			args: []string{"--version=go1.26.11", "--goroot=/opt/go///", "--os=freebsd", "--arch=amd64"},
			want: options{want: "go1.26.11", goroot: "/opt/go", osOverride: "freebsd", arch: "amd64"},
		},
		{
			name: "empty version",
			args: []string{"--version="},
			want: options{},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseArgs(test.args)
			if err != nil {
				t.Fatalf("parseArgs() error = %v", err)
			}
			if got != test.want {
				t.Fatalf("parseArgs() = %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestParseArgsErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "unknown", args: []string{"--bogus"}},
		{name: "positional", args: []string{"install"}},
		{name: "version missing", args: []string{"--version"}},
		{name: "goroot missing", args: []string{"--goroot"}},
		{name: "os missing", args: []string{"--os"}},
		{name: "arch missing", args: []string{"--arch"}},
		{name: "unsafe goroot", args: []string{"--goroot", "/"}},
		{name: "empty goroot", args: []string{"--goroot", "///"}},
		{name: "boolean value", args: []string{"--check=true"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if _, err := parseArgs(test.args); err == nil {
				t.Fatal("parseArgs() error = nil, want error")
			}
		})
	}
}

func TestParseArgsHelp(t *testing.T) {
	t.Parallel()

	for _, arg := range []string{"-h", "--help"} {
		if _, err := parseArgs([]string{arg}); !errors.Is(err, errHelp) {
			t.Fatalf("parseArgs(%q) error = %v, want errHelp", arg, err)
		}
	}
}

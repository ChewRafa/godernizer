// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"errors"
	"fmt"
	"strings"
)

var errHelp = errors.New("help requested")

type options struct {
	checkOnly  bool
	dryRun     bool
	assumeYes  bool
	force      bool
	want       string
	goroot     string
	osOverride string
	arch       string
}

func parseArgs(args []string) (options, error) {
	var opts options

	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, value, hasValue := strings.Cut(arg, "=")

		switch name {
		case "-h", "--help":
			if hasValue {
				return options{}, fmt.Errorf("unknown option: %s (try --help)", arg)
			}
			return options{}, errHelp
		case "-c", "--check":
			if hasValue {
				return options{}, fmt.Errorf("unknown option: %s (try --help)", arg)
			}
			opts.checkOnly = true
		case "-n", "--dry-run":
			if hasValue {
				return options{}, fmt.Errorf("unknown option: %s (try --help)", arg)
			}
			opts.dryRun = true
		case "-y", "--yes":
			if hasValue {
				return options{}, fmt.Errorf("unknown option: %s (try --help)", arg)
			}
			opts.assumeYes = true
		case "-f", "--force":
			if hasValue {
				return options{}, fmt.Errorf("unknown option: %s (try --help)", arg)
			}
			opts.force = true
		case "--version", "--goroot", "--os", "--arch":
			if !hasValue {
				remaining := args[i+1:]
				if len(remaining) == 0 {
					return options{}, fmt.Errorf("%s needs an argument", name)
				}
				value = remaining[0]
				i++
			}
			switch name {
			case "--version":
				opts.want = value
			case "--goroot":
				opts.goroot = value
			case "--os":
				opts.osOverride = value
			case "--arch":
				opts.arch = value
			}
		default:
			return options{}, fmt.Errorf("unknown option: %s (try --help)", arg)
		}
	}

	if opts.want != "" && !strings.HasPrefix(opts.want, "go") {
		opts.want = "go" + opts.want
	}

	if opts.goroot != "" {
		opts.goroot = strings.TrimRight(opts.goroot, "/")
		if opts.goroot == "" || opts.goroot == "/" {
			return options{}, fmt.Errorf("refusing to use unsafe GOROOT: '%s'", opts.goroot)
		}
	}

	return opts, nil
}

const usageText = `Usage: godernizer [options]

Checks https://go.dev/dl/ for the latest stable Go release and installs it for
this machine's operating system and architecture.

Options:
  -c, --check          Only report status; do not download or install.
                       Exit codes: 0 = up to date, 1 = update available,
                       2 = error.
  -n, --dry-run        Download and verify the archive, but do not install.
  -y, --yes            Do not ask for confirmation.
  -f, --force          Reinstall even if the installed version is current.
      --version VER    Install a specific version (e.g. 1.26.11 or go1.26.11)
                       instead of the latest stable one.
      --goroot DIR     Install into DIR (default: /usr/local/go).
      --os OS          Override OS detection (linux, darwin, freebsd, ...).
      --arch ARCH      Override architecture detection (amd64, arm64, ...).
  -h, --help           Show this help and exit.

The archive's SHA-256 checksum is verified against the official release
metadata before anything is installed. The previous toolchain is moved aside
during the swap and restored automatically if the new one cannot be put in
place.

Examples:
  godernizer --check
  godernizer
  godernizer --version 1.26.11 -y
  godernizer --goroot "$HOME/.local/go" -y
`

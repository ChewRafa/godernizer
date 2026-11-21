# godernizer

`godernizer` keeps the Go toolchain on a machine up to date. It checks the
official <https://go.dev/dl/> release feed, selects the archive for the current
operating system and architecture (or a pinned version), verifies the SHA-256
checksum, and installs it with automatic rollback if the swap fails.

This repository contains the Go implementation under `cmd/godernizer` and
`internal/updater`.

## Features

- Detects the installed Go version and compares it with the latest stable release
- Supports `linux`, `darwin`, `freebsd`, `netbsd`, `openbsd`, `dragonfly`,
  `solaris`/`illumos`, and `aix`
- Supports `amd64`, `arm64`, `386`, `armv6l`, `ppc64le`, `ppc64`, `s390x`,
  `riscv64`, and `loong64`
- Verifies the official SHA-256 checksum before installing
- Reuses a previously downloaded archive when its checksum still matches
- Extracts beside the target and swaps it into place atomically
- Restores the previous toolchain if the swap fails
- Uses `sudo` only when the target directory is not writable
- Provides `--check` and `--dry-run` modes for scripts and CI

## Requirements

- Go 1.25 or newer to build
- `sudo` only when installing into a directory the current user cannot write
- `df` for the optional free-space check

The implementation uses the standard library for HTTP, JSON, SHA-256, and
`.tar.gz` extraction, so `curl`, `wget`, `awk`, `tar`, and checksum tools are
not required at runtime.

## Build

```sh
make build
./bin/godernizer --help
```

Or run it directly:

```sh
go run ./cmd/godernizer --check
```

## Install

```sh
make install
```

Install into a user-owned prefix instead:

```sh
make install PREFIX="$HOME/.local"
```

Use `DESTDIR` for packaging:

```sh
make install DESTDIR=/tmp/package-root PREFIX=/usr
```

## Usage

```sh
godernizer --check          # report only; exit 1 if an update is available
godernizer                  # ask, then install
godernizer -y               # install without confirmation
godernizer --dry-run -y     # download and verify, change nothing
godernizer --version 1.27.4 -y
godernizer --goroot "$HOME/.local/go" -y
```

Run `godernizer --help` for the full option list.

### Exit codes

| Code | Meaning |
|---|---|
| `0` | Success, already up to date, or no action needed |
| `1` | `--check` found an available update |
| `2` | Invalid arguments, network error, checksum mismatch, or install failure |

## Development

```sh
make help       # list targets
make fmt        # format Go sources
make lint       # run golangci-lint
make test       # run tests with the race detector
make test-cover # run tests and print coverage
make check      # fmt-check, tidy-check, vet, lint, test, build
make clean      # remove build and coverage artifacts
```

`make test` uses `gotestsum` when it is installed and falls back to `go test`.
The module path is currently `example.com/godernizer`; change it in `go.mod` and
the import in `cmd/godernizer/main.go` if you publish the project elsewhere.

## Project layout

```text
cmd/godernizer/       command entry point
internal/updater/    CLI, platform detection, release selection, download,
                     verification, extraction, install, and rollback
```

## License

This project is licensed under the GNU General Public License, version 3 or
later. See [LICENSE](LICENSE) for the full text.

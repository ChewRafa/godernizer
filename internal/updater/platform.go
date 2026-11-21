// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"fmt"
	"runtime"
)

func detectOS(override string) (string, error) {
	if override != "" {
		return override, nil
	}

	switch runtime.GOOS {
	case "linux", "darwin", "freebsd", "netbsd", "openbsd", "dragonfly", "solaris", "illumos", "aix":
		return runtime.GOOS, nil
	case "windows":
		return "", fmt.Errorf("windows is not supported by this program (Go ships a .zip there); use the MSI installer from https://go.dev/dl/")
	default:
		return "", fmt.Errorf("unsupported operating system: %s (use --os to override)", runtime.GOOS)
	}
}

func detectArch(override string) (string, error) {
	if override != "" {
		return override, nil
	}

	switch runtime.GOARCH {
	case "amd64", "arm64", "386", "ppc64le", "ppc64", "s390x", "riscv64", "loong64":
		return runtime.GOARCH, nil
	case "arm":
		// The official 32-bit ARM archive is ARMv6-compatible and also runs on
		// ARMv7 and ARMv8 boards.
		return "armv6l", nil
	default:
		return "", fmt.Errorf("unsupported architecture: %s (use --arch to override)", runtime.GOARCH)
	}
}

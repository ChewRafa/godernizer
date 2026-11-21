// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"fmt"
	"strconv"
	"strings"
)

// versionCmp returns -1, 0 or 1 when a is older than, equal to, or newer than
// b. It ignores a leading "go" and any non-numeric suffix.
func versionCmp(a, b string) int {
	left := numericParts(a)
	right := numericParts(b)
	length := max(len(left), len(right))

	for i := range length {
		var x, y int
		if i < len(left) {
			x = left[i]
		}
		if i < len(right) {
			y = right[i]
		}
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
	}
	return 0
}

func numericParts(version string) []int {
	version = strings.TrimPrefix(version, "go")

	end := len(version)
	for i, r := range version {
		if (r < '0' || r > '9') && r != '.' {
			end = i
			break
		}
	}
	version = version[:end]
	if version == "" {
		return nil
	}

	parts := strings.Split(version, ".")
	numbers := make([]int, 0, len(parts))
	for _, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil {
			number = 0
		}
		numbers = append(numbers, number)
	}
	return numbers
}

func validNumericVersion(version string) bool {
	if version == "" {
		return true
	}
	for _, r := range version {
		if (r < '0' || r > '9') && r != '.' {
			return false
		}
	}
	return true
}

func humanSize(bytes int64) string {
	units := [...]string{"B", "KB", "MB", "GB", "TB"}
	size := float64(bytes)
	unit := 0
	for size >= 1024 && unit < len(units)-1 {
		size /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d %s", bytes, units[unit])
	}
	return fmt.Sprintf("%.1f %s", size, units[unit])
}

// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func verifySHA256(filename, expected string) error {
	expected = strings.ToLower(expected)
	if len(expected) != sha256.Size*2 || !isHex(expected) {
		return fmt.Errorf("release metadata has an invalid checksum for %s", filename)
	}

	file, err := os.Open(filename)
	if err != nil {
		return fmt.Errorf("open %s for checksum: %w", filename, err)
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return fmt.Errorf("checksum %s: %w", filename, err)
	}

	actual := hex.EncodeToString(hash.Sum(nil))
	if actual != expected {
		return fmt.Errorf("checksum mismatch for %s\n  expected: %s\n  actual:   %s", filename, expected, actual)
	}
	return nil
}

func isHex(value string) bool {
	for _, r := range value {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func extractTarGz(ctx context.Context, archivePath, destination string) error {
	archive, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open archive %s: %w", archivePath, err)
	}
	defer archive.Close()

	compressed, err := gzip.NewReader(archive)
	if err != nil {
		return fmt.Errorf("open gzip stream: %w", err)
	}
	defer compressed.Close()

	root, err := os.OpenRoot(destination)
	if err != nil {
		return fmt.Errorf("open staging directory %s: %w", destination, err)
	}
	defer root.Close()

	reader := tar.NewReader(compressed)
	for {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("extract archive: %w", err)
		}

		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read archive: %w", err)
		}

		name, err := safeArchiveName(header.Name)
		if err != nil {
			return err
		}
		if name == "" {
			continue
		}

		mode := header.FileInfo().Mode().Perm()
		switch header.Typeflag {
		case tar.TypeDir:
			if mode == 0 {
				mode = 0o755
			}
			if err := root.MkdirAll(name, mode); err != nil {
				return fmt.Errorf("create directory %s: %w", name, err)
			}
			if err := root.Chmod(name, mode); err != nil {
				return fmt.Errorf("set directory mode %s: %w", name, err)
			}
		case tar.TypeReg:
			if mode == 0 {
				mode = 0o644
			}
			if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
				return fmt.Errorf("create parent directory for %s: %w", name, err)
			}
			file, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return fmt.Errorf("create file %s: %w", name, err)
			}
			_, copyErr := io.CopyN(file, reader, header.Size)
			closeErr := file.Close()
			if copyErr != nil {
				return fmt.Errorf("extract file %s: %w", name, copyErr)
			}
			if closeErr != nil {
				return fmt.Errorf("close extracted file %s: %w", name, closeErr)
			}
			if err := root.Chmod(name, mode); err != nil {
				return fmt.Errorf("set file mode %s: %w", name, err)
			}
		case tar.TypeSymlink:
			if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
				return fmt.Errorf("create parent directory for %s: %w", name, err)
			}
			if err := removeArchiveEntry(root, name); err != nil {
				return err
			}
			if err := root.Symlink(header.Linkname, name); err != nil {
				return fmt.Errorf("create symlink %s: %w", name, err)
			}
		case tar.TypeLink:
			if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
				return fmt.Errorf("create parent directory for %s: %w", name, err)
			}
			if err := removeArchiveEntry(root, name); err != nil {
				return err
			}
			linkTarget, err := safeArchiveName(header.Linkname)
			if err != nil {
				return err
			}
			if err := root.Link(linkTarget, name); err != nil {
				return fmt.Errorf("create hard link %s: %w", name, err)
			}
		default:
			return fmt.Errorf("unsupported archive entry %s (type %d)", name, header.Typeflag)
		}
	}
	return nil
}

func removeArchiveEntry(root *os.Root, name string) error {
	if err := root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("replace archive entry %s: %w", name, err)
	}
	return nil
}

func safeArchiveName(name string) (string, error) {
	clean := path.Clean(strings.TrimPrefix(name, "./"))
	if clean == "." || clean == "" {
		return "", nil
	}
	if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("unsafe path in archive: %s", name)
	}
	return filepath.FromSlash(clean), nil
}

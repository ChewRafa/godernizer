// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type updater struct {
	opts options

	in     io.Reader
	out    io.Writer
	errOut io.Writer

	client         *http.Client
	releasesURL    string
	releasesURLAll string
	downloadBase   string

	useSudo bool
	staging string
}

// Run executes godernizer and returns its process exit code.
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if errors.Is(err, errHelp) {
		_, _ = fmt.Fprint(stdout, usageText)
		return 0
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	u := &updater{
		opts:           opts,
		in:             stdin,
		out:            stdout,
		errOut:         stderr,
		client:         newHTTPClient(),
		releasesURL:    releasesURL,
		releasesURLAll: releasesURLAll,
		downloadBase:   downloadBase,
	}
	defer u.cleanup()

	code, err := u.run(ctx)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	return code
}

func (u *updater) run(ctx context.Context) (int, error) {
	osName, err := detectOS(u.opts.osOverride)
	if err != nil {
		return 0, err
	}
	arch, err := detectArch(u.opts.arch)
	if err != nil {
		return 0, err
	}

	workdir, err := os.Getwd()
	if err != nil {
		return 0, fmt.Errorf("get working directory: %w", err)
	}

	target := u.opts.goroot
	if target == "" {
		target = defaultGOROOT
	}

	current := u.inspect(ctx, target, u.opts.goroot != "")

	feedURL := u.releasesURL
	if u.opts.want != "" {
		feedURL = u.releasesURLAll
	}

	u.logf("Platform: %s/%s", osName, arch)
	if current.version != "" {
		u.infof("Current:  %s", current.version)
	} else {
		u.infof("Current:  Go is not installed or not on PATH")
	}
	if current.goroot != "" {
		u.infof("          GOROOT=%s", current.goroot)
	}

	u.logf("Fetching release metadata from go.dev")
	releases, err := u.fetchReleases(ctx, feedURL)
	if err != nil {
		return 0, err
	}

	selected, ok := selectRelease(releases, osName, arch, u.opts.want)
	if !ok {
		if u.opts.want != "" {
			return 0, fmt.Errorf("no %s/%s archive found for %s", osName, arch, u.opts.want)
		}
		return 0, fmt.Errorf("no %s/%s archive found in the stable release metadata", osName, arch)
	}

	latestNum := strings.TrimPrefix(selected.Version, "go")
	u.infof("Latest:   %s (%s, %s)", selected.Version, selected.Filename, humanSize(selected.Size))
	u.infof("Target:   %s", target)

	action := "install"
	if current.num != "" && !u.opts.force {
		switch cmp := versionCmp(current.num, latestNum); {
		case cmp == 0:
			action = "none"
		case cmp > 0:
			action = "newer"
		}
	}

	if action == "none" {
		u.logf("Go %s is already up to date.", strings.TrimPrefix(current.version, "go"))
		if u.opts.checkOnly {
			return 0, nil
		}
		u.infof("Use --force to reinstall %s anyway.", selected.Version)
		return 0, nil
	}

	if action == "newer" {
		u.logf("Installed Go %s is newer than the latest stable release (%s).", strings.TrimPrefix(current.version, "go"), selected.Version)
		if u.opts.checkOnly {
			return 0, nil
		}
		u.infof("Nothing to do; use --force to install %s anyway.", selected.Version)
		return 0, nil
	}

	if u.opts.checkOnly {
		installed := current.version
		if installed == "" {
			installed = "not installed"
		}
		u.logf("Update available: %s -> %s", installed, selected.Version)
		return 1, nil
	}

	if current.goroot != "" && current.goroot != target {
		u.warnf("the 'go' on your PATH uses GOROOT=%s, not %s", current.goroot, target)
		u.warnf("installing into %s may not change the toolchain you run; use --goroot to override", target)
	}

	parent := filepath.Dir(target)
	if err := u.choosePrivileges(parent); err != nil {
		return 0, err
	}

	if err := u.confirm(selected.Version, target); err != nil {
		return 0, err
	}

	archive, err := u.ensureArchive(ctx, workdir, selected)
	if err != nil {
		return 0, err
	}

	if u.opts.dryRun {
		u.logf("Dry run: would install %s into %s. Nothing was changed.", selected.Version, target)
		return 0, nil
	}

	if err := u.install(ctx, target, archive, selected); err != nil {
		return 0, err
	}

	if err := u.report(ctx, target, selected.Version); err != nil {
		return 0, err
	}
	return 0, nil
}

type installedGo struct {
	version string
	num     string
	goroot  string
}

func (u *updater) inspect(ctx context.Context, target string, explicitGOROOT bool) installedGo {
	var current installedGo
	binary := ""

	if explicitGOROOT && isExecutable(filepath.Join(target, "bin", "go")) {
		binary = filepath.Join(target, "bin", "go")
		current.goroot = target
	} else if found, err := exec.LookPath("go"); err == nil {
		binary = found
		output, err := exec.CommandContext(ctx, binary, "env", "GOROOT").Output()
		if err == nil {
			current.goroot = strings.TrimSpace(string(output))
		}
	}

	if binary == "" {
		return current
	}

	output, err := exec.CommandContext(ctx, binary, "version").Output()
	if err != nil {
		return current
	}
	fields := strings.Fields(string(output))
	if len(fields) >= 3 {
		current.version = fields[2]
	}
	current.num = strings.TrimPrefix(current.version, "go")
	if current.num != "" && !validNumericVersion(current.num) {
		u.warnf("cannot parse installed version '%s'; treating it as out of date", current.version)
		current.num = ""
	}
	return current
}

func (u *updater) choosePrivileges(parent string) error {
	if os.Getuid() == 0 || canWriteDirectory(parent) {
		u.useSudo = false
		return nil
	}

	if _, err := exec.LookPath("sudo"); err != nil {
		return errors.New("required command not found: sudo")
	}
	u.useSudo = true
	u.logf("Root privileges are required to write to %s (sudo).", parent)
	return nil
}

func canWriteDirectory(dir string) bool {
	for {
		info, err := os.Stat(dir)
		if err == nil {
			if !info.IsDir() {
				return false
			}
			file, err := os.CreateTemp(dir, ".godernizer-write-*")
			if err != nil {
				return false
			}
			name := file.Name()
			closeErr := file.Close()
			removeErr := os.Remove(name)
			return closeErr == nil && removeErr == nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return false
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

func (u *updater) confirm(version, target string) error {
	if u.opts.dryRun || u.opts.assumeYes {
		return nil
	}
	if !isTerminalReader(u.in) {
		return errors.New("not running interactively; pass --yes to install without confirmation")
	}

	_, _ = fmt.Fprintf(u.out, "Install %s into %s? [y/N] ", version, target)
	answer, err := bufio.NewReader(u.in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read confirmation: %w", err)
	}

	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return nil
	default:
		return errors.New("aborted")
	}
}

func (u *updater) ensureArchive(ctx context.Context, workdir string, selected releaseInfo) (string, error) {
	archive := filepath.Join(workdir, selected.Filename)
	expected := strings.ToLower(selected.SHA256)
	if len(expected) != 64 || !isHex(expected) {
		return "", fmt.Errorf("release metadata has an invalid checksum for %s", selected.Filename)
	}

	info, statErr := os.Stat(archive)
	if statErr == nil {
		if info.IsDir() {
			return "", fmt.Errorf("archive path is a directory: %s", archive)
		}
		if err := verifySHA256(archive, expected); err == nil {
			u.logf("Using existing %s (checksum OK)", selected.Filename)
			return archive, nil
		}
		u.warnf("existing archive checksum does not match; downloading again")
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", fmt.Errorf("inspect archive %s: %w", archive, statErr)
	}

	temporary, err := os.CreateTemp(workdir, "."+selected.Filename+".part-*")
	if err != nil {
		return "", fmt.Errorf("create temporary archive: %w", err)
	}
	temporaryName := temporary.Name()
	if err := temporary.Close(); err != nil {
		_ = os.Remove(temporaryName)
		return "", fmt.Errorf("close temporary archive: %w", err)
	}
	defer os.Remove(temporaryName)

	u.logf("Downloading %s", selected.Filename)
	if err := u.downloadArchive(ctx, strings.TrimRight(u.downloadBase, "/")+"/"+selected.Filename, temporaryName, selected.Size); err != nil {
		return "", err
	}

	downloaded, err := os.Stat(temporaryName)
	if err != nil {
		return "", fmt.Errorf("inspect downloaded archive: %w", err)
	}
	if selected.Size > 0 && downloaded.Size() != selected.Size {
		return "", fmt.Errorf("download is incomplete: expected %d bytes, got %d", selected.Size, downloaded.Size())
	}

	u.logf("Verifying SHA-256 checksum")
	if err := verifySHA256(temporaryName, expected); err != nil {
		return "", err
	}
	u.infof("Checksum OK")

	if err := os.Rename(temporaryName, archive); err != nil {
		return "", fmt.Errorf("store archive %s: %w", archive, err)
	}
	return archive, nil
}

func (u *updater) install(ctx context.Context, target, archive string, selected releaseInfo) error {
	parent := filepath.Dir(target)
	if err := checkDiskSpace(ctx, parent, selected.Size); err != nil {
		return err
	}

	u.logf("Extracting %s", selected.Filename)
	if err := u.mkdirAll(ctx, parent); err != nil {
		return fmt.Errorf("create install directory %s: %w", parent, err)
	}

	staging, err := u.createStaging(ctx, parent)
	if err != nil {
		return err
	}
	u.staging = staging

	if err := extractTarGz(ctx, archive, staging); err != nil {
		return fmt.Errorf("extract %s: %w", selected.Filename, err)
	}

	newRoot := filepath.Join(staging, "go")
	binary := filepath.Join(newRoot, "bin", "go")
	if _, err := os.Lstat(binary); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errors.New("archive did not contain go/bin/go")
		}
		return fmt.Errorf("inspect extracted go/bin/go: %w", err)
	}
	if !isExecutable(binary) {
		return errors.New("go/bin/go is not executable")
	}
	if _, err := runGoVersion(ctx, binary); err != nil {
		return fmt.Errorf("the downloaded Go binary does not run on this system: %w", err)
	}

	if u.useSudo {
		if err := u.runRoot(ctx, "chown", "-R", "0:0", newRoot); err != nil {
			u.warnf("could not set root ownership on the new toolchain: %v", err)
		}
	}

	backup, err := u.moveAside(ctx, target, parent)
	if err != nil {
		return err
	}

	u.logf("Installing Go %s into %s", selected.Version, target)
	if err := u.rename(ctx, newRoot, target); err != nil {
		if backup != "" {
			u.warnf("installation failed; restoring the previous toolchain")
			cleanupCtx := context.WithoutCancel(ctx)
			if restoreErr := u.rename(cleanupCtx, backup, target); restoreErr != nil {
				u.warnf("could not restore the previous toolchain: %v", restoreErr)
			}
		}
		return fmt.Errorf("could not move the new toolchain into place: %w", err)
	}

	cleanupCtx := context.WithoutCancel(ctx)
	if err := u.removeAll(cleanupCtx, staging); err != nil {
		u.warnf("could not remove staging directory %s: %v", staging, err)
	} else {
		u.staging = ""
	}
	if backup != "" {
		if err := u.removeAll(cleanupCtx, backup); err != nil {
			u.warnf("could not remove old toolchain %s: %v", backup, err)
		}
	}
	return nil
}

func (u *updater) createStaging(ctx context.Context, parent string) (string, error) {
	if !u.useSudo {
		dir, err := os.MkdirTemp(parent, ".go-install.")
		if err != nil {
			return "", fmt.Errorf("create staging directory in %s: %w", parent, err)
		}
		u.staging = dir
		if err := os.Chmod(dir, 0o755); err != nil {
			return "", fmt.Errorf("set staging directory mode: %w", err)
		}
		return dir, nil
	}

	for range 10 {
		suffix, err := randomSuffix()
		if err != nil {
			return "", err
		}
		dir := filepath.Join(parent, ".go-install."+suffix)
		if err := u.runRoot(ctx, "mkdir", dir); err != nil {
			if _, statErr := os.Stat(dir); statErr == nil {
				continue
			}
			return "", fmt.Errorf("create staging directory %s: %w", dir, err)
		}
		u.staging = dir
		if err := u.runRoot(ctx, "chmod", "755", dir); err != nil {
			return "", fmt.Errorf("set staging directory mode: %w", err)
		}
		owner := fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())
		if err := u.runRoot(ctx, "chown", owner, dir); err != nil {
			return "", fmt.Errorf("make staging directory writable: %w", err)
		}
		return dir, nil
	}
	return "", errors.New("could not create a unique staging directory")
}

func randomSuffix() (string, error) {
	var bytes [8]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", fmt.Errorf("generate staging suffix: %w", err)
	}
	return hex.EncodeToString(bytes[:]), nil
}

func (u *updater) moveAside(ctx context.Context, target, parent string) (string, error) {
	if _, err := os.Lstat(target); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("inspect existing toolchain %s: %w", target, err)
	}

	backup := filepath.Join(parent, fmt.Sprintf("%s.old.%d", filepath.Base(target), os.Getpid()))
	u.logf("Moving existing toolchain aside")
	if err := u.rename(ctx, target, backup); err != nil {
		return "", fmt.Errorf("move existing toolchain aside: %w", err)
	}
	return backup, nil
}

func (u *updater) report(ctx context.Context, target, version string) error {
	raw, err := runGoVersion(ctx, filepath.Join(target, "bin", "go"))
	if err != nil {
		return fmt.Errorf("post-install check failed: %w", err)
	}
	installed, err := versionField(raw)
	if err != nil {
		return fmt.Errorf("post-install check failed: %w", err)
	}
	if installed != version {
		found := installed
		if found == "" {
			found = "nothing"
		}
		return fmt.Errorf("post-install check failed: expected %s, found '%s' in %s", version, found, target)
	}

	u.logf("Installed: %s", raw)
	u.reportPATH(target)
	u.logf("Done. Run 'go version' to confirm.")
	return nil
}

func (u *updater) reportPATH(target string) {
	resolved, err := exec.LookPath("go")
	if err != nil {
		u.warnf("%s/bin is not on your PATH; add: export PATH=\"%s/bin:$PATH\"", target, target)
		return
	}
	if !sameFile(resolved, filepath.Join(target, "bin", "go")) {
		u.warnf("your PATH resolves 'go' to %s instead of %s/bin/go", resolved, target)
		u.warnf("put %s/bin first in PATH to use the new toolchain", target)
	}
}

func runGoVersion(ctx context.Context, binary string) (string, error) {
	output, err := exec.CommandContext(ctx, binary, "version").Output()
	if err != nil {
		return "", fmt.Errorf("run %s version: %w", binary, err)
	}
	return strings.TrimSpace(string(output)), nil
}

func versionField(raw string) (string, error) {
	fields := strings.Fields(raw)
	if len(fields) < 3 {
		return "", fmt.Errorf("unexpected output from go version: %q", raw)
	}
	return fields[2], nil
}

func sameFile(left, right string) bool {
	leftInfo, err := os.Stat(left)
	if err != nil {
		return false
	}
	rightInfo, err := os.Stat(right)
	if err != nil {
		return false
	}
	return os.SameFile(leftInfo, rightInfo)
}

func isExecutable(filename string) bool {
	info, err := os.Stat(filename)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

func isTerminalReader(reader io.Reader) bool {
	file, ok := reader.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func checkDiskSpace(ctx context.Context, parent string, archiveSize int64) error {
	availableKB, ok := freeKB(ctx, parent)
	if !ok {
		return nil
	}

	needKB := archiveSize/1024*3 + 51200
	if availableKB < needKB {
		return fmt.Errorf(
			"not enough free space in %s (need about %s, have %s)",
			parent,
			humanSize(needKB*1024),
			humanSize(availableKB*1024),
		)
	}
	return nil
}

func freeKB(ctx context.Context, parent string) (int64, bool) {
	output, err := exec.CommandContext(ctx, "df", "-Pk", parent).Output()
	if err != nil {
		return 0, false
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) < 2 {
		return 0, false
	}
	fields := strings.Fields(lines[1])
	if len(fields) < 4 {
		return 0, false
	}
	available, err := strconv.ParseInt(fields[3], 10, 64)
	if err != nil {
		return 0, false
	}
	return available, true
}

func (u *updater) mkdirAll(ctx context.Context, dir string) error {
	if u.useSudo {
		return u.runRoot(ctx, "mkdir", "-p", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	return nil
}

func (u *updater) rename(ctx context.Context, oldPath, newPath string) error {
	if u.useSudo {
		return u.runRoot(ctx, "mv", oldPath, newPath)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return fmt.Errorf("rename %s to %s: %w", oldPath, newPath, err)
	}
	return nil
}

func (u *updater) removeAll(ctx context.Context, path string) error {
	if u.useSudo {
		return u.runRoot(ctx, "rm", "-rf", path)
	}
	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}

func (u *updater) runRoot(ctx context.Context, name string, args ...string) error {
	command := name
	if u.useSudo {
		command = "sudo"
		args = append([]string{name}, args...)
	}

	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = u.out
	cmd.Stderr = u.errOut
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("run %s: %w", strings.Join(append([]string{command}, args...), " "), err)
	}
	return nil
}

func (u *updater) cleanup() {
	if u.staging == "" {
		return
	}
	if !strings.HasPrefix(filepath.Base(u.staging), ".go-install.") {
		return
	}
	if err := u.removeAll(context.Background(), u.staging); err != nil {
		return
	}
}

func (u *updater) logf(format string, args ...any) {
	_, _ = fmt.Fprintf(u.out, "==> "+format+"\n", args...)
}

func (u *updater) infof(format string, args ...any) {
	_, _ = fmt.Fprintf(u.out, "    "+format+"\n", args...)
}

func (u *updater) warnf(format string, args ...any) {
	_, _ = fmt.Fprintf(u.errOut, "warning: "+format+"\n", args...)
}

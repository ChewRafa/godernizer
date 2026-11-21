// SPDX-License-Identifier: GPL-3.0-or-later

package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"
)

const (
	releasesURL    = "https://go.dev/dl/?mode=json"
	releasesURLAll = "https://go.dev/dl/?mode=json&include=all"
	downloadBase   = "https://go.dev/dl"
	defaultGOROOT  = "/usr/local/go"
)

type permanentError struct {
	err error
}

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

func permanent(err error) error {
	return &permanentError{err: err}
}

func newHTTPClient() *http.Client {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return &http.Client{}
	}

	transport := base.Clone()
	transport.DialContext = (&net.Dialer{
		Timeout:   20 * time.Second,
		KeepAlive: 30 * time.Second,
	}).DialContext
	transport.TLSHandshakeTimeout = 15 * time.Second
	transport.ResponseHeaderTimeout = 30 * time.Second
	return &http.Client{Transport: transport}
}

func (u *updater) withRetry(ctx context.Context, what string, fn func() error) error {
	const attempts = 3

	var err error
	for attempt := 1; attempt <= attempts; attempt++ {
		err = fn()
		if err == nil {
			return nil
		}

		var fatal *permanentError
		if errors.As(err, &fatal) {
			return fatal.err
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
		if attempt < attempts {
			u.warnf("%s failed (attempt %d/%d): %v; retrying", what, attempt, attempts, err)
			if sleepErr := sleepContext(ctx, 2*time.Second); sleepErr != nil {
				return sleepErr
			}
		}
	}
	return err
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return fmt.Errorf("wait before retry: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

func (u *updater) fetchReleases(ctx context.Context, url string) ([]release, error) {
	var releases []release

	err := u.withRetry(ctx, "fetch release metadata", func() error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
		if err != nil {
			return permanent(fmt.Errorf("create metadata request: %w", err))
		}
		req.Header.Set("User-Agent", "godernizer/1.0")

		resp, err := u.client.Do(req)
		if err != nil {
			return fmt.Errorf("request metadata: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			statusErr := fmt.Errorf("fetch %s: HTTP %s", url, resp.Status)
			if resp.StatusCode >= http.StatusBadRequest && resp.StatusCode < http.StatusInternalServerError {
				return permanent(statusErr)
			}
			return statusErr
		}

		var decoded []release
		decoder := json.NewDecoder(io.LimitReader(resp.Body, 32<<20))
		if err := decoder.Decode(&decoded); err != nil {
			return fmt.Errorf("decode release metadata: %w", err)
		}
		releases = decoded
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("fetch release metadata: %w", err)
	}
	return releases, nil
}

func (u *updater) downloadArchive(ctx context.Context, url, dest string, size int64) error {
	err := u.withRetry(ctx, "download archive", func() error {
		return u.downloadAttempt(ctx, url, dest, size)
	})
	if err != nil {
		return fmt.Errorf("download %s: %w", url, err)
	}
	return nil
}

func (u *updater) downloadAttempt(ctx context.Context, url, dest string, size int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return permanent(fmt.Errorf("create archive request: %w", err))
	}
	req.Header.Set("User-Agent", "godernizer/1.0")

	resp, err := u.client.Do(req)
	if err != nil {
		return fmt.Errorf("request archive: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		statusErr := fmt.Errorf("HTTP %s", resp.Status)
		if resp.StatusCode >= http.StatusBadRequest && resp.StatusCode < http.StatusInternalServerError {
			return permanent(statusErr)
		}
		return statusErr
	}

	if size <= 0 {
		size = resp.ContentLength
	}

	file, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("create %s: %w", dest, err)
	}

	var body io.Reader = resp.Body
	var progress *progressReader
	if isTerminalWriter(u.errOut) {
		progress = &progressReader{
			reader: resp.Body,
			total:  size,
			out:    u.errOut,
		}
		body = progress
	}

	if _, err := io.Copy(file, body); err != nil {
		_ = file.Close()
		return fmt.Errorf("write %s: %w", dest, err)
	}
	if progress != nil {
		progress.finish()
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close %s: %w", dest, err)
	}
	return nil
}

type progressReader struct {
	reader  io.Reader
	total   int64
	written int64
	last    time.Time
	out     io.Writer
}

func (p *progressReader) Read(buf []byte) (int, error) {
	n, err := p.reader.Read(buf)
	p.written += int64(n)

	now := time.Now()
	if now.Sub(p.last) >= 200*time.Millisecond {
		p.last = now
		p.print()
	}

	switch {
	case err == nil:
		return n, nil
	case errors.Is(err, io.EOF):
		return n, io.EOF
	default:
		return n, fmt.Errorf("read download: %w", err)
	}
}

func (p *progressReader) print() {
	if p.total > 0 {
		_, _ = fmt.Fprintf(p.out, "\rDownloading: %s / %s", humanSize(p.written), humanSize(p.total))
		return
	}
	_, _ = fmt.Fprintf(p.out, "\rDownloading: %s", humanSize(p.written))
}

func (p *progressReader) finish() {
	if p.total > 0 {
		_, _ = fmt.Fprintf(p.out, "\rDownloading: %s / %s\n", humanSize(p.written), humanSize(p.total))
		return
	}
	_, _ = fmt.Fprintf(p.out, "\rDownloading: %s\n", humanSize(p.written))
}

func isTerminalWriter(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

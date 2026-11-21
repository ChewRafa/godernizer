// SPDX-License-Identifier: GPL-3.0-or-later

// Command godernizer installs the latest stable Go toolchain for the current
// platform, or a specific version when one is requested.
package main

import (
	"context"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"

	"example.com/godernizer/internal/updater"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	var signalCode atomic.Int32
	go func() {
		sig := <-signals
		if sig == os.Interrupt {
			signalCode.Store(130)
		} else {
			signalCode.Store(143)
		}
		cancel()
	}()

	code := updater.Run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	cancel()
	signal.Stop(signals)

	if interrupted := signalCode.Load(); interrupted != 0 && code == 2 {
		code = int(interrupted)
	}
	os.Exit(code)
}

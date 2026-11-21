# Contributing

Thanks for taking the time to improve `godernizer`.

## Before submitting a change

1. Keep changes focused and consistent with the existing layout.
2. Add or update tests for behavior changes.
3. Run the full check:

   ```sh
   make check
   ```

   This runs formatting checks, `go mod tidy` verification, `go vet`,
   `golangci-lint`, the race-enabled test suite, and a build.

4. Describe the behavior change and any platform assumptions in the pull
   request.

## Code style

- Format with `gofumpt`.
- Prefer the standard library unless a dependency is clearly justified.
- Wrap errors with context and keep user-facing messages actionable.
- Do not commit downloaded Go archives, binaries, or coverage files.

## License

By contributing, you agree that your contribution is licensed under the
GNU General Public License, version 3 or later. See [LICENSE](LICENSE).

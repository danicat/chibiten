# Contributing to Chibiten

Thank you for your interest in contributing to Chibiten.

## Development setup

1. Install Go 1.26 or later.
2. Run the test suite:
   ```bash
   go test -race ./...
   go vet ./...
   ```
3. Run the Strict Hardware Go checker on the clean-room Sega CD BIOS UI:
   ```bash
   go run ./cmd/chibiten check ./internal/bios/cdbios
   ```

## Coding standards

- All `.go` source files must include the Apache-2.0 license header (`addlicense -c "Daniela Petruzalek" -l apache .`).
- Tier-1 public packages must remain hardware-neutral and pass `go test . -run TestTier1BoundaryGuardrail`.
- Keep pull requests focused, include tests for behavioral changes, and avoid introducing third-party copyrighted assets or ROM files.

## License

By contributing to this repository, you agree that your contributions will be licensed under the Apache-2.0 License.

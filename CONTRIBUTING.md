# Contributing to Roomtone

Use an issue to describe the user-facing problem before starting a large change. Bug reports and pull requests in English or Russian are welcome.

## Development

The Go API lives in `apps/backend`, the React client in `apps/web`, and the Android app in `apps/android`. `contracts/openapi.yaml` defines the Roomtone API. `contracts/metadata-provider.openapi.yaml` is the separate contract for optional metadata services.

Follow [the development guide](docs/development.en.md) to start the isolated test stack. It includes a real Navidrome and Caddy and generates synthetic audio on demand. Run `go vet ./...` and `go test -race ./...` from `apps/backend`, and `npm ci`, `npm run lint`, `npm test` and `npm run build` from `apps/web`. For Android changes run the Gradle checks listed in the same guide.

When changing the Roomtone API, regenerate the Web types with `npm run contract` from `apps/web` and check Android callers of the affected routes. Use HTTP fixtures for external providers. Include the user scenario and the checks you ran in your pull request. By submitting a contribution, you agree to license it under the project's [AGPL-3.0-only](LICENSE) license.

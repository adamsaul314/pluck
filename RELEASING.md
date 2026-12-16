# Releasing pluck

Pushing a `v*` tag runs [`.github/workflows/release.yml`](.github/workflows/release.yml), which:

1. runs `go test ./...` and `golangci-lint`;
2. runs GoReleaser ([`.goreleaser.yaml`](.goreleaser.yaml)): builds `pluck` for macOS and Linux on amd64 and arm64 with the version stamped in (`pluck --version`), creates the GitHub release with the archives and checksums, and pushes a Homebrew cask to [`adamsaul314/homebrew-tap`](https://github.com/adamsaul314/homebrew-tap);
3. builds and publishes the npm packages ([`npm/build.mjs`](npm/build.mjs), [`npm/publish.sh`](npm/publish.sh)): `@adamsaul314/pluck-<os>-<cpu>` for each platform, then `@adamsaul314/pluck`, with provenance.

Users then install with:

```sh
brew install adamsaul314/tap/pluck   # macOS and Linux
npm install -g @adamsaul314/pluck    # any machine with Node 18+
go install github.com/adamsaul314/pluck@latest
```

## One-time setup

- **The repo must be public**, so Homebrew and npm users can download the release archives.
- **Homebrew tap:** create the public repo `adamsaul314/homebrew-tap` (it can start empty). Create a fine-grained personal access token with *Contents: read and write* on that repo only, and save it as the `HOMEBREW_TAP_TOKEN` secret on this repo.
- **npm:** the `@adamsaul314` scope belongs to the npm user `adamsaul314`. Create an npm *granular access token* that can publish packages in that scope (with 2FA set to allow automation), and save it as the `NPM_TOKEN` secret on this repo. The first publish creates the five packages.
- `GITHUB_TOKEN` is provided by Actions automatically.

## Cutting a release

```sh
git checkout main && git pull
git tag v0.1.0
git push origin v0.1.0
```

Watch the `release` workflow. Tags with a prerelease suffix (`v0.2.0-beta.1`) publish to npm under the `next` dist-tag, so `npm install @adamsaul314/pluck` keeps installing the latest stable release.

A published npm version can never be reused, so if a release goes wrong after npm publishing, fix forward with a new patch version.

## Trying a release locally

Nothing below publishes anything:

```sh
HOMEBREW_TAP_TOKEN=unused goreleaser release --snapshot --clean --skip=publish
./dist/pluck_linux_amd64_v1/pluck --version
sh npm/publish.sh "$(node -p 'require("./dist/metadata.json").version')" --dry-run
```

Before a release, also run the [real-harness checklist](docs/real-harness-checklist.md).

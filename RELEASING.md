# Releasing pluck

Pushing a `v*` tag runs [`.github/workflows/release.yml`](.github/workflows/release.yml), which:

1. a `test` job (read-only) checks `go.mod` is tidy, runs `go test ./...` and `golangci-lint`;
2. a `release` job runs GoReleaser ([`.goreleaser.yaml`](.goreleaser.yaml)): builds `pluck` for macOS and Linux on amd64 and arm64 with the version stamped in (`pluck --version`), creates the GitHub release with the archives and checksums, and pushes a Homebrew cask to [`adamsaul314/homebrew-tap`](https://github.com/adamsaul314/homebrew-tap);
3. **if the `NPM_TOKEN` secret is set**, builds and publishes the npm packages ([`npm/build.mjs`](npm/build.mjs), [`npm/publish.sh`](npm/publish.sh)): `@adamsaul314/pluck-<os>-<cpu>` for each platform, then `@adamsaul314/pluck`, with provenance. Without the secret this step is skipped. npm publishing isn't set up yet; see below.

Users then install as the [README](README.md#install) describes. Homebrew gets a *cask* rather than a formula: GoReleaser deprecated formulas, and casks install on Linux as well as macOS with current Homebrew.

## One-time setup

- **The repo must be public**, so Homebrew and npm users can download the release archives.
- **Homebrew tap:** create the public repo `adamsaul314/homebrew-tap` (it can start empty). Create a fine-grained personal access token with *Contents: read and write* on that repo only, and save it as the `HOMEBREW_TAP_TOKEN` secret on this repo.
- **npm (optional, not set up yet):** the `@adamsaul314` scope belongs to the npm user `adamsaul314`. Create an npm *Granular Access Token* with **Bypass two-factor authentication** checked and **Read and write** access to all packages (they don't exist until the first publish), and save it as the `NPM_TOKEN` secret on this repo (`gh secret set NPM_TOKEN --repo adamsaul314/pluck`). The next release publishes the five packages; to publish an existing release, re-run its workflow. Then add `npm install -g @adamsaul314/pluck` to the README's install section.
- `GITHUB_TOKEN` is provided by Actions automatically.

## Cutting a release

```sh
git checkout main && git pull
git tag v0.1.0
git push origin v0.1.0
```

Watch the `release` workflow.

**Prereleases.** A tag with a prerelease suffix (`v0.2.0-beta.1`) becomes a GitHub *prerelease*, doesn't update the Homebrew cask, and publishes to npm under the `next` dist-tag, so every stable channel keeps the latest stable release.

**If a run fails,** re-run it: GoReleaser replaces any release assets it already uploaded, and `npm/publish.sh` skips packages already published at that version. A published npm version can never be changed or reused, so if what was published is wrong, fix forward with a new patch version.

## Trying a release locally

Nothing below publishes anything:

```sh
HOMEBREW_TAP_TOKEN=unused goreleaser release --snapshot --clean --skip=publish
./dist/pluck_linux_amd64_v1/pluck --version
sh npm/publish.sh "$(node -p 'require("./dist/metadata.json").version')" --dry-run
```

Before a release, also run the [real-harness checklist](docs/real-harness-checklist.md).

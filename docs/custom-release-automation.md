# Custom release automation

The fork builds the actual checked-out source, including all fork features (upload defaults, previews, clipboard, TOTP, passkeys, per-user encryption and themes). Historical patches in the patches directory are retained for reference but are no longer used for production image builds.

## Build triggers and tags

The [build workflow](../.github/workflows/custom-release.yml) runs after pushes to any branch, nightly at 03:17 UTC, and on manual dispatch. The scheduled build follows fork master, which can include changes imported by the separate upstream synchronization workflow.

| Source | Published Docker tags |
| --- | --- |
| master, default | latest, the numeric FORK_VERSION, dev, master |
| master, first build of a new version | Also vX.Y.Z and a GitHub Release |
| other branch | Sanitized branch name (feature/totp becomes feature-totp) |
| manual dispatch with tag input | Only the requested tag |

The numeric version and latest are moving tags. The vX.Y.Z tag identifies the immutable release image and its exact Git commit. Historical vX.Y.Z-fork tags remain unchanged and are reused when rebuilding an already released version. New releases are titled Gokapi X.Y.Z. Updating master without bumping FORK_VERSION updates the moving tags but leaves the immutable release untouched. Existing dev and master tags remain compatibility aliases of tested master. Non-master branches cannot overwrite stable aliases or version tags; names that collide are prefixed with branch-. Manual custom tags must match the Docker tag syntax, and the immutable release tags are reserved.

To publish a new release, increment FORK_VERSION in a tested PR and merge it into master. After all tests pass, the workflow reserves a Git tag at the exact source commit, builds both architectures, pushes the image and creates the GitHub Release with the manifest digest. If publication fails after reserving the tag, rerun the original workflow run before moving to another version. Existing release tags are never moved. If the immutable image is missing, recover it from the tagged source instead of overwriting it with another commit.

Use the workflow's branch selector for manual builds. A custom tag overrides the defaults and does not create a release. Leave it empty to publish the normal tags.

## Validation

The workflow runs the preview, passkey and clipboard JavaScript tests, asset generation, the existing Go test suites for local storage, AWS mock, integration and AWS test configuration, race detection for authentication, database abstraction and theme persistence, and automated Chromium/WebKit browser coverage (passkeys, per-user encryption and appearance). It then builds the AMD64 and ARM64 binaries and publishes a multi-platform Docker manifest. Any failing test blocks publication.

Run the same tests locally:

```bash
node --test tests/file_preview.test.cjs tests/passkey.test.cjs tests/clipboard_upload.test.cjs
go generate ./...
go test ./... -parallel 8 -count=1 -tags=test,awsmock
go test ./... -parallel 8 -count=1 -tags=test,noaws
go test ./... -count=1 -tags=test,noaws,integration
GOKAPI_AWS_BUCKET=gokapi GOKAPI_AWS_REGION=eu-central-1 GOKAPI_AWS_KEY=keyid GOKAPI_AWS_KEY_SECRET=secret go test ./... -count=1 -tags=test,awstest
go test -race -count=1 -tags=test,noaws ./internal/webserver/authentication/... ./internal/configuration/database/dbabstraction ./internal/configuration/theme
```

Browser tests use the pinned Playwright version from the workflows:

```bash
npm install --prefix /tmp/gokapi-browser --no-save --ignore-scripts playwright@1.56.1
/tmp/gokapi-browser/node_modules/.bin/playwright install chromium webkit --with-deps
NODE_PATH=/tmp/gokapi-browser/node_modules go test -count=1 -tags=test,noaws,browser ./internal/webserver -run '^(TestPasskeyBrowser|TestPerUserEncryptionBrowser|TestThemeBrowser)


## Authentication and permissions

The built-in GITHUB_TOKEN needs contents: write and packages: write. Docker Hub credentials are not required. Make the GHCR package public for unauthenticated pulls.

## Security and historical images

The web footer uses the fork version embedded from FORK_VERSION at compile time. Upstream API and CLI version metadata remain independent. Do not deploy older fork images, upstream-only images, or historical branch tags against a database with enrolled TOTP/passkeys or explicit per-user encryption policies. Older binaries may ignore the fork's MFA data or fail to enforce per-user encryption. The build workflow no longer pulls an upstream release and reapplies a subset of custom patches. This keeps future production images tied to the complete tested fork. See [TOTP operation and recovery](totp.md).

## Nightly synchronization with upstream master

The separate [sync-upstream.yml](../.github/workflows/sync-upstream.yml) workflow runs every day at 02:43 UTC, before the fork master build at 03:17 UTC.

- It fetches `Forceu/Gokapi:master` and checks whether its commits are already included in the fork's `master`.
- When updates exist, it attempts a regular Git merge, preserving commit history.
- `README.md`, `FORK_VERSION` and the entire `.github/workflows/` directory always remain exactly as they were in the fork. This also excludes new upstream workflows instead of importing or enabling them.
- Conflicts in these protected files are resolved by keeping the fork's version. Any other merge conflict stops synchronization without pushing.
- Whitespace warnings inherited from upstream are reported without failing the merge; Go test failures and actual merge conflicts remain blocking.
- A successful merge runs `go generate ./...` and `go test ./... -parallel 8 -count=1 -tags=test,noaws` before writing to `master`.
- It pushes only when merging and testing succeed. GitHub Actions uses the built-in `GITHUB_TOKEN` with `contents: write`.
- A failed run attempts to open a GitHub issue with a link to its logs.

The synchronization workflow also supports a manual `workflow_dispatch` with `dry_run=true` by default. A dry run checks the merge and tests but does not push.

Note: GitHub Actions pushes performed with the built-in `GITHUB_TOKEN` do not normally trigger new `push` workflows. The separate scheduled fork master build reads the synchronized master and publishes the moving production tags after testing. If synchronization finishes after the build begins, the next scheduled or manual build picks up those commits.

Repository branch protection or Actions workflow permissions may block direct pushes. If so, update the repository permissions or use a pull-request-based sync policy.

```

For a local native build, use the Go version in go.mod and run `go generate ./...` then `go build -o gokapi ./cmd/gokapi`. The custom Dockerfile expects precompiled Linux binaries at `bin/gokapi-amd64` and `bin/gokapi-arm64` for their target architectures; follow the workflow's build flags and Buildx configuration rather than using an upstream image build.



## Authentication and permissions

The built-in GITHUB_TOKEN needs contents: write and packages: write. Docker Hub credentials are not required. Make the GHCR package public for unauthenticated pulls.

## Security and historical images

The web footer uses the fork version embedded from FORK_VERSION at compile time. Upstream API and CLI version metadata remain independent. Do not deploy older fork images, upstream-only images, or historical branch tags against a database with enrolled TOTP accounts. Older binaries ignore the fork's MFA data. The build workflow no longer pulls an upstream release and reapplies a subset of custom patches. This keeps future production images tied to the complete tested fork. See [TOTP operation and recovery](totp.md).

## Nightly synchronization with upstream master

The separate [sync-upstream.yml](../.github/workflows/sync-upstream.yml) workflow runs every day at 02:43 UTC, before the fork master build at 03:17 UTC.

- It fetches `Forceu/Gokapi:master` and checks whether its commits are already included in the fork's `master`.
- When updates exist, it attempts a regular Git merge, preserving commit history.
- `README.md`, `FORK_VERSION` and the entire `.github/workflows/` directory always remain exactly as they were in the fork. This also excludes new upstream workflows instead of importing or enabling them.
- Conflicts in these protected files are resolved by keeping the fork's version. Any other merge conflict stops synchronization without pushing.
- Whitespace warnings inherited from upstream are reported without failing the merge; Go test failures and actual merge conflicts remain blocking.
- A successful merge runs `go generate ./...` and `go test ./... -parallel 8 -count=1 -tags=test,noaws` before writing to `master`.
- It pushes only when merging and testing succeed. GitHub Actions uses the built-in `GITHUB_TOKEN` with `contents: write`.
- A failed run attempts to open a GitHub issue with a link to its logs.

The synchronization workflow also supports a manual `workflow_dispatch` with `dry_run=true` by default. A dry run checks the merge and tests but does not push.

Note: GitHub Actions pushes performed with the built-in `GITHUB_TOKEN` do not normally trigger new `push` workflows. The separate scheduled fork master build reads the synchronized master and publishes the moving production tags after testing. If synchronization finishes after the build begins, the next scheduled or manual build picks up those commits.

Repository branch protection or Actions workflow permissions may block direct pushes. If so, update the repository permissions or use a pull-request-based sync policy.

## Wiki documentation

The fork guides in docs/ are the source of truth for README-linked documentation and the wiki. The wiki publication workflow copies the curated Markdown guides to named Fork-* pages, rewrites internal documentation links for wiki navigation, and updates a managed link section in Home. It does not delete unrelated wiki pages. If the wiki has not been initialized in GitHub or the repository token cannot write to it, publication fails explicitly; see [documentation maintenance](README.md).

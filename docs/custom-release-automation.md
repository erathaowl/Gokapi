# Custom release automation

This fork keeps the upload defaults customization in `patches/upload-defaults.patch` and reapplies it to upstream Gokapi before compiling images.

## Workflow

See [Build custom Gokapi images](../.github/workflows/custom-release.yml) or [run it in GitHub Actions](https://github.com/erathaowl/Gokapi/actions/workflows/custom-release.yml).

- A schedule checks for new upstream stable releases every day at 03:17 UTC.
- `workflow_dispatch` supports `upstream_ref`: leave empty for the latest upstream release, enter a stable version such as `v2.2.5`, or enter `master` for a development image.
- Set the optional `tag_master` input to true when using `upstream_ref=master` to add the moving `master` Docker tag.
- Upstream stable versions older than `v2.2.5` are skipped because the patch targets upstream Gokapi 2.2.5-dev.
- Already-published stable version images are reused. The `upstream` and `latest` aliases are still updated when that version is the latest upstream release.
- After a stable image is published (or an existing image is found), the workflow creates a GitHub Release if it does not exist yet.
- A manual `master` build always re-generates and publishes the `dev` image, regardless of previous runs.
- When a pull request is merged into this fork's `master`, the workflow builds the merged commit from `erathaowl/Gokapi` and publishes `dev` automatically. It does not apply the patch again, because the source already contains the customization. Closing a PR without merging does not start a build.
- Automatic PR-merge builds update only `dev`. The optional `master` tag is controlled exclusively by the manual `tag_master` input.
- The workflow clones upstream, applies the patch with `git apply --3way`, generates assets, runs Go tests, builds AMD64 and ARM64 Linux binaries, then publishes a multi-platform image with Docker Buildx.
- If the patch, tests, binary compilation, or publication fail, the workflow stops and attempts to open a GitHub issue.

## Docker image tags

| Trigger | Image tags |
| --- | --- |
| New compatible upstream release `vX.Y.Z` | `ghcr.io/erathaowl/gokapi:vX.Y.Z`, `:upstream`, `:latest` |
| Manual run for an older supported version | `ghcr.io/erathaowl/gokapi:vX.Y.Z` only |
| Manual run with `upstream_ref=master` | `ghcr.io/erathaowl/gokapi:dev` |
| Manual run with `upstream_ref=master`, `tag_master=true` | `ghcr.io/erathaowl/gokapi:dev`, `:master` |
| Pull request merged into fork `master` | `ghcr.io/erathaowl/gokapi:dev` |

The moving tags `upstream` and `latest` point to the latest compatible upstream release. A failed release build does not move them. Existing versioned images are not rebuilt by default.

## GitHub Releases and exact source snapshots

For each successfully published stable upstream version `vX.Y.Z`, the workflow creates a GitHub Release in this fork named `vX.Y.Z-custom`, linked to an annotated Git tag with the same name.

- The workflow commits the applied patch and generated assets in an isolated checkout of the upstream release. The tag points to this patched source snapshot, not to the fork's moving `master` branch.
- Release notes include the upstream release link, source commit SHA, GHCR image and digest, supported platforms, and configurable upload defaults.
- Manual development builds publish Docker images only. Pull-request merge builds also create a separate fork release if `FORK_VERSION` changes.
- When the Docker tag already exists but the GitHub Release is absent, the workflow reconstructs and tags the patched snapshot and creates the missing Release without rebuilding the image.
- Reruns leave existing GitHub Releases unchanged. If the target Git tag exists but its source tree differs from the newly prepared snapshot, the workflow fails instead of silently changing the tag.
- Creating source tags and releases requires `contents: write` on the workflow's `GITHUB_TOKEN` and permission to push tags to the fork.

Example: upstream `v2.2.5` produces `ghcr.io/erathaowl/gokapi:v2.2.5` and the fork release/tag `v2.2.5-custom`.

## Versioned fork releases

`FORK_VERSION` contains the independent semantic version of this fork. A push to `master` that changes the fork version or the custom release workflow triggers a versioned release after the development build and its tests succeed. This push trigger is independent of pull-request event delivery. The image is published as `vX.Y.Z-fork`, reusing the multi-platform development manifest, and the GitHub Release points to the exact merged commit. Existing fork version tags and images are not overwritten on reruns. This versioning does not modify the underlying upstream application version or move the `latest` and `upstream` image aliases.

The first version, `2.3.0`, introduces file previews and is available as `ghcr.io/erathaowl/gokapi:v2.3.0-fork` once the release workflow succeeds.

## Authentication

GitHub Actions uses `GITHUB_TOKEN` with `packages: write` and `issues: write`; Docker Hub credentials are not needed. To allow pulls without authentication, make the GitHub Container Registry package public after its first publication.

## File preview customization

The preview UI is maintained in `internal/webserver/web/static/js/file_preview.js` and uses the existing authenticated download endpoint. Upstream-based image builds apply `patches/file-preview.patch` for the download view/template changes and copy the canonical JavaScript asset from the fork. Builds from the fork already contain these changes. Run `node --test tests/file_preview.test.cjs` to validate format selection, download response checks and safe Markdown rendering. Keep the patch synchronized if upstream changes the public download page.

## Local verification

From a clean checkout of the relevant upstream commit or tag, apply the patch and run the tests:

```bash
git apply --3way /path/to/Gokapi/patches/upload-defaults.patch
go generate ./...
go test ./... -parallel 8 -count=1 -tags=test,noaws
```

An upstream change can conflict with the patch. In that case the workflow fails without publishing a new image; update and revalidate `patches/upload-defaults.patch`.

## Upstream contribution

The upstream contribution is [Forceu/Gokapi#452](https://github.com/Forceu/Gokapi/pull/452) from `erathaowl:feature/upload-defaults-upstream`. Automation and README changes remain on the fork's `master` without changing that PR.

Available settings: `GOKAPI_DEFAULT_DOWNLOADS` (default `1`) and `GOKAPI_DEFAULT_EXPIRY_DAYS` (default `14`), with `0` meaning unlimited.

## Nightly synchronization with upstream master

The separate [sync-upstream.yml](../.github/workflows/sync-upstream.yml) workflow runs every day at 02:43 UTC, before the release check at 03:17 UTC.

- It fetches `Forceu/Gokapi:master` and checks whether its commits are already included in the fork's `master`.
- When updates exist, it attempts a regular Git merge, preserving commit history.
- `README.md` and the entire `.github/workflows/` directory always remain exactly as they were in the fork. This also excludes new upstream workflows instead of importing or enabling them.
- Conflicts in these protected files are resolved by keeping the fork's version. Any other merge conflict stops synchronization without pushing.
- Whitespace warnings inherited from upstream are reported without failing the merge; Go test failures and actual merge conflicts remain blocking.
- A successful merge runs `go generate ./...` and `go test ./... -parallel 8 -count=1 -tags=test,noaws` before writing to `master`.
- It pushes only when merging and testing succeed. GitHub Actions uses the built-in `GITHUB_TOKEN` with `contents: write`.
- A failed run attempts to open a GitHub issue with a link to its logs.

The synchronization workflow also supports a manual `workflow_dispatch` with `dry_run=true` by default. A dry run checks the merge and tests but does not push.

Note: GitHub Actions pushes performed with the built-in `GITHUB_TOKEN` do not normally trigger new `push` workflows. Therefore a nightly sync does not automatically publish a new `dev` image; `custom-release.yml` still builds `dev` after a merged pull request or a manual master build.

Repository branch protection or Actions workflow permissions may block direct pushes. If so, update the repository permissions or use a pull-request-based sync policy.

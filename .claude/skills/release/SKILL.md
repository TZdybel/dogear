---
name: release
description: Prepare and publish a new version of Dogear.
argument-hint: "[version]"
disable-model-invocation: true
---

# Release Dogear

Version, if given: $ARGUMENTS

Starting this skill is a yes to preparing a release. **It is not a yes to committing, pushing or tagging.** Ask at the two points marked below. A published version is never replaced: a mistake needs a new version.

## 1. Look

- `git status`, `git fetch`, and `git log` and `git diff` since the last tag. Master must not be behind `origin/master`.
- Changes you can't place may belong to the owner or another session. Ask what to do with them; don't include or discard them by yourself.
- `gh pr list`: merging an open `update/yt-dlp` pull request releases a patch version by itself, with everything on master. Agree on the order with the owner.
- Propose a version: patch for fixes, minor for features.

## 2. Check

```sh
gofmt -l cmd internal tools web   # must print nothing
go vet ./...
sh .github/coverage.sh 85         # all tests
go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 diff
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run ./cmd/... ./internal/... ./tools/... ./web/...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

Formatting and lint name the folders, so that scratch code next to them doesn't matter.

- **Model, prompts or `internal/draft` changed:** automated tests use saved answers and can't judge this. Import some real links into a test copy and compare the drafts with their sources.
- **New migration:** `.github/upgrade-test.sh ghcr.io/tzdybel/dogear:latest <new image>` opens data of the last release, as CI does. Also try data with pictures and drafts by hand.
- **Export changed:** load an export from the last released version.
- **Manifest changed** (`id`, `scope`, `start_url` or the share target): tell the owner, because it can break the installed apps.

## 3. Let the owner try it

1. Start `.claude/scripts/test-copy.sh start`, with `--no-ai` if imports don't matter for this release.
2. Check changed screens yourself in a browser at phone size, in light and dark.
3. Give the owner the address and a short list of what to try. Sharing and "keep screen on" need HTTPS, so they can't be tested this way.
4. **Wait for the answer.** Then stop the copy.

## 4. Write

- `version` in `dogear/config.yaml`.
- A `## X.Y.Z` section on top of `dogear/CHANGELOG.md`, for users and in short sentences. If there is a migration, say first that they should make a Home Assistant backup. Check it with `sh .github/changelog.sh X.Y.Z`.
- `README.md`, the guides in `docs/` and `dogear/DOCS.md`, if users notice the change.
- All of this is public: no plans, keys, addresses or other private details.

## 5. Commit

**Ask:** show the version, the changelog and the list of files. After a yes, commit the changes, then `Release X.Y.Z` with only the version and changelog.

## 6. Publish

**Ask again**, naming the commits and the tag. After a yes:

1. `git push origin master`, then wait until CI is green for that commit (`gh run list`, `gh run watch`). If it is red, stop and report.
2. `git tag vX.Y.Z && git push origin vX.Y.Z`. This runs all tests again, then builds the image and the GitHub release.
3. Wait for the release workflow, about ten minutes. Check that the GitHub release is there and that `docker manifest inspect ghcr.io/tzdybel/dogear:X.Y.Z` lists amd64 and arm64.

Never bypass a git hook. If a secret is found, stop.

## 7. Finish

Tell the owner that the update is ready in Home Assistant, what to try there and on a phone, and what was not tested.

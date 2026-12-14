# go-update-action

A GitHub Action (Docker container, Go-based) that checks for new Go versions and opens PRs to update `go.mod`, Dockerfiles, Containerfiles, and GitHub Actions workflow files.

## Features

- Detects both **patch** (1.26.1 → 1.26.2) and **minor** (1.26 → 1.27) Go updates
- Fetches latest stable versions from the official [Go downloads API](https://go.dev/dl/?mode=json)
- Updates:
  - the `go` directive in all `go.mod` and `go.work` files, pinning the exact new Go release and removing `toolchain` directives (see [update strategy](#update-strategy))
  - `FROM golang:…` lines in Dockerfiles/Containerfiles: the official image, by its Docker Hub short name (`golang`, `docker.io/golang`) or under the `library/golang` path of any registry hosting it (e.g. `mirror.gcr.io/library/golang:`), plus references listed in the [`additional-images`](#inputs) input — preserving the registry, tag suffixes like `-alpine`, and multi-stage `AS` clauses. Third-party images that only share the name are left untouched, and so are digest-pinned references (`…@sha256:…`): the digest, not the tag, decides what is pulled, so they are reported instead — in the PR body when a PR is opened, or as a warning in the action log when they are the only items needing attention
  - `ARG`/`ENV` variables (`GO_VERSION`, `GOLANG_VERSION`, `GO_VER`)
  - Hardcoded `go-version:` in `actions/setup-go` workflow steps
- Never touches references already at or above the target version (never-downgrade guard)
- Runs `go mod tidy` with the target Go version via `GOTOOLCHAIN`
- Creates commits via the GitHub Git Data API (no local git needed)
- Opens a PR whenever any file needs updating; `action-taken` is `skipped` when no file needs updating (and also when no newer release exists or a PR is already open)
- Handles duplicate PRs: skips if one already exists, closes-and-replaces if a newer version is available
- Automatically opens a separate suggestion PR to replace hardcoded `go-version:` with `go-version-file: 'go.mod'`
- PR bodies include links to Go release notes, a list of changed files, and any reported digest-pinned references left untouched

## Update strategy

Every Go version reference in the repository is pinned to the exact new Go release, so that the `go` directive alone describes which Go version builds the project (see [ADR-0001](../docs/adr/0001-exact-go-release-pinning.md) for the rationale):

| Reference | Example (from → to 1.27.6) |
|---|---|
| `go` directive | `go 1.26.8` → `go 1.27.6` |
| `toolchain` directive | `toolchain go1.26.8` → *removed* |
| `FROM golang:…` | `FROM mirror.gcr.io/library/golang:1.26.8-alpine AS builder` → `FROM mirror.gcr.io/library/golang:1.27.6-alpine AS builder` |
| `ARG`/`ENV` version variable | `ARG GO_VERSION=1.26.8` → `ARG GO_VERSION=1.27.6` |
| Workflow `go-version:` | `go-version: '1.26'` → `go-version: '1.27.6'` |

In other words:
- the current version is read from the `toolchain` directive of the `go-version-file` if present, from the `go` directive otherwise (a language version such as `go 1.26` is read as `1.26.0`, and trailing comments and toolchain name suffixes such as `go1.26.8.linux-amd64` are tolerated on both directives)
- the `go` directive of every `go.mod` and `go.work` file is set to the new release, unless it already requires a newer version; the guard reads the `go` directive itself, so a `toolchain` directive never masks an outdated `go` directive, and trailing comments are preserved
- every `toolchain` directive (including `toolchain default`) is removed on sight, making the `go` directive the single source of truth for the Go version — unless the file's effective version (its `toolchain` directive if present, its `go` directive otherwise) is newer than the target, in which case the whole file is left untouched
- image references and hardcoded `go-version` values follow the same rule, preserving registries and tag suffixes; prerelease tags such as `golang:1.26rc1` are left untouched — they are not a stable release to pin; two-component values such as `go-version: '1.26'` are pinned to the exact release as well, so the suggestion PR reaches these workflows too; only the official `golang` image is rewritten — by its short name (`golang`, `docker.io/golang`) or under the `library/golang` path of any mirror — plus the images listed in the `additional-images` input
- digest-pinned builder image references — `FROM golang:1.26.8@sha256:…` or tagless `FROM golang@sha256:…` — are never rewritten: the digest decides what is pulled (and a tagless reference carries no version to pin), so they are left untouched and reported for a manual digest update — in the PR body when a PR is opened, or as a warning in the action log when they are the only items needing attention (they alone open no PR); a tagged reference already at or above the target is not reported at all (the never-downgrade guard runs first), a tagless one always is
- nothing is ever downgraded, a module's effective Go release included: references already at or above the target version are left untouched, and so is a whole `go.mod`/`go.work` file whose `toolchain` directive exceeds the target — removing it would silently downgrade the module, so normalization waits for a later release

CI resolves the exact toolchain through `go-version-file: 'go.mod'` (the action suggests this migration in a dedicated PR, since `actions/setup-go` v6 and later set `GOTOOLCHAIN=local` — v5 and older do not, leaving Go's default `GOTOOLCHAIN=auto` in place, and Go may then download a newer toolchain than the installed release when a module requires one; an explicit `GOTOOLCHAIN: local` prevents toolchain switching), and development machines resolve it through Go's default `GOTOOLCHAIN=auto`.

## Inputs

| Input | Required | Default | Description |
|---|---|---|---|
| `type` | Yes | — | Update type: `patch` or `minor` |
| `token` | Yes | — | GitHub token (GitHub App token recommended to trigger downstream workflows) |
| `go-version-file` | No | `go.mod` | Path to `go.mod` for current version detection |
| `paths` | No | `.` | Directories to scan for files to update (newline-separated) |
| `labels` | No | `go-update` | Labels to apply to PRs (newline-separated) |
| `exclude` | No | — | Glob patterns to exclude files from updates (newline-separated) |
| `branch-prefix` | No | repository name | Prefix for branch names, separated by `/` |
| `additional-images` | No | — | Additional `golang` builder image references to update in Dockerfiles/Containerfiles, without the tag (newline-separated, e.g. `registry.corp:5000/golang`) |

## Outputs

| Output | Description |
|---|---|
| `pr-url` | URL of the created PR (empty if skipped) |
| `action-taken` | `created`, `skipped`, or `replaced` |

## Usage

Create a workflow with two separate jobs — one for patch updates, one for minor updates — running on a daily cron schedule:

```yaml
name: Go Version Update

on:
  schedule:
    - cron: '0 6 * * *' # 6 AM UTC

permissions:
  contents: read

jobs:
  go-patch-update:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          persist-credentials: false
      - uses: actions/create-github-app-token@v3
        id: app-token
        with:
          client-id: ${{ secrets.GO_VERSION_UPDATER_APP_CLIENT_ID }}
          private-key: ${{ secrets.GO_VERSION_UPDATER_APP_PRIVATE_KEY }}
          permission-contents: write
          permission-pull-requests: write
      - uses: codeready-toolchain/toolchain-cicd/go-update-action@master
        with:
          type: patch
          token: ${{ steps.app-token.outputs.token }}

  go-minor-update:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          persist-credentials: false
      - uses: actions/create-github-app-token@v3
        id: app-token
        with:
          client-id: ${{ secrets.GO_VERSION_UPDATER_APP_CLIENT_ID }}
          private-key: ${{ secrets.GO_VERSION_UPDATER_APP_PRIVATE_KEY }}
          permission-contents: write
          permission-pull-requests: write
      - uses: codeready-toolchain/toolchain-cicd/go-update-action@master
        with:
          type: minor
          token: ${{ steps.app-token.outputs.token }}
```

### Runner and version pinning

The action runs in a container, so it requires a Linux runner (e.g. `ubuntu-latest`). There is no need to set up Go in the calling workflow.

Using `@master` runs the image pinned in `action.yml` on the `master` branch, which changes whenever a new image is published.
To control when you pick up a new version, pin the action to a commit SHA instead:

```yaml
- uses: codeready-toolchain/toolchain-cicd/go-update-action@<commit-sha> # master
```

### Why a GitHub App token?

PRs created with the default `GITHUB_TOKEN` do **not** trigger other workflows (e.g., CI on the PR). Using a [GitHub App token](https://github.com/actions/create-github-app-token) ensures your CI pipeline runs on the update PRs.

### Required GitHub App permissions

The GitHub App needs these **repository** permissions:

| Permission | Access | Why |
|---|---|---|
| **Contents** | Read & Write | Create branches and commits via the Git Data API |
| **Pull requests** | Read & Write | Open, close, and list PRs |
| **Metadata** | Read-only | Required by all GitHub Apps (granted automatically) |

Optionally, if you want the action to apply labels to PRs (default: `go-update`):

| Permission | Access | Why |
|---|---|---|
| **Issues** | Read & Write | GitHub's API manages labels through the Issues permission, even on pull requests |

No organization-level permissions are needed.

### Scanning multiple directories

```yaml
- uses: codeready-toolchain/toolchain-cicd/go-update-action@master
  with:
    type: patch
    token: ${{ steps.app-token.outputs.token }}
    paths: |
      .
      tools/
      services/api/
```

### Excluding files

```yaml
- uses: codeready-toolchain/toolchain-cicd/go-update-action@master
  with:
    type: patch
    token: ${{ steps.app-token.outputs.token }}
    exclude: |
      legacy/*
      test/fixtures/*
```

### Overriding the branch prefix

Branch names default to `<repository-name>/go-update-X.Y.Z`, which avoids collisions when multiple repositories run the action (e.g. via a shared GitHub App installation). Override it explicitly if needed:

```yaml
- uses: codeready-toolchain/toolchain-cicd/go-update-action@master
  with:
    type: patch
    token: ${{ steps.app-token.outputs.token }}
    branch-prefix: my-custom-prefix
```

### Updating additional builder images

Only the official `golang` image is updated, by its Docker Hub short name (`golang`) or under the `library/golang` path of any registry hosting it (e.g. `mirror.gcr.io/library/golang`, `public.ecr.aws/docker/library/golang`, or an internal pull-through proxy). If your registry mirrors it under a different path, or you maintain your own builder image, list its reference (without the tag) explicitly:

```yaml
- uses: codeready-toolchain/toolchain-cicd/go-update-action@master
  with:
    type: patch
    token: ${{ steps.app-token.outputs.token }}
    additional-images: |
      registry.corp:5000/golang
```

Third-party images that only share the `golang` name (e.g. `myteam/golang`) are never updated unless listed here.

## Architecture

```
go-update-action/
├── action.yml                    # Docker action definition (uses the quay.io image)
├── Containerfile                 # Image published to quay.io/codeready-toolchain/go-update-action
├── main.go                       # Entry point
├── cmd/
│   └── root.go                   # Cobra CLI — orchestrates the full flow
├── internal/
│   ├── goversion/
│   │   ├── version.go            # Version parsing and comparison
│   │   ├── directives.go         # Read and rewrite Go versions in go.mod/go.work directives
│   │   └── detect_release.go     # Fetch latest releases from Go API
│   ├── updater/
│   │   ├── updater.go            # File scanning orchestration
│   │   ├── gomod_updater.go      # go.mod / go.work updates
│   │   ├── dockerfile_updater.go # Dockerfile/Containerfile updates
│   │   └── workflow_updater.go   # GitHub Actions workflow updates
│   └── github/
│       └── client.go             # GitHub API client (Git Data API, PRs, labels)
└── Makefile
```

**Flow:** CLI parses flags → reads current version from `go.mod` → fetches latest releases → determines target version → checks for existing PRs → scans and edits files (`go.mod`, `go.work`, Dockerfiles/Containerfiles, workflows) → runs `go mod tidy` → creates commit via Git Data API → opens PR.

## PR conventions

- **Branch names:** `<branch-prefix>/go-update-1.26.2` — `branch-prefix` defaults to the repository name, so that branch names don't clash across repositories sharing the same GitHub App installation
- **PR titles:** `chore: bump Go from 1.26.1 to 1.26.2`
- **Labels:** `go-update` for version update PRs, `go-version-file` for suggestion PRs
- **PR body:** includes release notes link, list of changed files, and warnings if `go mod tidy` failed

## Container image

The action runs the `quay.io/codeready-toolchain/go-update-action` image, built from the `Containerfile`.
On every push to `master` that affects the image, the [publish workflow](../.github/workflows/go-update-action-publish.yml)
pushes an image tagged with the short commit SHA (and `latest`), then opens a PR to pin that tag in `action.yml`.
This way, each commit of the action references a specific image rather than `latest`.

## Build & Test

```bash
make build        # compile binary to ./bin/go-update
make test         # run all tests: go test ./... -v --failfast
make lint         # run golangci-lint
make install      # build and move binary to $GOPATH/bin
```

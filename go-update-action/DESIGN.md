# Design decisions for go-update-action

This document captures the design discussion that shaped the go-update-action. Each decision is recorded with the alternatives considered and the rationale for the choice made.

## Round 1 — Root decisions

### Q1: Deployment model

**Decision:** Per-repo installation.

Each target repo runs the action in its own workflows using the default `GITHUB_TOKEN` (or a GitHub App token). This follows GitHub Actions conventions and avoids cross-repo token management. The alternative — a central scanner that opens PRs across many repos — would require a PAT or GitHub App with write access to all target repos, making permissions harder to scope.

### Q2: Trigger mechanism

**Decision:** Scheduled cron (daily).

The action runs on a daily schedule, checks the current latest Go version against what's in the repo, and opens a PR if there's a mismatch. This is self-contained with no external infrastructure needed. Go releases are infrequent enough that a daily check is cheap. Alternatives considered: external webhook/dispatch (adds infrastructure) and manual-only (misses updates).

### Q3: Version scope

**Decision:** Both patch and minor updates, as separate PRs.

The action detects both patch updates (1.26.1 → 1.26.2) and minor updates (1.26 → 1.27). These are opened as separate PRs because they serve different purposes: patch updates are typically safe security/bug fixes, while minor updates may require code changes and more review. Minor update PRs target the latest patch of the next minor line (e.g., 1.26.1 → 1.27.2, not 1.27.0).

### Q4: Code location

**Decision:** New directory `go-update-action/` in the existing toolchain-cicd monorepo.

This follows the existing pattern of the monorepo (which already has `govulncheck-action/`, `gomod-check/`, etc.) and shares CI infrastructure.

## Round 2 — Shape of the action

### Q5: Version detection source

**Decision:** Official Go API at `go.dev/dl/?mode=json`.

This is the authoritative source for stable Go releases, requires no authentication, and returns structured JSON with version strings and file metadata. It typically returns the two latest minor release lines (e.g., 1.26.x and 1.25.x). Version parsing (extracting major/minor/patch from strings like `go1.26.6`) is handled by the action since the API does not provide separate version fields.

### Q6: File discovery scope

**Decision:** Scan `go.mod`, `Dockerfile*`, `Containerfile*`, and hardcoded `go-version` in `actions/setup-go` workflow steps.

The action scans broadly but stays focused on Go-specific files. Files like `.go-version` (goenv), `.tool-versions` (asdf), and other tool-specific files are excluded from the initial version to keep it focused — they can be added later.

### Q7: PR strategy

**Decision:** Separate PRs for patch and minor updates.

One invocation per update type via a `--type=patch|minor` flag. The calling workflow runs two separate jobs. This keeps each PR focused and allows different review processes.

### Q8: Duplicate PR handling

**Decision:** Skip if a PR for the same target version exists; close-and-replace if the target version has moved.

When the action runs daily and finds an open PR for "update to Go 1.26.2", it skips. If 1.26.3 is released while the 1.26.2 PR is still open, the action closes the old PR, deletes its branch, and opens a new one with the updated title.

### Q9: go.mod update depth

**Decision:** Edit the `go` directive and run `go mod tidy`.

The action edits the `go` directive in `go.mod`, then runs `go mod tidy` with the target Go version to ensure `go.sum` is consistent. If `go mod tidy` fails, the PR is still created with a warning in the body. Testing is left to the repo's CI pipeline on the resulting PR.

## Round 3 — Implementation details

### Q10: Dockerfile/Containerfile pattern matching

**Decision:** Cover all common patterns.

> **Updated:** superseded in part by [ADR-0001](../docs/adr/0001-exact-go-release-pinning.md) (see Round 9 below) — `FROM` references now also match registry-qualified images (eg: `mirror.gcr.io/library/golang:`) and are pinned to the exact Go release.

The action matches:
- `FROM golang:X.Y.Z` lines (preserving suffixes like `-alpine`, `-bookworm` and multi-stage `AS builder` clauses)
- `ARG GO_VERSION=X.Y.Z` and `ENV GO_VERSION=X.Y.Z` (also `GOLANG_VERSION`, `GO_VER`)

### Q11: Setup-go version references

**Decision:** Update hardcoded versions and open a separate suggestion PR.

When the action finds hardcoded `go-version: '1.26.1'` in workflow files, it updates the version in the main PR. It also opens a separate PR (labeled `go-version-file`) suggesting the switch to `go-version-file: 'go.mod'`, which is the better long-term pattern. This keeps the version update PR clean while nudging toward the better approach.

### Q12: Branch naming

**Decision:** `go-update-X.Y.Z` (e.g., `go-update-1.26.2`).

Simple, no type prefix (patch/minor). The PR title already conveys the nature of the update.

### Q13: PR labels

**Decision:** `go-update` label on version update PRs, `go-version-file` on suggestion PRs.

Lightweight, useful for filtering and dashboard queries. Reviewers are not auto-assigned — that's left to CODEOWNERS or other automation.

### Q14: Action inputs

**Decision:** Five inputs with defaults.

| Input | Default | Format |
|---|---|---|
| `type` | (required) | `patch` or `minor` |
| `token` | (required) | GitHub App token |
| `go-version-file` | `go.mod` | path |
| `paths` | `.` | newline-separated |
| `labels` | `go-update` | newline-separated |
| `exclude` | (empty) | newline-separated glob patterns |
| `branch-prefix` | repository name | `/`-separated prefix (see [Q37](#q37-branch-prefix-input)) |
| `additional-images` | (empty) | newline-separated image references (see [Q40](#q40-which-golang-image-references-are-rewritten)) |

### Q15: Go toolchain source

**Decision:** Docker container action, using a prebuilt image.

The action runs the prebuilt `quay.io/codeready-toolchain/go-update-action` image (built from the `Containerfile` and published on every push to `master`), which is based on the official `golang` image. This avoids installing Go and compiling the binary on every run. The binary uses `GOTOOLCHAIN=goX.Y.Z` to let Go auto-download the target version for `go mod tidy`.

## Round 4 — Mechanics

### Q16: `paths` input format

**Decision:** Newline-separated.

This is the convention used by most GitHub Actions (e.g., `paths`, `labels` in actions like `labeler`) and reads cleanly in multiline YAML:
```yaml
paths: |
  .
  tools/
  services/api/
```

### Q17: PR creation mechanism

**Decision:** `google/go-github` library for all GitHub API interactions.

No third-party actions (like `peter-evans/create-pull-request`) are used, for security reasons. The Go binary handles the full lifecycle: finding existing PRs, creating branches, creating commits via the Git Data API, and opening PRs — all through the `go-github` library.

### Q18: go.mod directives

**Decision:** Bump the `toolchain` directive when present, the `go` directive otherwise.

> **Updated:** superseded by [ADR-0001](../docs/adr/0001-exact-go-release-pinning.md) (see Round 9 below) — the `go` directive is now set to the exact target release on every update (patch and minor alike), and `toolchain` directives are removed on sight.

Since Go 1.21, `go.mod` has both a `go` directive (minimum version required by the module and its consumers) and an optional `toolchain` directive (version used to build the module). `go mod tidy` does not bump the `toolchain` directive on its own, so the action handles it explicitly:

- The current version is read from the `toolchain` directive if present, from the `go` directive otherwise.
- If the `toolchain` directive matches the current version, it is updated to the target version. The `go` directive is only updated if it has the same version (e.g. `go 1.26.5` + `toolchain go1.26.5`), so that the minimum version required by consumers is not raised.
- If there is no `toolchain` directive, the `go` directive is updated. When the `go` directive is a language version without patch (e.g. `go 1.26`), a `toolchain` directive is added instead.
- On a minor version upgrade (e.g. `1.26.8` → `1.27.3`), the `go` directive is left unchanged when there is a `toolchain` directive, even if both have the same version: `go 1.26.8` + `toolchain go1.26.8` becomes `go 1.26.8` + `toolchain go1.27.3`, and `go 1.26` + `toolchain go1.26.8` becomes `go 1.26` + `toolchain go1.27.3`. When there is no `toolchain` directive, the `go` directive is also left unchanged and a `toolchain` directive is added: `go 1.26.8` becomes `go 1.26.8` + `toolchain go1.27.3`, and `go 1.26` becomes `go 1.26` + `toolchain go1.27.3`.
- A `toolchain default` directive (or any other value that is not a `goX.Y.Z` version) is never changed, and no other `toolchain` directive is added, since a `go.mod` file can only have one. On patch upgrades, the `go` directive is still updated if it is a full version matching the current version (e.g. `go 1.26.8` + `toolchain default` becomes `go 1.26.9` + `toolchain default`), while a language version is left unchanged (e.g. `go 1.26` + `toolchain default` is not modified).

### Q19: PR body content

**Decision:** Changelog-linked.

PR body includes:
- Version bump summary (from → to)
- Link to Go release notes at `go.dev/doc/devel/release`
- List of changed files
- Warning section if `go mod tidy` failed

### Q20: Invocation model

**Decision:** One update per invocation with a `--type` flag.

The binary handles one update type per run. The action's calling workflow runs two separate jobs (one for patch, one for minor), giving clean isolation — if one fails, the other still runs.

## Round 5 — Execution flow and auth

### Q21: Authentication

**Decision:** GitHub App token via `actions/create-github-app-token`.

A GitHub App token avoids personal access tokens and ensures that PRs created by the action trigger downstream workflows (CI, linters, etc.). The `actions/create-github-app-token` action is official GitHub infrastructure (under the `actions` org), not third-party.

### Q22: Git operations

**Decision:** Git Data API (fully API-driven).

Commits are created via the GitHub Git Data API (create blobs → create tree → create commit → update ref). This is fully API-driven with no dependency on the `git` CLI. More complex code, but more portable and avoids local git state management.

### Q23: Existing PR detection

**Decision:** Search by label.

The action searches for open PRs with the `go-update` label, then parses the branch name to determine the target version. This is reliable and independent of branch naming conventions or title formatting.

### Q24: Suggestion PR lifecycle

**Decision:** Automatic side-effect with a dedicated label.

When the binary scans workflow files and finds hardcoded `go-version:`, it opens a suggestion PR automatically — but only if no PR with the `go-version-file` label already exists. This prevents duplicates across the patch and minor invocations running in separate jobs.

### Q25: Working tree between invocations

**Decision:** Separate jobs.

Each update type runs in its own job with a fresh checkout. No working tree reset is needed between invocations. If one job fails, the other still runs independently. The ~30s overhead of a second checkout + setup-go is worth the clean isolation.

## Round 6 — Execution model and auth details

### Q26: GitHub App token provisioning

**Decision:** Use `actions/create-github-app-token`.

This official GitHub action handles JWT generation and token exchange. It's battle-tested and maintained by GitHub, saving the effort of writing/maintaining JWT exchange code in the Go binary.

### Q27: Single job vs. separate jobs

**Decision:** Separate jobs.

Confirmed from Q25. Each job is independent: if the minor update has a `go mod tidy` error, the patch update still runs. No shared state to manage.

### Q28: Go version for `go mod tidy`

**Decision:** `GOTOOLCHAIN=goX.Y.Z` environment variable.

The binary sets this env var before running `go mod tidy`. Go's built-in toolchain management (since Go 1.21) automatically downloads and uses the right version. No two-phase composite action needed, no extra setup steps.

### Q29: Suggestion PR label

**Decision:** `go-version-file`.

Specific, self-explanatory, and distinct from `go-update`. Used to detect existing suggestion PRs and prevent duplicates.

### Q30: Action outputs

**Decision:** `pr-url` and `action-taken`.

- `pr-url`: URL of the created PR (empty if skipped)
- `action-taken`: `created`, `skipped`, or `replaced`

Useful for downstream notification steps (e.g., "Slack me when a Go update PR is created") even on cron-triggered runs.

## Round 7 — Edge cases and final details

### Q31: PR title format

**Decision:** `chore: bump Go from 1.26.1 to 1.26.2`.

Follows conventional commits. Including the "from" version makes the PR list scannable at a glance.

### Q32: Multiple go.mod files

**Decision:** Update all `go.mod` files found under configured paths.

> **Updated:** qualified by the never-downgrade guard of [ADR-0001](../docs/adr/0001-exact-go-release-pinning.md) — `go.mod`/`go.work` files already at or above the target version are left untouched.

If a repo has multiple Go modules (e.g., `./go.mod` and `tools/go.mod`), the action updates all of them for consistency. The `exclude` input handles exceptions.

### Q33: Docker image scope

**Decision:** Only `golang:` official images.

> **Updated:** superseded in part by [ADR-0001](../docs/adr/0001-exact-go-release-pinning.md) — references to the `golang` image are now matched and updated wherever it is hosted (eg: `mirror.gcr.io/library/golang:`), preserving the registry and tag suffixes. Restricted further by [Q40](#q40-which-golang-image-references-are-rewritten): only the official image's short name and `library/golang` mirror paths, plus the `additional-images` input anticipated below.

The action only matches `golang:` images (the official Docker Hub image). Custom registry images (e.g., `custom-registry.io/myteam/go-builder:1.26.1`) are not updated. An `additional-images` input can be added later if needed.

### Q34: `go mod tidy` failure handling

**Decision:** Create the PR anyway with a warning in the body.

If `go mod tidy` fails with the target Go version, the PR is still created. The PR body includes a warning section with the error output. This ensures the team is notified about the new Go version even if tidy fails, and the developer can fix the issue manually.

### Q35: Already on latest version

**Decision:** Log and exit 0.

If the repo is already on the latest Go version (or ahead of what the API returns, e.g., using a release candidate), the action logs "already on latest" and exits cleanly. No PR is created, and `action-taken` is set to `skipped`.

### Q36: Version pinning

**Decision:** No `max-version` input for now.

If a repo is constrained to a specific Go version due to a dependency, it should simply not run the action. Adding a `max-version` input later is trivial if the need arises.

## Round 8 — Branch name collisions across repositories

### Q37: `branch-prefix` input

**Decision:** Add a `branch-prefix` input, defaulting to the repository name, separated from the rest of the branch name by `/`.

Some automation (e.g. a shared GitHub App installation, or tooling that mirrors branches across repos) can end up operating on multiple repositories of the same org concurrently. Since branch names were only `go-update-X.Y.Z` (see Q12), two repos updating to the same target version at the same time could clash if branches are ever created or referenced outside their own repo context. Prefixing with the repository name by default (e.g. `my-repo/go-update-1.26.2`) resolves this without requiring any configuration, while still allowing an explicit override via the `branch-prefix` input for cases where the repository name itself is not a suitable or unique prefix.

## Round 9 — Exact release pinning

> Recorded in [ADR-0001](../docs/adr/0001-exact-go-release-pinning.md). Supersedes the go.mod strategy of Q18, extends Q10 and Q33, and qualifies Q32 with a never-downgrade guard.

### Q38: Version references and never-downgrade guard

**Decision:** Pin every Go version reference to the exact Go release.

On each update (patch or minor), the `go` directive of every `go.mod`/`go.work` file is set to the target release X.Y.Z, and `toolchain` directives (including `toolchain default`) are removed wherever they appear — except in files whose effective version is newer than the target, which are left untouched altogether (see the guard below): the `go` directive is the single source of truth for the required toolchain, resolved by `GOTOOLCHAIN=auto` on development machines and by `go-version-file: 'go.mod'` in CI (where `actions/setup-go` v6 and later set `GOTOOLCHAIN=local` — v5 and older do not, leaving Go's default `GOTOOLCHAIN=auto` in place, and Go may then download a newer toolchain than the installed release when a module requires one; an explicit `GOTOOLCHAIN: local` prevents toolchain switching). Builder image references (`FROM golang:…`, including registry-qualified images such as `mirror.gcr.io/library/golang:`), the `ARG`/`ENV` variables carrying the Go version, and hardcoded workflow `go-version:` values — two-component ones such as `go-version: '1.26'` included — are all written as the exact X.Y.Z release, preserving registries and tag suffixes. Prerelease tags (eg: `golang:1.26rc1`) are left untouched — a prerelease is not a stable release to pin; the tag match requires a tag boundary (a space, a `@` digest pin, or the end of the line) after the version and suffix, so such a tag is never partially matched and corrupted. Digest-pinned builder image references are the exception — see [Q41](#q41-how-are-digest-pinned-builder-images-handled).

No reference is ever rewritten to an older release than it already carries: references already at or above the target version are left untouched — a module's effective Go release included. A `go.mod`/`go.work` file whose effective version (its `toolchain` directive if present, its `go` directive otherwise) is newer than the target is left untouched altogether: removing its `toolchain` directive would silently downgrade the module's effective release, breaching the guard, so normalization waits for a release that catches up (typically a nested module — the target is computed from the single `go-version-file`). At or below the target, stripping the `toolchain` directive only moves the effective version up, and the removed directive can no longer mask an outdated `go` directive. A PR is opened whenever any file needs updating (`action-taken` is `skipped` when no file needs updating — and also when no newer release exists or a PR is already open), which also makes `toolchain`-directive removals and image normalizations reachable on their own.

### Q39: Reading Go versions from go.mod/go.work directives

**Decision:** One shared implementation, tolerant of toolchain name suffixes and trailing comments.

Both the action (to detect whether an update is available) and the updater (for its never-downgrade guard) read Go versions from `go.mod`/`go.work` directives, and their regexes had drifted: the updater stripped `toolchain` directives carrying name suffixes (eg: `go1.26.8.linux-amd64`) while the action's reading required an exact `goX.Y.Z` and silently fell back to the `go` directive. The reading and rewriting of the directives now live in `internal/goversion` (`CurrentVersion` — toolchain-first, `GoDirectiveVersion` — `go` directive only, `SetGoDirective`) and are shared by both packages, so they cannot drift again; toolchain name suffixes and trailing comments are tolerated everywhere.

Trailing comments are tolerated on the `go` directive as well: `goDirectiveRe` initially required an exact `go X.Y[.Z]` line, so a commented directive (eg: `go 1.26.4 // pinned`) was invisible to the reader — blinding the never-downgrade guard while the `toolchain` directive was still stripped unconditionally, silently downgrading the module. `SetGoDirective` preserves the comment when it rewrites the directive.

### Q40: Which `golang` image references are rewritten?

**Decision:** The official image and explicitly trusted references only.

Round 9 (see Q38) matched the `golang` image wherever it was hosted, which was too broad: any `<namespace>/golang:<version>` reference was rewritten, including third-party images that only share the name (eg: `myteam/golang`, `ghcr.io/someorg/golang`) and whose rewritten tag may not exist — or point at an unrelated image.

A mirror cannot be verified at rewrite time, so "actual mirror" is defined by shape: the official image is rewritten by its Docker Hub short name (`golang:…`, and its fully qualified `docker.io/golang:` form — an explicit alternative, since making `library/` optional in the general pattern would also match third-party `myteam/golang` references) and under the `library/golang` path of any registry hosting it (eg: `mirror.gcr.io/library/golang:`, `public.ecr.aws/docker/library/golang:`, internal pull-through proxies), since mirrors preserve the upstream `library` namespace. Everything else requires an explicit opt-in through the `additional-images` input (image references without their tag, eg: `registry.corp:5000/golang`), which the never-downgrade guard applies to as well.

### Q41: How are digest-pinned builder images handled?

**Decision:** Left untouched, and listed in the PR body.

A `FROM golang:1.26.8@sha256:…` reference pulls by digest: the tag is only a label. Rewriting it to `golang:1.26.9@sha256:…` (keeping the old digest) would keep building with 1.26.8 while the file claims 1.26.9 — a merged "Go bump" PR would falsely record the new release, a security one included, as adopted. Resolving a digest to a release requires registry access the updater does not have, so it refuses to rewrite these lines and reports them instead. Only references whose tag is below the target are reported: the never-downgrade guard runs first, so a tag at or above the target is not the updater's business. Tagless references (`FROM golang@sha256:…`) are reported unconditionally — without a tag there is no version to compare against the target, so the guard cannot run, and reporting is the safe choice. The PR body lists them under "Digest-pinned references left untouched" with a note to update the digest manually; when no PR is opened (nothing else to change), the action log carries the warning instead.

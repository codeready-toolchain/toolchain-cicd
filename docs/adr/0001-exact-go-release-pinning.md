---
status: accepted
date: 2026-12-11
---

# Pin every Go reference to the exact Go release

When the go-update-action adopts a new stable Go release (a patch or minor release within the current major), it writes that exact release into every Go version reference in the caller repository: the `go` directive of every `go.mod` and `go.work`, the builder image tags in `Dockerfile*`/`Containerfile*` — only the official image, by its Docker Hub short name (`golang`, `docker.io/golang`) or under the `library/golang` path of any registry hosting it (e.g. `mirror.gcr.io/library/golang:1.27.6-alpine`), plus the references listed in the `additional-images` input; third-party images that only share the name are left untouched, and so are digest-pinned references (tagged or tagless), reported for a manual digest update since the digest, not the tag, decides what is pulled — in the PR body when a PR is opened, as a warning in the action log when they are the only items needing attention (they alone open no PR), and not at all for a tagged reference already at or above the target (never-downgrade guard; a tagless one always is, having no version to compare) — the `ARG`/`ENV` variables that carry the builder image version (`GO_VERSION`, `GOLANG_VERSION`, `GO_VER`), and hardcoded `go-version` values in workflows. `toolchain` directives are deleted wherever they appear — the `go` directive alone is the single source of truth for the required toolchain, resolved by `GOTOOLCHAIN=auto` on development machines — except in files whose effective release (their `toolchain` directive's if present, their `go` directive's otherwise) is newer than the target: deleting a newer `toolchain` would downgrade the module's effective release, so those files are left untouched until a release catches up. New major Go releases are ignored, and the action never rewrites a reference — a module's effective release included — to an older release than it already carries (never-downgrade guard).

## Considered Options

- **Capability floor + `toolchain` pinning** (previous behavior): keep `go` at the old minimum and carry the new release in a `toolchain` directive. Rejected: the two directives drift apart across modules, and the update rules degenerate into a case-by-case truth table.
- **Floating minor image tags** (e.g. `golang:1.27`): rejected: builder images would change silently on every patch release, out of step with the exact-pinned `go` directives, and builds would stop being reproducible.

## Consequences

- `actions/setup-go` v6 and later set `GOTOOLCHAIN=local`, so CI never auto-switches toolchains on those versions; v5 and older do not, leaving Go's default `GOTOOLCHAIN=auto` in place — Go may then download a newer toolchain than the installed release when a module requires one, and an explicit `GOTOOLCHAIN: local` is needed there to keep the guarantee. Hardcoded `go-version` values must be rewritten to the exact release, and repos are continuously nudged (via the suggestion PR) to switch to `go-version-file: 'go.mod'`, which installs exactly the declared release.
- Builder images move on every patch release, not only minor ones; in exchange, exact tags are immutable and builds are reproducible.
- Rollout is self-healing: existing `toolchain` directives, stale or differently-shaped version references are normalized to this policy on the action's next run.

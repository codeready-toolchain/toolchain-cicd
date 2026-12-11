package updater

import (
	"os"
	"regexp"
	"strings"

	"github.com/codeready-toolchain/toolchain-cicd/go-update-action/internal/goversion"
)

var (
	// matches `FROM` lines referencing the `golang` builder image, with an optional
	// registry/namespace prefix (eg: `mirror.gcr.io/library/golang:`), a `X.Y` or
	// `X.Y.Z` version and an optional tag suffix (eg: `-alpine`)
	fromGolangRe = regexp.MustCompile(
		`(?m)^(FROM\s+)((?:[A-Za-z0-9.-]+(?::\d+)?/)?(?:[A-Za-z0-9.-]+/)*golang:)(\d+\.\d+(?:\.\d+)?)(-[A-Za-z0-9._-]+)?(.*)$`)

	// matches `ARG`/`ENV` declarations carrying the Go version of the builder image,
	// as a `X.Y` or `X.Y.Z` version
	goVersionArgRe = regexp.MustCompile(
		`(?m)^((?:ARG|ENV)\s+(?:GO_VERSION|GOLANG_VERSION|GO_VER)\s*=\s*)(\d+\.\d+(?:\.\d+)?)(\s*)$`)
)

// updateDockerfile pins the references to the Go release in a Dockerfile or Containerfile
// to the target version:
//   - `FROM` lines using the `golang` image are rewritten to the target version,
//     preserving the registry, the tag suffix (eg: `-alpine`) and the rest of the line
//     (eg: ` AS builder`)
//   - `ARG`/`ENV` variables carrying the Go version are rewritten as well
//
// References older than the target version are rewritten; references already at the
// target or at a newer version are left untouched (never-downgrade guard).
func updateDockerfile(path, rel, to string) (*FileChange, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	target, err := goversion.Parse(to)
	if err != nil {
		return nil, err
	}

	old := string(content)
	updated := old

	updated = fromGolangRe.ReplaceAllStringFunc(updated, func(match string) string {
		sub := fromGolangRe.FindStringSubmatch(match)
		if !needsUpdate(sub[3], target) {
			return match
		}
		return sub[1] + sub[2] + to + sub[4] + sub[5]
	})

	updated = goVersionArgRe.ReplaceAllStringFunc(updated, func(match string) string {
		sub := goVersionArgRe.FindStringSubmatch(match)
		if !needsUpdate(sub[2], target) {
			return match
		}
		return sub[1] + to + sub[3]
	})

	updated = strings.TrimRight(updated, "\n") + "\n"
	old = strings.TrimRight(old, "\n") + "\n"

	if updated == old {
		return nil, nil
	}

	return &FileChange{
		Path:       rel,
		OldContent: old,
		NewContent: updated,
	}, nil
}

// needsUpdate returns true if the given version is valid and older than the target
func needsUpdate(v string, target goversion.Version) bool {
	parsed, err := goversion.Parse(v)
	return err == nil && parsed.Compare(target) < 0
}

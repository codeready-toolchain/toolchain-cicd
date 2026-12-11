package updater

import (
	"os"
	"regexp"

	"github.com/codeready-toolchain/toolchain-cicd/go-update-action/internal/goversion"
)

var (
	goDirectiveRe = regexp.MustCompile(`(?m)^go\s+(\d+\.\d+(?:\.\d+)?)[ \t]*(\r?)$`)

	// matches any `toolchain` directive line, including `toolchain default`, along
	// with the blank line separating it from the previous line, if any
	toolchainDirectiveRe = regexp.MustCompile(`(?m)^(\r?\n)?toolchain[ \t]+[^\r\n]*\r?\n?`)

	// matches the version of a `toolchain goX.Y.Z` directive, excluding the `go` prefix
	toolchainVersionRe = regexp.MustCompile(`(?m)^toolchain[ \t]+go(\d+\.\d+(?:\.\d+)?)`)
)

// updateGoMod pins the version of a `go.mod` or `go.work` file to the target Go release:
//   - the `go` directive is set to the target version, unless the file already requires
//     a newer version (never-downgrade guard: the current version is read from the
//     `toolchain` directive if present, from the `go` directive otherwise — in which
//     case a language version such as `go 1.26` is read as `1.26.0`)
//   - `toolchain` directives are removed entirely (including `toolchain default`),
//     so that the `go` directive is the single source of truth for the Go version
func updateGoMod(path, rel, to string) (*FileChange, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	old := string(content)
	// the `toolchain` directive is removed even if the `go` directive is not updated
	updated := toolchainDirectiveRe.ReplaceAllString(old, "")

	target, err := goversion.Parse(to)
	if err != nil {
		return nil, err
	}
	if current := currentVersion(old); current != nil && current.Compare(target) < 0 {
		updated = goDirectiveRe.ReplaceAllStringFunc(updated, func(match string) string {
			sub := goDirectiveRe.FindStringSubmatch(match)
			cr := sub[2] // preserve CRLF line endings
			return "go " + to + cr
		})
	}

	if updated == old {
		return nil, nil
	}

	return &FileChange{
		Path:       rel,
		OldContent: old,
		NewContent: updated,
	}, nil
}

// currentVersion returns the version effectively used to build the module or workspace:
// the one from the `toolchain` directive if present, from the `go` directive otherwise,
// or nil if neither contains a version
func currentVersion(content string) *goversion.Version {
	for _, re := range []*regexp.Regexp{toolchainVersionRe, goDirectiveRe} {
		if match := re.FindStringSubmatch(content); match != nil {
			if v, err := goversion.Parse(match[1]); err == nil {
				return &v
			}
		}
	}
	return nil
}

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
)

// updateGoMod pins the version of a `go.mod` or `go.work` file to the target Go release:
//   - the `go` directive is set to the target version, unless it already requires
//     a newer version (never-downgrade guard; a language version such as `go 1.26`
//     is read as `1.26.0`)
//   - `toolchain` directives are removed entirely (including `toolchain default`),
//     so that the `go` directive is the single source of truth for the Go version
//
// Since the `toolchain` directive is removed, it cannot mask an outdated `go`
// directive: the guard evaluates the `go` directive alone.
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
	if current := goDirectiveVersion(old); current != nil && current.Compare(target) < 0 {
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

// goDirectiveVersion returns the version required by the `go` directive of the file,
// or nil if it does not contain one. A language version such as `go 1.26` is read
// as `1.26.0`.
func goDirectiveVersion(content string) *goversion.Version {
	if match := goDirectiveRe.FindStringSubmatch(content); match != nil {
		if v, err := goversion.Parse(match[1]); err == nil {
			return &v
		}
	}
	return nil
}

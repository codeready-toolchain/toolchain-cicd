package updater

import (
	"os"
	"regexp"

	"github.com/codeready-toolchain/toolchain-cicd/go-update-action/internal/goversion"
)

var (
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
// The whole file is left untouched when its effective version — the `toolchain`
// directive's if present, the `go` directive's otherwise — is newer than the
// target: removing a `toolchain` directive newer than the target would silently
// downgrade the module's effective Go release. At or below the target, stripping
// the `toolchain` directive only moves the effective version up, and the removed
// directive can no longer mask an outdated `go` directive: the guard evaluates
// the `go` directive alone.
func updateGoMod(path, rel, to string) (*FileChange, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	old := string(content)

	target, err := goversion.Parse(to)
	if err != nil {
		return nil, err
	}

	// never downgrade the effective toolchain: removing a `toolchain` directive
	// newer than the target would silently downgrade the module's effective
	// Go release
	if current := goversion.CurrentVersion(old); current != nil && current.Compare(target) > 0 {
		return nil, nil
	}

	// the `toolchain` directive is removed even if the `go` directive is not updated
	updated := toolchainDirectiveRe.ReplaceAllString(old, "")
	if current := goversion.GoDirectiveVersion(old); current != nil && current.Compare(target) < 0 {
		updated = goversion.SetGoDirective(updated, to)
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

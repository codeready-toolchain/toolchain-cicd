package updater

import (
	"os"
	"regexp"
	"strings"

	"github.com/codeready-toolchain/toolchain-cicd/go-update-action/internal/goversion"
)

var (
	// matches `FROM` lines referencing the official `golang` builder image, either by
	// its Docker Hub short name or under the `library` namespace of any registry
	// hosting it (eg: `mirror.gcr.io/library/golang:`), with a `X.Y` or `X.Y.Z`
	// version and an optional tag suffix (eg: `-alpine`)
	fromGolangRe = fromImageRe(`golang|(?:[A-Za-z0-9.-]+(?::\d+)?/)?(?:[A-Za-z0-9.-]+/)*library/golang`)

	// matches `ARG`/`ENV` declarations carrying the Go version of the builder image,
	// as a `X.Y` or `X.Y.Z` version
	goVersionArgRe = regexp.MustCompile(
		`(?m)^((?:ARG|ENV)\s+(?:GO_VERSION|GOLANG_VERSION|GO_VER)\s*=\s*)(\d+\.\d+(?:\.\d+)?)(\s*)$`)
)

// fromImageRe returns a regex matching `FROM` lines referencing the given builder
// image pattern (an image reference without its tag), with a `X.Y` or `X.Y.Z`
// version and an optional tag suffix (eg: `-alpine`).
func fromImageRe(image string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^(FROM\s+)(` + image + `):(\d+\.\d+(?:\.\d+)?)(-[A-Za-z0-9._-]+)?(.*)$`)
}

// additionalImagesRe returns a regex matching `FROM` lines referencing one of the
// given additional builder images (image references without their tag, eg:
// `registry.corp:5000/golang`), or nil when none is given. ScanAndUpdate compiles
// it once per scan, like the package-level regexes, not once per scanned file.
func additionalImagesRe(images []string) *regexp.Regexp {
	var quoted []string
	for _, image := range images {
		if image = strings.TrimSpace(image); image != "" {
			quoted = append(quoted, regexp.QuoteMeta(image))
		}
	}
	if len(quoted) == 0 {
		return nil
	}
	return fromImageRe(strings.Join(quoted, "|"))
}

// updateDockerfile pins the references to the Go release in a Dockerfile or Containerfile
// to the target version:
//   - `FROM` lines using the `golang` builder image are rewritten to the target version,
//     preserving the image reference, the tag suffix (eg: `-alpine`) and the rest of the
//     line (eg: ` AS builder`). Only the official image is rewritten: by its Docker Hub
//     short name (`golang:`) or under the `library` namespace of any registry hosting it
//     (eg: `mirror.gcr.io/library/golang:`), plus the references listed in the
//     `additional-images` input, given as a regex compiled once per scan. Third-party
//     images that only share the name are left untouched.
//   - `ARG`/`ENV` variables carrying the Go version are rewritten as well
//
// References older than the target version are rewritten; references already at the
// target or at a newer version are left untouched (never-downgrade guard).
func updateDockerfile(path, rel, to string, additionalRe *regexp.Regexp) (*FileChange, error) {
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

	updated = rewriteFromImages(updated, fromGolangRe, to, target)
	if additionalRe != nil {
		updated = rewriteFromImages(updated, additionalRe, to, target)
	}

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

// rewriteFromImages rewrites the `FROM` lines matching the given image regex to the
// target version, preserving the image reference, the tag suffix and the rest of the
// line; references already at or above the target version are left untouched.
func rewriteFromImages(content string, re *regexp.Regexp, to string, target goversion.Version) string {
	return re.ReplaceAllStringFunc(content, func(match string) string {
		sub := re.FindStringSubmatch(match)
		if !needsUpdate(sub[3], target) {
			return match
		}
		return sub[1] + sub[2] + ":" + to + sub[4] + sub[5]
	})
}

// needsUpdate returns true if the given version is valid and older than the target
func needsUpdate(v string, target goversion.Version) bool {
	parsed, err := goversion.Parse(v)
	return err == nil && parsed.Compare(target) < 0
}

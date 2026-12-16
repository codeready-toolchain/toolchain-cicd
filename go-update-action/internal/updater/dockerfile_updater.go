package updater

import (
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/codeready-toolchain/toolchain-cicd/go-update-action/internal/goversion"
)

var (
	// the official `golang` builder image, either by its Docker Hub short name
	// (`golang`, `docker.io/golang` — an explicit alternative, since making
	// `library/` optional in the general pattern would also match third-party
	// `myteam/golang` references) or under the `library` namespace of any registry
	// hosting it (eg: `mirror.gcr.io/library/golang`)
	golangImage = `golang|docker\.io/golang|(?:[A-Za-z0-9.-]+(?::\d+)?/)?(?:[A-Za-z0-9.-]+/)*library/golang`

	// matches `FROM` lines referencing the official `golang` builder image with a
	// `X.Y` or `X.Y.Z` version and an optional tag suffix (eg: `-alpine`)
	fromGolangRe = fromImageRe(golangImage)

	// matches tagless `FROM` lines referencing the official `golang` builder image
	// pinned by digest (eg: `golang@sha256:…`)
	fromGolangDigestRe = fromImageDigestRe(golangImage)

	// matches `ARG`/`ENV` declarations carrying the Go version of the builder image,
	// as a `X.Y` or `X.Y.Z` version
	goVersionArgRe = regexp.MustCompile(
		`(?m)^((?:ARG|ENV)\s+(?:GO_VERSION|GOLANG_VERSION|GO_VER)\s*=\s*)(\d+\.\d+(?:\.\d+)?)(\s*)$`)
)

// fromImageRe returns a regex matching `FROM` lines referencing the given builder
// image pattern (an image reference without its tag), with a `X.Y` or `X.Y.Z`
// version and an optional tag suffix (eg: `-alpine`). The rest of the line must
// start at a tag boundary — a space, a tab, a `@` digest pin, or the end of the
// line — so unsupported tags such as prereleases (eg: `1.26rc1`) never match
// partially: the line is left untouched instead of rewritten to a corrupted tag.
func fromImageRe(image string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^(FROM\s+)(` + image + `):(\d+\.\d+(?:\.\d+)?)(-[A-Za-z0-9._-]+)?((?:[ \t@].*)?\r?)$`)
}

// fromImageDigestRe returns a regex matching tagless `FROM` lines referencing the
// given builder image pattern pinned by digest (eg: `golang@sha256:…`): the capture
// groups are the `FROM` keyword, the image reference, the digest pin, and the rest
// of the line (eg: ` AS builder`).
func fromImageDigestRe(image string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^(FROM\s+)(` + image + `)(@\S+)(.*)$`)
}

// additionalImagesRe returns regexes matching `FROM` lines referencing one of the
// given additional builder images (image references without their tag, eg:
// `registry.corp:5000/golang`): the first one for tagged references, the second
// one for tagless digest-pinned references. Both are nil when no image is given.
// ScanAndUpdate compiles them once per scan, like the package-level regexes, not
// once per scanned file.
func additionalImagesRe(images []string) (tagged, digest *regexp.Regexp) {
	var quoted []string
	for _, image := range images {
		if image = strings.TrimSpace(image); image != "" {
			quoted = append(quoted, regexp.QuoteMeta(image))
		}
	}
	if len(quoted) == 0 {
		return nil, nil
	}
	alternation := strings.Join(quoted, "|")
	return fromImageRe(alternation), fromImageDigestRe(alternation)
}

// updateDockerfile pins the references to the Go release in a Dockerfile or Containerfile
// to the target version:
//   - `FROM` lines using the `golang` builder image are rewritten to the target version,
//     preserving the image reference, the tag suffix (eg: `-alpine`) and the rest of the
//     line (eg: ` AS builder`). Only the official image is rewritten: by its Docker Hub
//     short name (`golang:`) or under the `library` namespace of any registry hosting it
//     (eg: `mirror.gcr.io/library/golang:`), plus the references listed in the
//     `additional-images` input, given as regexes compiled once per scan. Third-party
//     images that only share the name are left untouched, and so are digest-pinned
//     references — tagged (eg: `golang:1.26.8@sha256:…`) or tagless (eg:
//     `golang@sha256:…`) — which are returned separately: the digest, not the tag,
//     decides what is pulled, so rewriting the tag would falsely record the new
//     release as adopted, and a tagless reference carries no version to pin at all.
//   - `ARG`/`ENV` variables carrying the Go version are rewritten as well
//
// References older than the target version are rewritten; references already at the
// target or at a newer version are left untouched (never-downgrade guard).
func updateDockerfile(path, rel, to string, additionalRe, additionalDigestRe *regexp.Regexp) (*FileChange, []DigestPinnedRef, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}

	target, err := goversion.Parse(to)
	if err != nil {
		return nil, nil, err
	}

	old := string(content)
	updated := old

	var pinned []DigestPinnedRef
	updated, skipped := rewriteFromImages(updated, fromGolangRe, to, target)
	pinned = appendDigestPinned(pinned, rel, skipped)
	pinned = appendDigestPinned(pinned, rel, digestPinnedRefs(old, fromGolangDigestRe))
	if additionalRe != nil {
		updated, skipped = rewriteFromImages(updated, additionalRe, to, target)
		pinned = appendDigestPinned(pinned, rel, skipped)
		pinned = appendDigestPinned(pinned, rel, digestPinnedRefs(old, additionalDigestRe))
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
		return nil, pinned, nil
	}

	return &FileChange{
		Path:       rel,
		OldContent: old,
		NewContent: updated,
	}, pinned, nil
}

// appendDigestPinned pairs the references skipped by one rewrite pass with the file
// they were found in, skipping (path, reference) pairs already reported: when an
// `additional-images` entry overlaps the official image pattern, both passes would
// otherwise report the same reference twice.
func appendDigestPinned(pinned []DigestPinnedRef, rel string, skipped []string) []DigestPinnedRef {
	for _, ref := range skipped {
		pair := DigestPinnedRef{Path: rel, Reference: ref}
		if slices.Contains(pinned, pair) {
			continue
		}
		pinned = append(pinned, pair)
	}
	return pinned
}

// digestPinnedRefs returns the tagless digest-pinned references (eg:
// `golang@sha256:…`) of the given image regex found in the content. They carry no
// tag, so the never-downgrade guard cannot run without a version to compare: they
// are reported unconditionally, for a manual digest update.
func digestPinnedRefs(content string, re *regexp.Regexp) []string {
	var refs []string
	for _, match := range re.FindAllStringSubmatch(content, -1) {
		refs = append(refs, match[2]+match[3])
	}
	return refs
}

// rewriteFromImages rewrites the `FROM` lines matching the given image regex to the
// target version, preserving the image reference, the tag suffix and the rest of the
// line; references already at or above the target version are left untouched. It also
// returns the references it refused to rewrite because they are pinned by digest: in
// a `FROM` line, `@` after the tag introduces the digest (eg: `@sha256:…`), which
// decides what is pulled, so bumping the tag would leave the old release in place
// while making the file claim the new one.
func rewriteFromImages(content string, re *regexp.Regexp, to string, target goversion.Version) (string, []string) {
	var skipped []string
	updated := re.ReplaceAllStringFunc(content, func(match string) string {
		sub := re.FindStringSubmatch(match)
		if !needsUpdate(sub[3], target) {
			return match // never rewrite to an older version
		}
		if strings.Contains(sub[5], "@") {
			skipped = append(skipped, sub[2]+":"+sub[3]+sub[4]+strings.Fields(sub[5])[0])
			return match
		}
		return sub[1] + sub[2] + ":" + to + sub[4] + sub[5]
	})
	return updated, skipped
}

// needsUpdate returns true if the given version is valid and older than the target
func needsUpdate(v string, target goversion.Version) bool {
	parsed, err := goversion.Parse(v)
	return err == nil && parsed.Compare(target) < 0
}

package goversion

import "regexp"

var (
	// goDirectiveRe matches a `go` directive line of a `go.mod` or `go.work` file.
	// The first capture group is the version it requires (a language version such
	// as `go 1.26` matches as `1.26`), the second one the trailing comment, if any,
	// and the last one the carriage return of a CRLF line ending, if any.
	goDirectiveRe = regexp.MustCompile(`(?m)^go[ \t]+(\d+\.\d+(?:\.\d+)?)([ \t]*//.*)?[ \t]*(\r?)$`)

	// toolchainVersionRe matches the version of a `toolchain` directive of a `go.mod`
	// or `go.work` file, excluding the `go` prefix. Toolchain name suffixes (eg:
	// `go1.26.8.linux-amd64`) and trailing comments are tolerated.
	toolchainVersionRe = regexp.MustCompile(`(?m)^toolchain[ \t]+go(\d+\.\d+(?:\.\d+)?)(?:[.-][A-Za-z0-9._-]*)?(?:[ \t]*//.*)?[ \t]*\r?$`)
)

// GoDirectiveVersion returns the version required by the `go` directive of the given
// `go.mod` or `go.work` content, or nil if it carries none. A language version such
// as `go 1.26` is read as `1.26.0`, and trailing comments are tolerated.
func GoDirectiveVersion(content string) *Version {
	return findVersion(goDirectiveRe, content)
}

// CurrentVersion returns the version effectively used to build the module or workspace
// described by the given `go.mod` or `go.work` content: the one from the `toolchain`
// directive if present, from the `go` directive otherwise, or nil if neither carries
// one. Toolchain name suffixes (eg: `go1.26.8.linux-amd64`) and trailing comments are
// tolerated.
func CurrentVersion(content string) *Version {
	if v := findVersion(toolchainVersionRe, content); v != nil {
		return v
	}
	return GoDirectiveVersion(content)
}

// SetGoDirective returns the given `go.mod` or `go.work` content with the version of
// its `go` directive lines set to the given version, preserving trailing comments
// and CRLF line endings.
func SetGoDirective(content, version string) string {
	return goDirectiveRe.ReplaceAllStringFunc(content, func(match string) string {
		sub := goDirectiveRe.FindStringSubmatch(match)
		cr := sub[3] // preserve CRLF line endings
		return "go " + version + sub[2] + cr
	})
}

func findVersion(re *regexp.Regexp, content string) *Version {
	if match := re.FindStringSubmatch(content); match != nil {
		if v, err := Parse(match[1]); err == nil {
			return &v
		}
	}
	return nil
}

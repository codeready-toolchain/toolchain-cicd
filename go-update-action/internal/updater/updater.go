package updater

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type FileChange struct {
	Path       string // relative to repo root
	OldContent string
	NewContent string
}

type SuggestionChange struct {
	Path       string
	OldContent string
	NewContent string
}

// DigestPinnedRef is a builder image reference pinned by digest — tagged (eg:
// `golang:1.26.8@sha256:…`) or tagless (eg: `golang@sha256:…`) — that the updater
// left untouched: the digest, not the tag, decides what is pulled, so rewriting
// the tag would falsely record the new Go release as adopted, and a tagless
// reference carries no version to pin at all. The digest must be updated manually.
type DigestPinnedRef struct {
	Path      string // relative to the repo root
	Reference string // the image reference as written, including the digest pin (any `AS` stage alias excluded)
}

type Result struct {
	Changes      []FileChange
	Suggestions  []SuggestionChange
	DigestPinned []DigestPinnedRef
}

func ScanAndUpdate(root, to string, paths, excludes, additionalImages []string) (*Result, error) {
	result := &Result{}
	seen := make(map[string]bool)
	// compiled once for the whole scan, like the other builder image regexes
	additionalRe, additionalDigestRe := additionalImagesRe(additionalImages)

	for _, p := range paths {
		scanRoot := filepath.Join(root, p)
		if rel, err := filepath.Rel(root, scanRoot); err != nil || strings.HasPrefix(rel, "..") {
			return nil, fmt.Errorf("path %q escapes root directory", p)
		}
		info, err := os.Stat(scanRoot)
		if err != nil {
			return nil, fmt.Errorf("path %q: %w", p, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("path %q is not a directory", p)
		}

		err = filepath.WalkDir(scanRoot, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}

			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}

			if seen[rel] {
				return nil
			}

			if isExcluded(rel, excludes) {
				return nil
			}

			name := d.Name()

			switch {
			case name == "go.mod" || name == "go.work":
				change, err := updateGoMod(path, rel, to)
				if err != nil {
					return err
				}
				if change != nil {
					seen[rel] = true
					result.Changes = append(result.Changes, *change)
				}

			case isDockerfile(name):
				change, pinned, err := updateDockerfile(path, rel, to, additionalRe, additionalDigestRe)
				if err != nil {
					return err
				}
				if change != nil {
					seen[rel] = true
					result.Changes = append(result.Changes, *change)
				}
				// reported even when nothing else in the file needs updating
				if len(pinned) > 0 {
					seen[rel] = true
					result.DigestPinned = append(result.DigestPinned, pinned...)
				}

			case isWorkflowFile(rel):
				change, suggestion, err := updateWorkflow(path, rel, to)
				if err != nil {
					return err
				}
				if change != nil {
					seen[rel] = true
					result.Changes = append(result.Changes, *change)
				}
				if suggestion != nil {
					result.Suggestions = append(result.Suggestions, *suggestion)
				}
			}

			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walking %q: %w", p, err)
		}
	}

	return result, nil
}

func isExcluded(rel string, excludes []string) bool {
	for _, pattern := range excludes {
		if matched, _ := filepath.Match(pattern, filepath.Base(rel)); matched {
			return true
		}
		for path := rel; path != "." && path != ".."; path = filepath.Dir(path) {
			if matched, _ := filepath.Match(pattern, path); matched {
				return true
			}
		}
	}
	return false
}

func isDockerfile(name string) bool {
	return strings.HasPrefix(name, "Dockerfile") || strings.HasPrefix(name, "Containerfile")
}

func isWorkflowFile(rel string) bool {
	dir := filepath.Dir(rel)
	return dir == filepath.Join(".github", "workflows") &&
		(strings.HasSuffix(rel, ".yml") || strings.HasSuffix(rel, ".yaml"))
}

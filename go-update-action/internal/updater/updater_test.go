package updater_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/codeready-toolchain/toolchain-cicd/go-update-action/internal/updater"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	perm := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	require.NoError(t, os.WriteFile(path, []byte(content), perm))
}

func TestGoModUpdate(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", `module example.com/foo

go 1.26.1

require (
	github.com/some/pkg v1.0.0
)
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)

	assert.Equal(t, "go.mod", result.Changes[0].Path)
	assert.Contains(t, result.Changes[0].NewContent, "go 1.26.2")
	assert.Contains(t, result.Changes[0].NewContent, "github.com/some/pkg v1.0.0")
	assert.NotContains(t, result.Changes[0].NewContent, "go 1.26.1")
}

func TestGoModPinsExactRelease(t *testing.T) {
	for name, tc := range map[string]struct {
		to       string
		content  string
		expected string
	}{
		"patch update": {
			to:       "1.26.9",
			content:  "module example.com/foo\n\ngo 1.26.1\n",
			expected: "module example.com/foo\n\ngo 1.26.9\n",
		},
		"language version is normalized to the full release": {
			to:       "1.26.9",
			content:  "module example.com/foo\n\ngo 1.26\n",
			expected: "module example.com/foo\n\ngo 1.26.9\n",
		},
		"minor update pins the exact release without adding a toolchain directive": {
			to:       "1.27.3",
			content:  "module example.com/foo\n\ngo 1.26.8\n",
			expected: "module example.com/foo\n\ngo 1.27.3\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, root, "go.mod", tc.content)

			result, err := updater.ScanAndUpdate(root, tc.to, []string{"."}, nil, nil)
			require.NoError(t, err)
			require.Len(t, result.Changes, 1)
			assert.Equal(t, tc.expected, result.Changes[0].NewContent)
		})
	}
}

func TestGoModRemovesToolchainDirectives(t *testing.T) {
	for name, tc := range map[string]struct {
		to       string
		content  string
		expected string
	}{
		"same version as the go directive": {
			to:       "1.26.9",
			content:  "module example.com/foo\n\ngo 1.26.8\n\ntoolchain go1.26.8\n",
			expected: "module example.com/foo\n\ngo 1.26.9\n",
		},
		"newer version than the go directive": {
			to:       "1.26.9",
			content:  "module example.com/foo\n\ngo 1.26.4\n\ntoolchain go1.26.8\n",
			expected: "module example.com/foo\n\ngo 1.26.9\n",
		},
		"language version go directive": {
			to:       "1.26.9",
			content:  "module example.com/foo\n\ngo 1.26\n\ntoolchain go1.26.8\n",
			expected: "module example.com/foo\n\ngo 1.26.9\n",
		},
		"trailing comment": {
			to:       "1.26.9",
			content:  "module example.com/foo\n\ngo 1.26\n\ntoolchain go1.26.8 // pinned\n",
			expected: "module example.com/foo\n\ngo 1.26.9\n",
		},
		"go directive with a trailing comment": {
			to:       "1.26.9",
			content:  "module example.com/foo\n\ngo 1.26.4 // comment\n\ntoolchain go1.26.8\n",
			expected: "module example.com/foo\n\ngo 1.26.9 // comment\n",
		},
		"OS/arch suffix": {
			to:       "1.26.9",
			content:  "module example.com/foo\n\ngo 1.26.4\n\ntoolchain go1.26.8.linux-amd64\n",
			expected: "module example.com/foo\n\ngo 1.26.9\n",
		},
		"toolchain default": {
			to:       "1.26.9",
			content:  "module example.com/foo\n\ngo 1.26.8\n\ntoolchain default\n",
			expected: "module example.com/foo\n\ngo 1.26.9\n",
		},
		"no blank line between the go and toolchain directives": {
			to:       "1.26.9",
			content:  "module example.com/foo\n\ngo 1.26.8\ntoolchain go1.26.8\n",
			expected: "module example.com/foo\n\ngo 1.26.9\n",
		},
		"blank line separation with the next block is preserved": {
			to:       "1.26.9",
			content:  "module example.com/foo\n\ngo 1.26\n\ntoolchain go1.26.8\n\nrequire github.com/some/pkg v1.0.0\n",
			expected: "module example.com/foo\n\ngo 1.26.9\n\nrequire github.com/some/pkg v1.0.0\n",
		},
		"toolchain newer than the target leaves the file untouched": {
			to:       "1.26.9",
			content:  "module example.com/foo\n\ngo 1.26.5\n\ntoolchain go1.26.10\n",
			expected: "module example.com/foo\n\ngo 1.26.5\n\ntoolchain go1.26.10\n",
		},
		"language version masked by a newer toolchain is left untouched": {
			to:       "1.26.9",
			content:  "module example.com/foo\n\ngo 1.26\n\ntoolchain go1.26.10\n",
			expected: "module example.com/foo\n\ngo 1.26\n\ntoolchain go1.26.10\n",
		},
		"go directive newer than the target is left unchanged": {
			to:       "1.26.9",
			content:  "module example.com/foo\n\ngo 1.26.10\n\ntoolchain go1.26.10\n",
			expected: "module example.com/foo\n\ngo 1.26.10\n\ntoolchain go1.26.10\n",
		},
		"CRLF line endings": {
			to:       "1.26.9",
			content:  "module example.com/foo\r\n\r\ngo 1.26\r\n\r\ntoolchain go1.26.8\r\n",
			expected: "module example.com/foo\r\n\r\ngo 1.26.9\r\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, root, "go.mod", tc.content)

			result, err := updater.ScanAndUpdate(root, tc.to, []string{"."}, nil, nil)
			require.NoError(t, err)
			if tc.content == tc.expected {
				assert.Empty(t, result.Changes)
				return
			}
			require.Len(t, result.Changes, 1)
			assert.Equal(t, tc.expected, result.Changes[0].NewContent)
		})
	}
}

func TestGoModNeverDowngrades(t *testing.T) {
	for name, tc := range map[string]struct {
		to      string
		content string
	}{
		"go directive already at target": {
			to:      "1.26.2",
			content: "module example.com/foo\n\ngo 1.26.2\n",
		},
		"go directive newer than target": {
			to:      "1.26.9",
			content: "module example.com/foo\n\ngo 1.27.4\n",
		},
		"language version on a newer minor than target": {
			to:      "1.26.9",
			content: "module example.com/foo\n\ngo 1.27\n",
		},
		"toolchain newer than the target": {
			to:      "1.26.9",
			content: "module example.com/foo\n\ngo 1.26.5\n\ntoolchain go1.26.10\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, root, "go.mod", tc.content)

			result, err := updater.ScanAndUpdate(root, tc.to, []string{"."}, nil, nil)
			require.NoError(t, err)
			assert.Empty(t, result.Changes)
		})
	}
}

func TestGoModMultiple(t *testing.T) {
	t.Run("all modules below target are updated", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, "go.mod", "module example.com/foo\n\ngo 1.26.1\n")
		writeFile(t, root, "tools/go.mod", "module example.com/foo/tools\n\ngo 1.26.1\n")

		result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
		require.NoError(t, err)
		require.Len(t, result.Changes, 2)
	})

	t.Run("modules at or above target are untouched", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, "go.mod", "module example.com/foo\n\ngo 1.26.1\n")
		writeFile(t, root, "tools/go.mod", "module example.com/foo/tools\n\ngo 1.27.4\n")

		result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
		require.NoError(t, err)
		require.Len(t, result.Changes, 1)
		assert.Equal(t, "go.mod", result.Changes[0].Path)
	})
}

func TestGoWork(t *testing.T) {
	for name, tc := range map[string]struct {
		to       string
		content  string
		expected string
	}{
		"toolchain removed and go directive pinned": {
			to:       "1.27.4",
			content:  "go 1.26.8\n\ntoolchain go1.27.3\n\nuse (\n\t./api\n)\n",
			expected: "go 1.27.4\n\nuse (\n\t./api\n)\n",
		},
		"never downgraded": {
			to:       "1.27.3",
			content:  "go 1.27.4\n\nuse (\n\t./api\n)\n",
			expected: "go 1.27.4\n\nuse (\n\t./api\n)\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, root, "go.work", tc.content)

			result, err := updater.ScanAndUpdate(root, tc.to, []string{"."}, nil, nil)
			require.NoError(t, err)
			if tc.content == tc.expected {
				assert.Empty(t, result.Changes)
				return
			}
			require.Len(t, result.Changes, 1)
			assert.Equal(t, "go.work", result.Changes[0].Path)
			assert.Equal(t, tc.expected, result.Changes[0].NewContent)
		})
	}
}

func TestDockerfileFromGolang(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "Dockerfile", `FROM golang:1.26.1-alpine AS builder
RUN go build -o /app .
FROM alpine:3.18
COPY --from=builder /app /app
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)

	assert.Equal(t, "Dockerfile", result.Changes[0].Path)
	assert.Contains(t, result.Changes[0].NewContent, "FROM golang:1.26.2-alpine AS builder")
	assert.Contains(t, result.Changes[0].NewContent, "FROM alpine:3.18")
}

func TestDockerfileLibraryNamespaceMirrors(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "Containerfile", `FROM mirror.gcr.io/library/golang:1.26.1 AS builder
FROM public.ecr.aws/docker/library/golang:1.26.1
FROM registry.example.com:5000/library/golang:1.26.1-alpine
RUN go build .
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)

	assert.Contains(t, result.Changes[0].NewContent, "FROM mirror.gcr.io/library/golang:1.26.2 AS builder")
	assert.Contains(t, result.Changes[0].NewContent, "FROM public.ecr.aws/docker/library/golang:1.26.2")
	assert.Contains(t, result.Changes[0].NewContent, "FROM registry.example.com:5000/library/golang:1.26.2-alpine")
}

func TestDockerfileDockerHubQualified(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "Dockerfile", `FROM docker.io/golang:1.26.1 AS builder
FROM docker.io/library/golang:1.26.1-alpine
RUN go build .
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)

	assert.Contains(t, result.Changes[0].NewContent, "FROM docker.io/golang:1.26.2 AS builder")
	assert.Contains(t, result.Changes[0].NewContent, "FROM docker.io/library/golang:1.26.2-alpine")
}

func TestDockerfileThirdPartyGolangImagesNotTouched(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "Dockerfile", `FROM myteam/golang:1.26.1
FROM ghcr.io/someorg/golang:1.26.1
FROM docker.io/myteam/golang:1.26.1
FROM myteam/golang@sha256:abc123
FROM registry.example.com:5000/tools/golang:1.26.1-alpine
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	assert.Empty(t, result.Changes)
	assert.Empty(t, result.DigestPinned)
}

func TestDockerfileAdditionalImages(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "Dockerfile", `FROM registry.corp:5000/golang:1.26.1-alpine AS builder
FROM registry.corp:5000/golang-foo:1.26.1
FROM myteam/golang:1.27.9
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, []string{"registry.corp:5000/golang", "myteam/golang"})
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)

	assert.Contains(t, result.Changes[0].NewContent, "FROM registry.corp:5000/golang:1.26.2-alpine AS builder")
	// an additional image matches its exact reference only, and is never downgraded
	assert.Contains(t, result.Changes[0].NewContent, "FROM registry.corp:5000/golang-foo:1.26.1")
	assert.Contains(t, result.Changes[0].NewContent, "FROM myteam/golang:1.27.9")
}

func TestDockerfileMinorOnlyTag(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "Dockerfile", `FROM golang:1.26
RUN go build .
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)

	assert.Contains(t, result.Changes[0].NewContent, "FROM golang:1.26.2")
}

func TestDockerfileMultiStage(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "Containerfile", `FROM golang:1.26.1 AS build
RUN go build .
FROM golang:1.26.1-bookworm AS test
RUN go test .
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)

	assert.Contains(t, result.Changes[0].NewContent, "FROM golang:1.26.2 AS build")
	assert.Contains(t, result.Changes[0].NewContent, "FROM golang:1.26.2-bookworm AS test")
}

func TestDockerfileArgEnv(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "Dockerfile.ci", `ARG GO_VERSION=1.26.1
FROM golang:${GO_VERSION}
ENV GOLANG_VERSION=1.26.1
ENV GO_VER=1.26
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)

	assert.Contains(t, result.Changes[0].NewContent, "ARG GO_VERSION=1.26.2")
	assert.Contains(t, result.Changes[0].NewContent, "ENV GOLANG_VERSION=1.26.2")
	assert.Contains(t, result.Changes[0].NewContent, "ENV GO_VER=1.26.2")
	assert.Contains(t, result.Changes[0].NewContent, "FROM golang:${GO_VERSION}")
}

func TestDockerfileNeverDowngrades(t *testing.T) {
	t.Run("newer version is untouched", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, "Dockerfile", `FROM golang:1.27.4-alpine AS builder
RUN echo hi
`)

		result, err := updater.ScanAndUpdate(root, "1.26.9", []string{"."}, nil, nil)
		require.NoError(t, err)
		assert.Empty(t, result.Changes)
	})

	t.Run("older stages are updated, newer stages are untouched", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, "Dockerfile", `FROM golang:1.26.1 AS build
FROM golang:1.27.4 AS verify
`)

		result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
		require.NoError(t, err)
		require.Len(t, result.Changes, 1)
		assert.Contains(t, result.Changes[0].NewContent, "FROM golang:1.26.2 AS build")
		assert.Contains(t, result.Changes[0].NewContent, "FROM golang:1.27.4 AS verify")
	})
}

func TestDockerfileDigestPinned(t *testing.T) {
	t.Run("digest-pinned line is left untouched and reported", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, "Dockerfile", `FROM golang:1.26.8@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef AS builder
RUN go build .
FROM golang:1.26.1-alpine
`)

		result, err := updater.ScanAndUpdate(root, "1.26.9", []string{"."}, nil, nil)
		require.NoError(t, err)
		require.Len(t, result.Changes, 1)

		// the tag is not bumped: the digest, not the tag, decides what is pulled,
		// so a rewritten tag would keep building with the old release
		assert.Contains(t, result.Changes[0].NewContent, "FROM golang:1.26.8@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef AS builder")
		assert.Contains(t, result.Changes[0].NewContent, "FROM golang:1.26.9-alpine")

		require.Len(t, result.DigestPinned, 1)
		assert.Equal(t, "Dockerfile", result.DigestPinned[0].Path)
		assert.Equal(t, "golang:1.26.8@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", result.DigestPinned[0].Reference)
	})

	t.Run("reported even when nothing else changes", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, "Dockerfile", `FROM golang:1.26.8@sha256:abc123
RUN go build .
`)

		result, err := updater.ScanAndUpdate(root, "1.26.9", []string{"."}, nil, nil)
		require.NoError(t, err)
		assert.Empty(t, result.Changes)
		require.Len(t, result.DigestPinned, 1)
		assert.Equal(t, "Dockerfile", result.DigestPinned[0].Path)
		assert.Equal(t, "golang:1.26.8@sha256:abc123", result.DigestPinned[0].Reference)
	})

	t.Run("tagless digest-pinned reference is reported", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, "Dockerfile", `FROM golang@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef AS builder
RUN go build .
`)

		result, err := updater.ScanAndUpdate(root, "1.26.9", []string{"."}, nil, nil)
		require.NoError(t, err)
		assert.Empty(t, result.Changes)
		require.Len(t, result.DigestPinned, 1)
		assert.Equal(t, "Dockerfile", result.DigestPinned[0].Path)
		assert.Equal(t, "golang@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", result.DigestPinned[0].Reference)
	})

	t.Run("tagless digest-pinned additional image is reported", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, "Dockerfile", `FROM registry.corp:5000/golang@sha256:abc123
RUN go build .
`)

		result, err := updater.ScanAndUpdate(root, "1.26.9", []string{"."}, nil, []string{"registry.corp:5000/golang"})
		require.NoError(t, err)
		assert.Empty(t, result.Changes)
		require.Len(t, result.DigestPinned, 1)
		assert.Equal(t, "registry.corp:5000/golang@sha256:abc123", result.DigestPinned[0].Reference)
	})

	t.Run("additional image overlapping the official pattern is not reported twice", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, "Dockerfile", `FROM golang:1.26.1@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef AS builder
FROM golang@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
RUN go build .
`)

		result, err := updater.ScanAndUpdate(root, "1.26.9", []string{"."}, nil, []string{"golang"})
		require.NoError(t, err)
		assert.Empty(t, result.Changes)
		require.Len(t, result.DigestPinned, 2)
		assert.Equal(t, "golang:1.26.1@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", result.DigestPinned[0].Reference)
		assert.Equal(t, "golang@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", result.DigestPinned[1].Reference)
	})

	t.Run("not reported when the tag is already at or above the target", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, "Dockerfile", `FROM golang:1.27.1@sha256:abc123
RUN go build .
`)

		result, err := updater.ScanAndUpdate(root, "1.26.9", []string{"."}, nil, nil)
		require.NoError(t, err)
		assert.Empty(t, result.Changes)
		assert.Empty(t, result.DigestPinned)
	})
}

func TestDockerfilePrereleaseTagsUntouched(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "Dockerfile", `FROM golang:1.26rc1
FROM golang:1.26rc1-alpine AS builder
FROM golang:1.26.1-bookworm AS base
RUN go build .
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)

	// the prerelease tags must stay byte-for-byte intact, not rewritten to
	// corrupted tags such as `golang:1.26.2rc1`
	assert.Contains(t, result.Changes[0].NewContent, "FROM golang:1.26rc1\n")
	assert.Contains(t, result.Changes[0].NewContent, "FROM golang:1.26rc1-alpine AS builder\n")
	assert.Contains(t, result.Changes[0].NewContent, "FROM golang:1.26.2-bookworm AS base\n")
}

func TestDockerfileNoMatch(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "Dockerfile", `FROM node:18
RUN npm install
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	assert.Empty(t, result.Changes)
}

func TestContainerfile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "Containerfile.build", `FROM golang:1.26.1 AS builder
RUN go build .
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)

	assert.Equal(t, "Containerfile.build", result.Changes[0].Path)
	assert.Contains(t, result.Changes[0].NewContent, "FROM golang:1.26.2 AS builder")
}

func TestWorkflowUpdate(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".github/workflows/ci.yml", `name: CI
on: push
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/setup-go@v5
        with:
          go-version: '1.26.1'
      - run: go test ./...
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)

	assert.Equal(t, filepath.Join(".github", "workflows", "ci.yml"), result.Changes[0].Path)
	assert.Contains(t, result.Changes[0].NewContent, "go-version: '1.26.2'")
}

func TestWorkflowOtherHardcodedVersion(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".github/workflows/ci.yml", `name: CI
on: push
jobs:
  test:
    steps:
      - uses: actions/setup-go@v5
        with:
          go-version: '1.25.3'
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)

	assert.Contains(t, result.Changes[0].NewContent, "go-version: '1.26.2'")
}

func TestWorkflowNeverDowngrades(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".github/workflows/ci.yml", `name: CI
on: push
jobs:
  test:
    steps:
      - uses: actions/setup-go@v5
        with:
          go-version: '1.28.0'
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	assert.Empty(t, result.Changes)
}

func TestWorkflowUnquotedVersion(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".github/workflows/ci.yaml", `name: CI
on: push
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/setup-go@v5
        with:
          go-version: 1.26.1
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)

	assert.Contains(t, result.Changes[0].NewContent, "go-version: 1.26.2")
}

func TestWorkflowTwoComponentVersionPinned(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".github/workflows/ci.yml", `name: CI
on: push
jobs:
  test:
    steps:
      - uses: actions/setup-go@v5
        with:
          go-version: '1.26'
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)

	assert.Contains(t, result.Changes[0].NewContent, "go-version: '1.26.2'")
}

func TestWorkflowSuggestion(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".github/workflows/ci.yml", `name: CI
on: push
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/setup-go@v5
        with:
          go-version: '1.26.1'
      - run: go test ./...
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Suggestions, 1)

	assert.Equal(t, filepath.Join(".github", "workflows", "ci.yml"), result.Suggestions[0].Path)
	assert.Contains(t, result.Suggestions[0].NewContent, "go-version-file: 'go.mod'")
	assert.NotContains(t, result.Suggestions[0].NewContent, "go-version:")
}

func TestWorkflowTwoComponentVersionSuggestion(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".github/workflows/ci.yml", `name: CI
on: push
jobs:
  test:
    steps:
      - uses: actions/setup-go@v5
        with:
          go-version: '1.26'
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	require.Len(t, result.Suggestions, 1)

	assert.Contains(t, result.Suggestions[0].NewContent, "go-version-file: 'go.mod'")
	assert.NotContains(t, result.Suggestions[0].NewContent, "go-version:")
}

func TestWorkflowVariableNotTouched(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".github/workflows/ci.yml", `name: CI
on: push
jobs:
  test:
    strategy:
      matrix:
        go-version: ['1.25', '1.26']
    steps:
      - uses: actions/setup-go@v5
        with:
          go-version: ${{ matrix.go-version }}
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	assert.Empty(t, result.Changes)
	assert.Empty(t, result.Suggestions)
}

func TestExcludePattern(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", `module example.com/foo

go 1.26.1
`)
	writeFile(t, root, "Dockerfile", `FROM golang:1.26.1
`)
	writeFile(t, root, "legacy/Dockerfile", `FROM golang:1.26.1
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, []string{"legacy/*"}, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 2)

	paths := make([]string, len(result.Changes))
	for i, c := range result.Changes {
		paths[i] = c.Path
	}
	assert.Contains(t, paths, "go.mod")
	assert.Contains(t, paths, "Dockerfile")
	assert.NotContains(t, paths, filepath.Join("legacy", "Dockerfile"))
}

func TestExcludeNestedPath(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/foo\n\ngo 1.26.1\n")
	writeFile(t, root, "legacy/sub/Dockerfile", "FROM golang:1.26.1\n")

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, []string{"legacy/*"}, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)
	assert.Equal(t, "go.mod", result.Changes[0].Path)
}

func TestExcludeByBasename(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/foo\n\ngo 1.26.1\n")
	writeFile(t, root, "sub/Dockerfile.dev", "FROM golang:1.26.1\n")

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, []string{"Dockerfile.*"}, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)
	assert.Equal(t, "go.mod", result.Changes[0].Path)
}

func TestExcludeDeepNestedFixtures(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/foo\n\ngo 1.26.1\n")
	writeFile(t, root, "test/fixtures/a/b/go.mod", "module fixtures\n\ngo 1.26.1\n")

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, []string{"test/fixtures/*"}, nil)
	require.NoError(t, err)
	require.Len(t, result.Changes, 1)
	assert.Equal(t, "go.mod", result.Changes[0].Path)
}

func TestScanPathOutsideRoot(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/foo\n\ngo 1.26.1\n")

	_, err := updater.ScanAndUpdate(root, "1.26.2", []string{"../../etc"}, []string{"*.txt"}, nil)
	require.Error(t, err)
	assert.ErrorContains(t, err, "escapes root directory")
}

func TestUnrelatedFilesNotTouched(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "README.md", `# Project
Uses Go 1.26.1
`)
	writeFile(t, root, "main.go", `package main

func main() {}
`)

	result, err := updater.ScanAndUpdate(root, "1.26.2", []string{"."}, nil, nil)
	require.NoError(t, err)
	assert.Empty(t, result.Changes)
}

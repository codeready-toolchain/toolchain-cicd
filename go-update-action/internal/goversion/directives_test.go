package goversion_test

import (
	"testing"

	"github.com/codeready-toolchain/toolchain-cicd/go-update-action/internal/goversion"
	"github.com/stretchr/testify/assert"
)

func TestGoDirectiveVersion(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    *goversion.Version
	}{
		{
			name:    "full version",
			content: "module example.com/foo\n\ngo 1.26.8\n",
			want:    &goversion.Version{Major: 1, Minor: 26, Patch: 8},
		},
		{
			name:    "language version",
			content: "module example.com/foo\n\ngo 1.26\n",
			want:    &goversion.Version{Major: 1, Minor: 26, Patch: 0},
		},
		{
			name:    "CRLF line endings",
			content: "module example.com/foo\r\n\r\ngo 1.26.8\r\n",
			want:    &goversion.Version{Major: 1, Minor: 26, Patch: 8},
		},
		{
			name:    "trailing spaces",
			content: "go 1.26.8 \n",
			want:    &goversion.Version{Major: 1, Minor: 26, Patch: 8},
		},
		{
			name:    "trailing comment",
			content: "module example.com/foo\n\ngo 1.26.4 // comment\n",
			want:    &goversion.Version{Major: 1, Minor: 26, Patch: 4},
		},
		{
			name:    "trailing comment with CRLF line endings",
			content: "module example.com/foo\r\n\r\ngo 1.26.4 // comment\r\n",
			want:    &goversion.Version{Major: 1, Minor: 26, Patch: 4},
		},
		{
			name:    "go directive inside a comment is not read",
			content: "// go 1.25.0\ngo 1.26.8\n",
			want:    &goversion.Version{Major: 1, Minor: 26, Patch: 8},
		},
		{
			name:    "no go directive",
			content: "module example.com/foo\n",
			want:    nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, goversion.GoDirectiveVersion(tt.content))
		})
	}
}

func TestCurrentVersion(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    *goversion.Version
	}{
		{
			name:    "toolchain directive takes precedence over go directive",
			content: "module example.com/foo\n\ngo 1.26\n\ntoolchain go1.26.5\n",
			want:    &goversion.Version{Major: 1, Minor: 26, Patch: 5},
		},
		{
			name:    "toolchain name suffix",
			content: "module example.com/foo\n\ngo 1.26.5\n\ntoolchain go1.26.8.linux-amd64\n",
			want:    &goversion.Version{Major: 1, Minor: 26, Patch: 8},
		},
		{
			name:    "toolchain trailing comment",
			content: "module example.com/foo\n\ngo 1.26.4\n\ntoolchain go1.26.8 // pinned\n",
			want:    &goversion.Version{Major: 1, Minor: 26, Patch: 8},
		},
		{
			name:    "toolchain without patch version",
			content: "module example.com/foo\n\ngo 1.25.9\n\ntoolchain go1.26\n",
			want:    &goversion.Version{Major: 1, Minor: 26, Patch: 0},
		},
		{
			name:    "toolchain default falls back to the go directive",
			content: "module example.com/foo\n\ngo 1.26.5\n\ntoolchain default\n",
			want:    &goversion.Version{Major: 1, Minor: 26, Patch: 5},
		},
		{
			name:    "CRLF line endings",
			content: "module example.com/foo\r\n\r\ngo 1.26.5\r\n\r\ntoolchain go1.26.8\r\n",
			want:    &goversion.Version{Major: 1, Minor: 26, Patch: 8},
		},
		{
			name:    "go.work with toolchain",
			content: "go 1.26.8\n\ntoolchain go1.27.3\n\nuse (\n\t./api\n)\n",
			want:    &goversion.Version{Major: 1, Minor: 27, Patch: 3},
		},
		{
			name:    "go directive trailing comment",
			content: "module example.com/foo\n\ngo 1.26.4 // comment\n",
			want:    &goversion.Version{Major: 1, Minor: 26, Patch: 4},
		},
		{
			name:    "no directive",
			content: "module example.com/foo\n",
			want:    nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, goversion.CurrentVersion(tt.content))
		})
	}
}

func TestSetGoDirective(t *testing.T) {
	tests := []struct {
		name    string
		content string
		version string
		want    string
	}{
		{
			name:    "pins the go directive",
			content: "module example.com/foo\n\ngo 1.26.5\n",
			version: "1.26.9",
			want:    "module example.com/foo\n\ngo 1.26.9\n",
		},
		{
			name:    "normalizes a language version",
			content: "module example.com/foo\n\ngo 1.26\n",
			version: "1.27.3",
			want:    "module example.com/foo\n\ngo 1.27.3\n",
		},
		{
			name:    "preserves CRLF line endings",
			content: "module example.com/foo\r\n\r\ngo 1.26.5\r\n",
			version: "1.26.9",
			want:    "module example.com/foo\r\n\r\ngo 1.26.9\r\n",
		},
		{
			name:    "preserves a trailing comment",
			content: "module example.com/foo\n\ngo 1.26.4 // comment\n",
			version: "1.26.9",
			want:    "module example.com/foo\n\ngo 1.26.9 // comment\n",
		},
		{
			name:    "preserves a trailing comment with CRLF line endings",
			content: "module example.com/foo\r\n\r\ngo 1.26.4 // comment\r\n",
			version: "1.26.9",
			want:    "module example.com/foo\r\n\r\ngo 1.26.9 // comment\r\n",
		},
		{
			name:    "leaves the other directives untouched",
			content: "module example.com/foo\n\ngo 1.26.5\n\nrequire (\n\tgithub.com/some/pkg v1.0.0\n)\n",
			version: "1.26.9",
			want:    "module example.com/foo\n\ngo 1.26.9\n\nrequire (\n\tgithub.com/some/pkg v1.0.0\n)\n",
		},
		{
			name:    "no go directive leaves the content unchanged",
			content: "module example.com/foo\n",
			version: "1.26.9",
			want:    "module example.com/foo\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, goversion.SetGoDirective(tt.content, tt.version))
		})
	}
}

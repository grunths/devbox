// Copyright 2024 Jetify Inc. and contributors. All rights reserved.
// Use of this source code is governed by the license in the LICENSE file.

package nix

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/fatih/color"
	"github.com/pkg/errors"
	"go.jetify.com/devbox/internal/envir"
	"go.jetify.com/devbox/internal/fileutil"
	"go.jetify.com/devbox/internal/xdg"
	"go.jetify.com/devbox/nix/flake"
)

// NixpkgsArchiveURL returns the configured archive URL for a nixpkgs commit.
// An empty URL means the caller should retain the default GitHub reference.
func NixpkgsArchiveURL(commit string) (string, error) {
	template := os.Getenv(envir.DevboxNixpkgsArchiveURLTemplate)
	if template == "" {
		return "", nil
	}
	if strings.Count(template, "{commit}") != 1 {
		return "", fmt.Errorf("%s must contain exactly one {commit} placeholder", envir.DevboxNixpkgsArchiveURLTemplate)
	}
	archiveURL := strings.Replace(template, "{commit}", commit, 1)
	parsed, err := url.Parse(archiveURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.Fragment != "" {
		return "", fmt.Errorf("%s must expand to an absolute HTTP(S) URL", envir.DevboxNixpkgsArchiveURLTemplate)
	}
	return archiveURL, nil
}

// RouteNixpkgsInstallables rewrites pinned nixpkgs GitHub installables to the
// configured archive URL. Other references and unpinned nixpkgs references
// are left unchanged.
func RouteNixpkgsInstallables(installables []string) error {
	for i, raw := range installables {
		installable, err := flake.ParseInstallable(raw)
		if err != nil || installable.Ref.Type != flake.TypeGitHub || !installable.Ref.IsNixpkgs() || installable.Ref.Rev == "" {
			continue
		}

		archiveURL, err := NixpkgsArchiveURL(installable.Ref.Rev)
		if err != nil {
			return err
		}
		if archiveURL == "" {
			continue
		}

		archiveRef, err := flake.ParseRef("tarball+" + archiveURL)
		if err != nil {
			return fmt.Errorf("parse configured nixpkgs archive URL: %w", err)
		}
		archiveRef.Dir = installable.Ref.Dir
		archiveRef.NARHash = installable.Ref.NARHash
		archiveRef.LastModified = installable.Ref.LastModified
		installable.Ref = archiveRef
		installables[i] = installable.String()
	}
	return nil
}

// EnsureNixpkgsPrefetched runs the prefetch step to download the flake of the registry
func EnsureNixpkgsPrefetched(w io.Writer, commit string) error {
	// Look up the cached map of commitHash:nixStoreLocation
	commitToLocation, err := nixpkgsCommitFileContents()
	if err != nil {
		return err
	}

	// Check if this nixpkgs.Commit is located in the local /nix/store
	location, isPresent := commitToLocation[commit]
	if isPresent {
		if fi, err := os.Stat(location); err == nil && fi.IsDir() {
			// The nixpkgs for this commit hash is present, so we don't need to prefetch
			return nil
		}
	}

	fmt.Fprintf(w, "Ensuring nixpkgs registry is downloaded.\n")
	// --json makes nix print the store location on stdout, so we don't need
	// a second prefetch to look it up. Progress still goes to stderr.
	installables := []string{FlakeNixpkgs(commit)}
	if err := RouteNixpkgsInstallables(installables); err != nil {
		return err
	}
	cmd := Command(
		"flake", "prefetch", "--json",
		installables[0],
	)
	cmd.Stderr = w
	out, err := cmd.Output(context.TODO())
	if err != nil {
		fmt.Fprintf(w, "Ensuring nixpkgs registry is downloaded: ")
		color.New(color.FgRed).Fprintf(w, "Fail\n")
		return err
	}
	fmt.Fprintf(w, "Ensuring nixpkgs registry is downloaded: ")
	color.New(color.FgGreen).Fprintf(w, "Success\n")

	storePath, err := parsePrefetchStorePath(out)
	if err != nil {
		return err
	}
	return saveToNixpkgsCommitFile(commit, storePath, commitToLocation)
}

// parsePrefetchStorePath extracts the store path from the output of
// `nix flake prefetch --json`.
func parsePrefetchStorePath(out []byte) (string, error) {
	var prefetchData struct {
		StorePath string `json:"storePath"`
	}
	if err := json.Unmarshal(out, &prefetchData); err != nil {
		return "", errors.WithStack(err)
	}
	if prefetchData.StorePath == "" {
		return "", errors.Errorf("nix flake prefetch output has no storePath: %s", out)
	}
	return prefetchData.StorePath, nil
}

func nixpkgsCommitFileContents() (map[string]string, error) {
	path := nixpkgsCommitFilePath()
	if !fileutil.Exists(path) {
		return map[string]string{}, nil
	}

	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.WithStack(err)
	}

	commitToLocation := map[string]string{}
	return commitToLocation, errors.WithStack(json.Unmarshal(contents, &commitToLocation))
}

func saveToNixpkgsCommitFile(commit, storePath string, commitToLocation map[string]string) error {
	// Ensure the nixpkgs commit file path exists so we can write an update to it
	path := nixpkgsCommitFilePath()
	err := os.MkdirAll(filepath.Dir(path), 0o755)
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return errors.WithStack(err)
	}

	// write to the map, jsonify it, and write that json to the nixpkgsCommit file
	commitToLocation[commit] = storePath
	serialized, err := json.Marshal(commitToLocation)
	if err != nil {
		return errors.WithStack(err)
	}

	return errors.WithStack(os.WriteFile(path, serialized, 0o644))
}

func nixpkgsCommitFilePath() string {
	cacheDir := xdg.CacheSubpath("devbox")
	return filepath.Join(cacheDir, "nixpkgs.json")
}

// IsGithubNixpkgsURL returns true if the package is a flake of the form:
// github:NixOS/nixpkgs/...
//
// While there are many ways to specify this input, devbox always uses
// github:NixOS/nixpkgs/<hash> as the URL. If the user wishes to reference nixpkgs
// themselves, this function may not return true.
func IsGithubNixpkgsURL(url string) bool {
	return strings.HasPrefix(strings.ToLower(url), "github:nixos/nixpkgs/")
}

var hashFromNixPkgsRegex = regexp.MustCompile(`(?i)github:nixos/nixpkgs/([^#]+).*`)

// HashFromNixPkgsURL will (for example) return 5233fd2ba76a3accb5aaa999c00509a11fd0793c
// from github:nixos/nixpkgs/5233fd2ba76a3accb5aaa999c00509a11fd0793c#hello
func HashFromNixPkgsURL(url string) string {
	matches := hashFromNixPkgsRegex.FindStringSubmatch(url)
	if len(matches) == 2 {
		return matches[1]
	}
	return ""
}

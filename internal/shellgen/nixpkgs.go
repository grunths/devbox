// Copyright 2024 Jetify Inc. and contributors. All rights reserved.
// Use of this source code is governed by the license in the LICENSE file.

package shellgen

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"go.jetify.com/devbox/internal/envir"
)

// Contains default nixpkgs used for mkShell
type NixpkgsInfo struct {
	URL    string
	TarURL string
}

const legacyNixpkgsTarURL = "https://github.com/nixos/nixpkgs/archive/b9c00c1d41ccd6385da243415299b39aa73357be.tar.gz"

func nixpkgsArchiveURL(commitHash string) (string, error) {
	template := os.Getenv(envir.DevboxNixpkgsArchiveURLTemplate)
	if template == "" {
		return "", nil
	}
	if strings.Count(template, "{commit}") != 1 {
		return "", fmt.Errorf("%s must contain exactly one {commit} placeholder", envir.DevboxNixpkgsArchiveURLTemplate)
	}
	archiveURL := strings.Replace(template, "{commit}", commitHash, 1)
	parsed, err := url.Parse(archiveURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.Fragment != "" {
		return "", fmt.Errorf("%s must expand to an absolute HTTP(S) URL", envir.DevboxNixpkgsArchiveURLTemplate)
	}
	return archiveURL, nil
}

func nixpkgsURL(commitHash string) (string, error) {
	if archiveURL, err := nixpkgsArchiveURL(commitHash); err != nil {
		return "", err
	} else if archiveURL != "" {
		return "tarball+" + archiveURL, nil
	}
	return fmt.Sprintf("github:NixOS/nixpkgs/%s", commitHash), nil
}

func getNixpkgsInfo(commitHash string) (*NixpkgsInfo, error) {
	archiveURL, err := nixpkgsArchiveURL(commitHash)
	if err != nil {
		return nil, err
	}
	url := ""
	tarURL := fmt.Sprintf("https://github.com/nixos/nixpkgs/archive/%s.tar.gz", commitHash)
	if archiveURL != "" {
		url = "tarball+" + archiveURL
		tarURL = archiveURL
	} else {
		url = fmt.Sprintf("github:NixOS/nixpkgs/%s", commitHash)
		if mirror := nixpkgsMirrorURL(commitHash); mirror != "" {
			url = mirror
		}
	}
	return &NixpkgsInfo{
		URL: url,
		// legacy, used for shell.nix (which is no longer used, but some direnv users still need it)
		TarURL: tarURL,
	}, nil
}

func nixpkgsMirrorURL(commitHash string) string {
	baseURL := os.Getenv(envir.DevboxCache)
	if baseURL == "" {
		return ""
	}

	// Check that the mirror is responsive and has the tar file. We can't
	// leave this up to Nix because fetchTarball will retry indefinitely.
	client := &http.Client{Timeout: 3 * time.Second}
	mirrorURL := fmt.Sprintf("%s/nixos/nixpkgs/archive/%s.tar.gz", baseURL, commitHash)
	resp, err := client.Head(mirrorURL)
	if err != nil || resp.StatusCode != http.StatusOK {
		return ""
	}
	return mirrorURL
}

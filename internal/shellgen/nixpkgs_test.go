package shellgen

import (
	"testing"

	"go.jetify.com/devbox/internal/envir"
)

func TestGetNixpkgsInfoUsesConfiguredArchiveURLTemplate(t *testing.T) {
	t.Setenv(envir.DevboxCache, "")
	t.Setenv(envir.DevboxNixpkgsArchiveURLTemplate, "https://mirror.example/nixpkgs/{commit}.tar.gz")

	const commit = "e21fec321d73511849707a7585e4ea155ee4bf40"
	wantArchive := "https://mirror.example/nixpkgs/" + commit + ".tar.gz"
	want := "tarball+" + wantArchive

	archiveURL, err := nixpkgsArchiveURL(commit)
	if err != nil {
		t.Fatal(err)
	}
	if archiveURL != wantArchive {
		t.Errorf("nixpkgsArchiveURL() = %q, want %q", archiveURL, wantArchive)
	}
	url, err := nixpkgsURL(commit)
	if err != nil {
		t.Fatal(err)
	}
	if url != want {
		t.Errorf("nixpkgsURL() = %q, want %q", url, want)
	}
	info, err := getNixpkgsInfo(commit)
	if err != nil {
		t.Fatal(err)
	}
	if info.URL != want {
		t.Errorf("URL = %q, want %q", info.URL, want)
	}
	if info.TarURL != wantArchive {
		t.Errorf("TarURL = %q, want %q", info.TarURL, wantArchive)
	}
}

func TestGetNixpkgsInfoDefaultsToGitHub(t *testing.T) {
	t.Setenv(envir.DevboxCache, "")
	t.Setenv(envir.DevboxNixpkgsArchiveURLTemplate, "")

	const commit = "e21fec321d73511849707a7585e4ea155ee4bf40"
	url, err := nixpkgsURL(commit)
	if err != nil {
		t.Fatal(err)
	}
	if want := "github:NixOS/nixpkgs/" + commit; url != want {
		t.Errorf("nixpkgsURL() = %q, want %q", url, want)
	}
	info, err := getNixpkgsInfo(commit)
	if err != nil {
		t.Fatal(err)
	}
	if want := "github:NixOS/nixpkgs/" + commit; info.URL != want {
		t.Errorf("URL = %q, want %q", info.URL, want)
	}
}

func TestGetNixpkgsInfoRejectsTemplateWithoutCommit(t *testing.T) {
	t.Setenv(envir.DevboxNixpkgsArchiveURLTemplate, "https://mirror.example/nixpkgs/latest.tar.gz")

	if _, err := nixpkgsArchiveURL("e21fec321d73511849707a7585e4ea155ee4bf40"); err == nil {
		t.Fatal("expected an error for a template without {commit}")
	}
}

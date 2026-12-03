package nix

import (
	"testing"

	"go.jetify.com/devbox/nix/flake"
)

func TestRouteNixpkgsInstallables(t *testing.T) {
	t.Setenv("DEVBOX_NIXPKGS_ARCHIVE_URL_TEMPLATE", "https://mirror.example/nixpkgs/{commit}.tar.gz")

	installables := []string{
		"github:NixOS/nixpkgs/478c8314389ef60a6286b825d8ab363ab62f73bd?dir=nixpkgs&narHash=sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=&lastModified=123#legacyPackages.x86_64-linux.jq^bin",
		"github:example/project/478c8314389ef60a6286b825d8ab363ab62f73bd#hello",
		"github:NixOS/nixpkgs/nixos-unstable#hello",
	}
	if err := RouteNixpkgsInstallables(installables); err != nil {
		t.Fatal(err)
	}

	got, err := flake.ParseInstallable(installables[0])
	if err != nil {
		t.Fatal(err)
	}
	if got.Ref.Type != flake.TypeTarball || got.Ref.URL != "https://mirror.example/nixpkgs/478c8314389ef60a6286b825d8ab363ab62f73bd.tar.gz" {
		t.Errorf("routed ref = %#v", got.Ref)
	}
	if got.AttrPath != "legacyPackages.x86_64-linux.jq" || got.Outputs != "bin" {
		t.Errorf("routed installable lost its attribute or outputs: %#v", got)
	}
	if got.Ref.Dir != "nixpkgs" || got.Ref.NARHash == "" || got.Ref.LastModified != 123 {
		t.Errorf("routed installable lost reference metadata: %#v", got.Ref)
	}
	if installables[1] != "github:example/project/478c8314389ef60a6286b825d8ab363ab62f73bd#hello" {
		t.Errorf("non-nixpkgs ref changed: %q", installables[1])
	}
	if installables[2] != "github:NixOS/nixpkgs/nixos-unstable#hello" {
		t.Errorf("unpinned nixpkgs ref changed: %q", installables[2])
	}
}

func TestRouteNixpkgsInstallablesWithoutTemplate(t *testing.T) {
	t.Setenv("DEVBOX_NIXPKGS_ARCHIVE_URL_TEMPLATE", "")
	installable := "github:NixOS/nixpkgs/478c8314389ef60a6286b825d8ab363ab62f73bd#jq"
	installables := []string{installable}
	if err := RouteNixpkgsInstallables(installables); err != nil {
		t.Fatal(err)
	}
	if installables[0] != installable {
		t.Errorf("default installable changed: %q", installables[0])
	}
}

func TestRouteNixpkgsInstallablesRejectsInvalidTemplate(t *testing.T) {
	t.Setenv("DEVBOX_NIXPKGS_ARCHIVE_URL_TEMPLATE", "file:///tmp/{commit}.tar.gz")
	installables := []string{"github:NixOS/nixpkgs/478c8314389ef60a6286b825d8ab363ab62f73bd#jq"}
	if err := RouteNixpkgsInstallables(installables); err == nil {
		t.Fatal("expected invalid archive URL template to fail")
	}
}

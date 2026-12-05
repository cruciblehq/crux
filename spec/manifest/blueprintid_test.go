package manifest

import (
	"errors"
	"testing"
)

func TestBlueprintIDValidate(t *testing.T) {
	id := BlueprintID{
		Name:    "acme/shop",
		Version: "1.2.3",
	}
	if err := id.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestBlueprintIDValidate_VersionFromZero(t *testing.T) {
	id := BlueprintID{
		Name:    "acme/shop",
		Version: "0.1.0",
	}
	if err := id.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestBlueprintIDValidate_Prerelease(t *testing.T) {
	id := BlueprintID{
		Name:    "acme/shop",
		Version: "1.2.3-rc.1",
	}
	if err := id.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestBlueprintIDValidate_NoName(t *testing.T) {
	id := BlueprintID{Version: "1.0.0"}
	if err := id.Validate(); !errors.Is(err, ErrInvalidBlueprintID) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintID)
	}
}

func TestBlueprintIDValidate_NoNamespace(t *testing.T) {
	id := BlueprintID{
		Name:    "shop",
		Version: "1.0.0",
	}
	if err := id.Validate(); !errors.Is(err, ErrInvalidBlueprintID) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintID)
	}
}

func TestBlueprintIDValidate_Registry(t *testing.T) {
	id := BlueprintID{
		Name:    "https://hub.example.com/acme/shop",
		Version: "1.0.0",
	}
	if err := id.Validate(); !errors.Is(err, ErrInvalidBlueprintID) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintID)
	}
}

func TestBlueprintIDValidate_NameWithDot(t *testing.T) {
	id := BlueprintID{
		Name:    "acme/my.shop",
		Version: "1.0.0",
	}
	if err := id.Validate(); !errors.Is(err, ErrInvalidBlueprintID) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintID)
	}
}

func TestBlueprintIDValidate_NoVersion(t *testing.T) {
	id := BlueprintID{Name: "acme/shop"}
	if err := id.Validate(); !errors.Is(err, ErrInvalidBlueprintID) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintID)
	}
}

func TestBlueprintIDValidate_Number(t *testing.T) {
	id := BlueprintID{
		Name:    "acme/shop",
		Version: "3",
	}
	if err := id.Validate(); !errors.Is(err, ErrInvalidBlueprintID) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintID)
	}
}

func TestBlueprintIDValidate_LeadingZero(t *testing.T) {
	id := BlueprintID{
		Name:    "acme/shop",
		Version: "01.2.3",
	}
	if err := id.Validate(); !errors.Is(err, ErrInvalidBlueprintID) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintID)
	}
}

func TestBlueprintIDValidate_PrefixV(t *testing.T) {
	id := BlueprintID{
		Name:    "acme/shop",
		Version: "v1.2.3",
	}
	if err := id.Validate(); !errors.Is(err, ErrInvalidBlueprintID) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintID)
	}
}

func TestBlueprintIDValidate_BuildMetadata(t *testing.T) {
	id := BlueprintID{
		Name:    "acme/shop",
		Version: "1.2.3+b",
	}
	if err := id.Validate(); !errors.Is(err, ErrInvalidBlueprintID) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintID)
	}
}

func TestBlueprintIDValidate_PrereleaseBuildMetadata(t *testing.T) {
	id := BlueprintID{
		Name:    "acme/shop",
		Version: "1.2.3-rc.1+b",
	}
	if err := id.Validate(); !errors.Is(err, ErrInvalidBlueprintID) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintID)
	}
}

func TestBlueprintIDValidate_Spaces(t *testing.T) {
	id := BlueprintID{
		Name:    "acme/shop",
		Version: " 1.2.3",
	}
	if err := id.Validate(); !errors.Is(err, ErrInvalidBlueprintID) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidBlueprintID)
	}
}

func TestBlueprintIDString(t *testing.T) {
	if got := (BlueprintID{
		Name:    "acme/shop",
		Version: "1.2.3",
	}).String(); got != "acme.shop.1.2.3" {
		t.Fatalf("BlueprintID.String() = %q, want %q", got, "acme.shop.1.2.3")
	}
}

func TestBlueprintIDCompare_Versions(t *testing.T) {
	a := BlueprintID{
		Name:    "acme/shop",
		Version: "1.2.0",
	}
	b := BlueprintID{
		Name:    "acme/shop",
		Version: "1.10.0",
	}
	if got := a.Compare(b); got != -1 {
		t.Errorf("Compare() = %d, want -1", got)
	}
}

func TestBlueprintIDCompare_PrereleaseBeforeStable(t *testing.T) {
	a := BlueprintID{
		Name:    "acme/shop",
		Version: "1.0.0",
	}
	b := BlueprintID{
		Name:    "acme/shop",
		Version: "1.0.0-rc.1",
	}
	if got := a.Compare(b); got != 1 {
		t.Errorf("Compare() = %d, want 1", got)
	}
}

func TestBlueprintIDCompare_PrereleaseIdentifiers(t *testing.T) {
	a := BlueprintID{
		Name:    "acme/shop",
		Version: "1.0.0-alpha.2",
	}
	b := BlueprintID{
		Name:    "acme/shop",
		Version: "1.0.0-beta.1",
	}
	if got := a.Compare(b); got != -1 {
		t.Errorf("Compare() = %d, want -1", got)
	}
}

func TestBlueprintIDCompare_NotAVersion(t *testing.T) {
	a := BlueprintID{
		Name:    "acme/shop",
		Version: "x",
	}
	b := BlueprintID{
		Name:    "acme/shop",
		Version: "9.0.0",
	}
	if got := a.Compare(b); got != 1 {
		t.Errorf("Compare() = %d, want 1", got)
	}
}

func TestBlueprintIDCompare_Name(t *testing.T) {
	a := BlueprintID{
		Name:    "acme/blog",
		Version: "9.0.0",
	}
	b := BlueprintID{
		Name:    "acme/shop",
		Version: "1.0.0",
	}
	if got := a.Compare(b); got != -1 {
		t.Errorf("Compare() = %d, want -1", got)
	}
}

func TestBlueprintIDCompare_Equal(t *testing.T) {
	a := BlueprintID{
		Name:    "acme/shop",
		Version: "1.2.3",
	}
	if got := a.Compare(a); got != 0 {
		t.Errorf("Compare() = %d, want 0", got)
	}
}

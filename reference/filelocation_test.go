package reference

import (
	"errors"
	"testing"
)

func TestParseFileLocation_Absolute(t *testing.T) {
	for _, s := range []string{"file:///srv/api.tar.zst", "file:/srv/api.tar.zst"} {
		file, err := parseFileLocation(s)
		if err != nil || file != "/srv/api.tar.zst" {
			t.Errorf("parseFileLocation(%q) = %q, %v, want %q, nil", s, file, err, "/srv/api.tar.zst")
		}
	}
}

func TestParseFileLocation_Relative(t *testing.T) {
	file, err := parseFileLocation("file:dist/api.tar.zst")
	if err != nil || file != "dist/api.tar.zst" {
		t.Errorf("parseFileLocation() = %q, %v, want %q, nil", file, err, "dist/api.tar.zst")
	}
}

func TestParseFileLocation_PercentEncoded(t *testing.T) {
	file, err := parseFileLocation("file:my%20dist/api.tar.zst")
	if err != nil || file != "my dist/api.tar.zst" {
		t.Errorf("parseFileLocation() = %q, %v, want %q, nil", file, err, "my dist/api.tar.zst")
	}
}

func TestParseFileLocation_Invalid(t *testing.T) {
	for _, s := range []string{"file:", "file://host/srv/api.tar.zst", "file:///srv/api.tar.zst?x=1", "file:///srv/api.tar.zst#top", "file:bad%zz"} {
		if _, err := parseFileLocation(s); !errors.Is(err, ErrInvalidFileLocation) {
			t.Errorf("parseFileLocation(%q) = %v, want %v", s, err, ErrInvalidFileLocation)
		}
	}
}

func TestFileLocationURL_RoundTrip(t *testing.T) {
	for _, file := range []string{"/srv/api.tar.zst", "dist/api.tar.zst", "../api.tar.zst", "my dist/api.tar.zst", "/a b/c.tar.zst"} {
		got, err := parseFileLocation(fileLocationURL(file))
		if err != nil || got != file {
			t.Errorf("parseFileLocation(%q) = %q, %v, want %q, nil", fileLocationURL(file), got, err, file)
		}
	}
}

func TestIsFileLocation(t *testing.T) {
	if !isFileLocation("file:api.tar.zst") || !isFileLocation("FILE:///api.tar.zst") {
		t.Error("isFileLocation() = false for a file URL, want true")
	}
	if isFileLocation("acme/api") || isFileLocation("https://hub.example.com/acme/api") {
		t.Error("isFileLocation() = true for a resource location, want false")
	}
}

package crex

import "testing"

func testPath() []segment {
	return []segment{
		{label: "stage", value: "2"},
		{label: "step", value: "build", named: true},
	}
}

func TestPathText(t *testing.T) {
	if got, want := pathText(testPath(), false), `stage 2 > step "build"`; got != want {
		t.Errorf("pathText() = %q, want %q", got, want)
	}
}

func TestPathTextRedacted(t *testing.T) {
	if got, want := pathText(testPath(), true), "stage 2 > step <redacted>"; got != want {
		t.Errorf("pathText() = %q, want %q", got, want)
	}
}

func TestAppendBreadcrumb(t *testing.T) {
	if got, want := appendBreadcrumb("bad", testPath()), `bad (at stage 2 > step "build")`; got != want {
		t.Errorf("appendBreadcrumb() = %q, want %q", got, want)
	}
}

func TestAppendBreadcrumbWithoutText(t *testing.T) {
	if got, want := appendBreadcrumb("", testPath()), `(at stage 2 > step "build")`; got != want {
		t.Errorf("appendBreadcrumb() = %q, want %q", got, want)
	}
}

func TestAppendBreadcrumbWithoutPath(t *testing.T) {
	if got, want := appendBreadcrumb("bad", nil), "bad"; got != want {
		t.Errorf("appendBreadcrumb() = %q, want %q", got, want)
	}
}

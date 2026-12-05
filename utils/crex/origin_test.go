package crex

import "testing"

func TestPackagePathOfMethod(t *testing.T) {
	if got, want := packagePath("example.com/a/b.(*T).Method"), "example.com/a/b"; got != want {
		t.Errorf("packagePath() = %q, want %q", got, want)
	}
}

func TestPackagePathOfMain(t *testing.T) {
	if got, want := packagePath("main.main"), "main"; got != want {
		t.Errorf("packagePath() = %q, want %q", got, want)
	}
}

func TestSourceFileLeavesOutBuildDirectory(t *testing.T) {
	if got, want := sourceFile("example.com/a/b.F", "/home/someone/src/b/f.go"), "example.com/a/b/f.go"; got != want {
		t.Errorf("sourceFile() = %q, want %q", got, want)
	}
}

func TestOriginOfNoCalls(t *testing.T) {
	if got := originOf(nil); got != (Frame{}) {
		t.Errorf("originOf(nil) = %+v, want the zero frame", got)
	}
}

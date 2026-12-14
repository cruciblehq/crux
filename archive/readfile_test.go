package archive

import (
	"archive/tar"
	"bytes"
	"errors"
	"testing"
)

func TestReadFile(t *testing.T) {
	data := tarBytes(t,
		entry{
			header: &tar.Header{
				Name:     "other.txt",
				Typeflag: tar.TypeReg,
				Mode:     0o644,
			},
			body: "other",
		},
		entry{
			header: &tar.Header{
				Name:     "file.txt",
				Typeflag: tar.TypeReg,
				Mode:     0o644,
			},
			body: "hello",
		},
	)

	got, err := ReadFile(zstdBytes(t, data), Zstd, "file.txt", 1024)
	if err != nil {
		t.Fatalf("ReadFile() = %v, want nil", err)
	}
	if string(got) != "hello" {
		t.Errorf("ReadFile() = %q, want %q", got, "hello")
	}
}

func TestReadFileDotPrefix(t *testing.T) {
	data := tarBytes(t, entry{
		header: &tar.Header{
			Name:     "./file.txt",
			Typeflag: tar.TypeReg,
			Mode:     0o644,
		},
		body: "hello",
	})

	got, err := ReadFile(bytes.NewReader(data), Tar, "file.txt", 1024)
	if err != nil {
		t.Fatalf("ReadFile() = %v, want nil", err)
	}
	if string(got) != "hello" {
		t.Errorf("ReadFile() = %q, want %q", got, "hello")
	}
}

func TestReadFileWrittenArchive(t *testing.T) {
	src := t.TempDir()
	createTestFiles(t, src)

	got, err := ReadFile(writeArchive(t, src, Gzip), Gzip, "subdir/nested.txt", 1024)
	if err != nil {
		t.Fatalf("ReadFile() = %v, want nil", err)
	}
	if string(got) != "nested" {
		t.Errorf("ReadFile() = %q, want %q", got, "nested")
	}
}

func TestReadFileNotFound(t *testing.T) {
	data := tarBytes(t, entry{
		header: &tar.Header{
			Name:     "other.txt",
			Typeflag: tar.TypeReg,
			Mode:     0o644,
		},
		body: "other",
	})

	_, err := ReadFile(bytes.NewReader(data), Tar, "file.txt", 1024)
	if !errors.Is(err, ErrFileNotFound) {
		t.Errorf("ReadFile() = %v, want %v", err, ErrFileNotFound)
	}
}

func TestReadFileNotInSubdirectory(t *testing.T) {
	data := tarBytes(t, entry{
		header: &tar.Header{
			Name:     "dir/file.txt",
			Typeflag: tar.TypeReg,
			Mode:     0o644,
		},
		body: "hello",
	})

	_, err := ReadFile(bytes.NewReader(data), Tar, "file.txt", 1024)
	if !errors.Is(err, ErrFileNotFound) {
		t.Errorf("ReadFile() = %v, want %v", err, ErrFileNotFound)
	}
}

func TestReadFileSymlink(t *testing.T) {
	data := tarBytes(t, entry{
		header: &tar.Header{
			Name:     "file.txt",
			Typeflag: tar.TypeSymlink,
			Linkname: "other.txt",
		},
	})

	_, err := ReadFile(bytes.NewReader(data), Tar, "file.txt", 1024)
	if !errors.Is(err, ErrFileNotFound) {
		t.Errorf("ReadFile() = %v, want %v", err, ErrFileNotFound)
	}
}

func TestReadFileTooLarge(t *testing.T) {
	data := tarBytes(t, entry{
		header: &tar.Header{
			Name:     "file.txt",
			Typeflag: tar.TypeReg,
			Mode:     0o644,
		},
		body: "hello",
	})

	_, err := ReadFile(bytes.NewReader(data), Tar, "file.txt", 4)
	if !errors.Is(err, ErrFileTooLarge) {
		t.Errorf("ReadFile() = %v, want %v", err, ErrFileTooLarge)
	}
}

func TestReadFileAtLimit(t *testing.T) {
	data := tarBytes(t, entry{
		header: &tar.Header{
			Name:     "file.txt",
			Typeflag: tar.TypeReg,
			Mode:     0o644,
		},
		body: "hello",
	})

	got, err := ReadFile(bytes.NewReader(data), Tar, "file.txt", 5)
	if err != nil {
		t.Fatalf("ReadFile() = %v, want nil", err)
	}
	if string(got) != "hello" {
		t.Errorf("ReadFile() = %q, want %q", got, "hello")
	}
}

func TestReadFileCorrupt(t *testing.T) {
	_, err := ReadFile(bytes.NewReader([]byte("not an archive")), Zstd, "file.txt", 1024)
	if !errors.Is(err, ErrInvalidArchive) {
		t.Errorf("ReadFile() = %v, want %v", err, ErrInvalidArchive)
	}
}

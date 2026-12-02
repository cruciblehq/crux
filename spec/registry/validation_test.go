package registry

import (
	"errors"
	"testing"
)

func TestValidateVersionString_Valid(t *testing.T) {
	if err := validateVersionString("1.0.0"); err != nil {
		t.Errorf("validateVersionString(%q) = %v, want nil", "1.0.0", err)
	}
}

func TestValidateVersionString_Invalid_Empty(t *testing.T) {
	err := validateVersionString("")
	if !errors.Is(err, ErrVersionInvalid) {
		t.Errorf("validateVersionString(%q) = %v, want %v", "", err, ErrVersionInvalid)
	}
}

func TestValidateVersionString_Invalid_Format(t *testing.T) {
	err := validateVersionString("not-a-version")
	if !errors.Is(err, ErrVersionInvalid) {
		t.Errorf("validateVersionString(%q) = %v, want %v", "not-a-version", err, ErrVersionInvalid)
	}
}

func TestValidateVersionString_Invalid_MajorMinorOnly(t *testing.T) {
	err := validateVersionString("1.0")
	if !errors.Is(err, ErrVersionInvalid) {
		t.Errorf("validateVersionString(%q) = %v, want %v", "1.0", err, ErrVersionInvalid)
	}
}

func TestValidateVersionString_Invalid_PrefixV(t *testing.T) {
	err := validateVersionString("v1.0.0")
	if !errors.Is(err, ErrVersionInvalid) {
		t.Errorf("validateVersionString(%q) = %v, want %v", "v1.0.0", err, ErrVersionInvalid)
	}
}

func TestValidateVersionString_Invalid_BuildMetadata(t *testing.T) {
	err := validateVersionString("1.0.0+build.1")
	if !errors.Is(err, ErrVersionInvalid) {
		t.Errorf("validateVersionString(%q) = %v, want %v", "1.0.0+build.1", err, ErrVersionInvalid)
	}
}

func TestValidateTimestamps_Valid_Equal(t *testing.T) {
	if err := validateTimestamps(1, 1); err != nil {
		t.Errorf("validateTimestamps(1, 1) = %v, want nil", err)
	}
}

func TestValidateTimestamps_Valid_UpdatedAfterCreated(t *testing.T) {
	if err := validateTimestamps(1, 2); err != nil {
		t.Errorf("validateTimestamps(1, 2) = %v, want nil", err)
	}
}

func TestValidateTimestamps_Invalid_ZeroCreated(t *testing.T) {
	err := validateTimestamps(0, 1)
	if !errors.Is(err, ErrTimestampInvalid) {
		t.Errorf("validateTimestamps(0, 1) = %v, want %v", err, ErrTimestampInvalid)
	}
}

func TestValidateTimestamps_Invalid_ZeroUpdated(t *testing.T) {
	err := validateTimestamps(1, 0)
	if !errors.Is(err, ErrTimestampInvalid) {
		t.Errorf("validateTimestamps(1, 0) = %v, want %v", err, ErrTimestampInvalid)
	}
}

func TestValidateTimestamps_Invalid_UpdatedBeforeCreated(t *testing.T) {
	err := validateTimestamps(2, 1)
	if !errors.Is(err, ErrTimestampOrder) {
		t.Errorf("validateTimestamps(2, 1) = %v, want %v", err, ErrTimestampOrder)
	}
}

func TestValidateDigest_Valid(t *testing.T) {
	if err := validateDigest("sha256:abc123def456"); err != nil {
		t.Errorf("validateDigest(%q) = %v, want nil", "sha256:abc123def456", err)
	}
}

func TestValidateDigest_Invalid_NoColon(t *testing.T) {
	err := validateDigest("sha256abc123")
	if !errors.Is(err, ErrDigestInvalid) {
		t.Errorf("validateDigest(%q) = %v, want %v", "sha256abc123", err, ErrDigestInvalid)
	}
}

func TestValidateDigest_Invalid_UppercaseHex(t *testing.T) {
	err := validateDigest("sha256:ABCDEF")
	if !errors.Is(err, ErrDigestInvalid) {
		t.Errorf("validateDigest(%q) = %v, want %v", "sha256:ABCDEF", err, ErrDigestInvalid)
	}
}

func TestValidateDigest_Invalid_Empty(t *testing.T) {
	err := validateDigest("")
	if !errors.Is(err, ErrDigestInvalid) {
		t.Errorf("validateDigest(%q) = %v, want %v", "", err, ErrDigestInvalid)
	}
}

func TestValidateCount_Zero(t *testing.T) {
	if err := validateCount(0); err != nil {
		t.Errorf("validateCount(0) = %v, want nil", err)
	}
}

func TestValidateCount_Positive(t *testing.T) {
	if err := validateCount(5); err != nil {
		t.Errorf("validateCount(5) = %v, want nil", err)
	}
}

func TestValidateCount_Negative(t *testing.T) {
	err := validateCount(-1)
	if !errors.Is(err, ErrCountNegative) {
		t.Errorf("validateCount(-1) = %v, want %v", err, ErrCountNegative)
	}
}

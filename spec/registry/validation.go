package registry

import (
	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/utils-go/crex"
)

// Checks that a version string from the registry is valid.
//
// The version must parse with [reference.ParseVersion] and be written in
// canonical form, as [reference.Version.String] writes it. The registry
// files releases under that form, so a "v" prefix, spaces, or build metadata
// are refused.
func validateVersionString(version string) error {
	v, err := reference.ParseVersion(version)
	if err != nil {
		return crex.Wrap(ErrVersionInvalid, err)
	}
	if v.String() != version {
		return crex.Newf(ErrVersionInvalid, "version %q must be written as %q", version, v)
	}
	return nil
}

// Checks that timestamps are valid.
//
// Both createdAt and updatedAt must be positive unix epochs, and updatedAt
// must not precede createdAt.
func validateTimestamps(createdAt, updatedAt int64) error {
	if createdAt <= 0 {
		return ErrTimestampInvalid
	}
	if updatedAt <= 0 {
		return ErrTimestampInvalid
	}
	if updatedAt < createdAt {
		return ErrTimestampOrder
	}
	return nil
}

// Checks that a digest string is valid.
//
// It must parse with [reference.ParseDigest] and be written as the parsed
// digest is, such as "sha256:abcdef...".
func validateDigest(digest string) error {
	d, err := reference.ParseDigest(digest)
	if err != nil {
		return crex.Wrap(ErrDigestInvalid, err)
	}
	if d.String() != digest {
		return crex.Newf(ErrDigestInvalid, "digest %q must be written as %q", digest, d)
	}
	return nil
}

// Checks that a count is valid.
//
// Counts must not be negative.
func validateCount(n int) error {
	if n < 0 {
		return ErrCountNegative
	}
	return nil
}

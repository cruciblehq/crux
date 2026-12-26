package reference

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/cruciblehq/crux/crex"
)

// Algorithm of the digests Crucible computes.
const digestSHA256 = "sha256"

var (
	digestAlgorithmPattern = regexp.MustCompile(`^[a-z0-9]+$`) // Digest algorithm: lowercase letters and digits.
	digestHashPattern      = regexp.MustCompile(`^[a-f0-9]+$`) // Digest hash: lowercase hex.
)

// Content-addressable digest for resource verification.
//
// Digests ensure immutability and integrity of referenced resources. When a
// digest is present, the reference is considered "frozen" and always refers
// to the exact same content.
//
// This type only validates the format (algorithm:hash). Actual hash validation
// against file contents is performed at a higher layer.
type Digest struct {
	Algorithm string // Cryptographic hash algorithm (e.g., "sha256").
	Hash      string // Hex-encoded hash value.
}

// Parses a digest string in the format "algorithm:hash".
//
// Surrounding space is removed, and the algorithm and hash are normalized to
// lowercase before they are validated ([Digest.Validate]). The algorithm and
// the hash length are not checked against known algorithms.
func ParseDigest(s string) (*Digest, error) {
	s = strings.TrimSpace(s)

	colonIdx := strings.Index(s, ":")
	if colonIdx == -1 {
		return nil, crex.Newf(ErrInvalidDigest, "digest %q has no colon between its algorithm and hash", s)
	}

	d := &Digest{
		Algorithm: strings.ToLower(s[:colonIdx]),
		Hash:      strings.ToLower(s[colonIdx+1:]),
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return d, nil
}

// Reads r to the end and returns the SHA-256 digest of what it read.
//
// This is a bundle's digest, as registries report it.
func ComputeDigest(r io.Reader) (*Digest, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Reason("the data to digest could not be read").
			Err()
	}
	return &Digest{
		Algorithm: digestSHA256,
		Hash:      hex.EncodeToString(h.Sum(nil)),
	}, nil
}

// Validates that the algorithm is lowercase letters and digits, and the hash
// lowercase hex.
func (d *Digest) Validate() error {
	if d.Algorithm == "" {
		return crex.Newf(ErrInvalidDigest, "digest %q has no algorithm", d.String())
	}
	if d.Hash == "" {
		return crex.Newf(ErrInvalidDigest, "digest %q has no hash", d.String())
	}
	if !digestAlgorithmPattern.MatchString(d.Algorithm) {
		return crex.Newf(ErrInvalidDigest, "digest algorithm %q must be lowercase letters and digits", d.Algorithm)
	}
	if !digestHashPattern.MatchString(d.Hash) {
		return crex.Newf(ErrInvalidDigest, "digest hash %q must be lowercase hex", d.Hash)
	}
	return nil
}

// Whether tok is a digest, as [ParseDigest] reads it.
func isDigest(tok string) bool {
	_, err := ParseDigest(tok)
	return err == nil
}

// Returns the canonical string representation (algorithm:hash).
func (d *Digest) String() string {
	return fmt.Sprintf("%s:%s", d.Algorithm, d.Hash)
}

// Whether two digests are identical.
func (d *Digest) Equal(other *Digest) bool {
	if d == nil || other == nil {
		return d == other
	}
	return d.Algorithm == other.Algorithm && d.Hash == other.Hash
}

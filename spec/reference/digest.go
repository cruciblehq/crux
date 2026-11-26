package reference

import (
	"fmt"
	"strings"

	"github.com/cruciblehq/utils-go/crex"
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
// Only validates the format, not the algorithm or hash length. Algorithm and
// hash are normalized to lowercase.
func ParseDigest(s string) (*Digest, error) {
	s = strings.TrimSpace(s)

	colonIdx := strings.Index(s, ":")
	if colonIdx == -1 {
		return nil, crex.Wrap(ErrInvalidDigest, ErrMissingDigestColon)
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

// Validates that the algorithm and hash are both set.
func (d *Digest) Validate() error {
	if d.Algorithm == "" {
		return crex.Wrap(ErrInvalidDigest, ErrEmptyDigestAlgorithm)
	}
	if d.Hash == "" {
		return crex.Wrap(ErrInvalidDigest, ErrEmptyDigestHash)
	}
	return nil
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

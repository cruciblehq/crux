package trust

import "github.com/cruciblehq/crux/utils/crex"

var (
	ErrInvalidInstanceID  = crex.New("invalid instance id")
	ErrInvalidRevocations = crex.New("invalid revocation list")
	ErrInvalidProof       = crex.New("invalid enrollment proof")
	ErrInvalidEnrollment  = crex.New("invalid enrollment")
	ErrInvalidChain       = crex.New("invalid certificate chain")
	ErrInvalidCertificate = crex.New("invalid certificate")
	ErrInvalidSession     = crex.New("invalid TLS session")
	ErrRevoked            = crex.New("certificate revoked")
	ErrInvalidKey         = crex.New("invalid key")
)

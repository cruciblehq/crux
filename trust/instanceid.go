package trust

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/cruciblehq/crux/utils/crex"
)

// Number of random bytes in an instance identifier.
const instanceIDSize = 16

// DNS suffix of every instance name.
const instanceDomain = "instance.crucible"

// Identifier the client assigns to an instance when it creates it.
//
// The identifier is 16 random bytes in lowercase hexadecimal. It never changes
// for the life of the instance and does not depend on the instance's address.
type InstanceID string

// Returns a new random instance identifier.
func NewInstanceID() InstanceID {
	return InstanceID(randHex(instanceIDSize))
}

// Returns the DNS name that identifies the instance in its agent's certificate.
//
// The client checks this name on every connection instead of the address it
// dialed, so port forwards and address changes do not affect identity.
func (id InstanceID) Name() string {
	return fmt.Sprintf("%s.%s", id, instanceDomain)
}

// Checks that the identifier is 32 lowercase hexadecimal characters.
func (id InstanceID) Validate() error {
	s := string(id)
	if len(s) != hex.EncodedLen(instanceIDSize) || strings.ToLower(s) != s {
		return crex.Newf(ErrInvalidInstanceID, "%q is not %d lowercase hex characters", s, hex.EncodedLen(instanceIDSize))
	}
	if _, err := hex.DecodeString(s); err != nil {
		return crex.Newf(ErrInvalidInstanceID, "%q is not hexadecimal", s)
	}
	return nil
}

// Returns n random bytes as a lowercase hex string.
//
// crypto/rand.Read never fails, so there is no error to return.
func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

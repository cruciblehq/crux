package cache

// One archive held in the cache.
type Entry struct {
	Digest    string `codec:"digest"`     // Digest of the archive, such as "sha256:ab12...".
	Size      int64  `codec:"size"`       // Size of the archive in bytes.
	Reference string `codec:"reference"`  // Reference the archive was stored for; empty when unknown.
	CreatedAt int64  `codec:"created_at"` // When the archive was stored, in Unix seconds.
	UsedAt    int64  `codec:"used_at"`    // When the archive was last stored or extracted, in Unix seconds.
}

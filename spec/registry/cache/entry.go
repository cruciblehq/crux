package cache

// One archive held in the cache.
type Entry struct {
	Digest    string `json:"digest"`    // Digest of the archive, such as "sha256:ab12...".
	Size      int64  `json:"size"`      // Size of the archive in bytes.
	Reference string `json:"reference"` // Reference the archive was stored for; empty when unknown.
	CreatedAt int64  `json:"createdAt"` // When the archive was stored, in Unix seconds.
	UsedAt    int64  `json:"usedAt"`    // When the archive was last stored or extracted, in Unix seconds.
}

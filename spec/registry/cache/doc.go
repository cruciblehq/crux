// Package cache provides a local cache of package archives, keyed by digest
// and guarded by a file lock.
//
// The cache stores package archives locally, avoiding redundant downloads
// from remote registries and holding local package archives a deployment
// uses. Each archive is stored under its digest, so identical content is
// stored once. All operations are protected by a file lock across processes
// and a mutex within the process.
//
// The caller chooses the cache root (<cache-root> below) and passes it to
// [Open]. A digest "<algorithm>:<hash>" is split into the algorithm, the first
// two characters of the hash, and the rest of the hash.
//
//	<cache-root>/
//	  cache.lock                                  File lock
//	  archives/                                   Stored archives
//	    <algorithm>/<hash[:2]>/<hash[2:]>/
//	      meta.json                               Entry metadata (JSON)
//	      archive.tar.zst                         Compressed archive
//	  extracted/                                  Extracted contents (on demand)
//	    <algorithm>/<hash[:2]>/<hash[2:]>/
//	      ...                                     Archive contents
//
// Archives and extracted contents are stored in parallel trees. Deleting an
// entry with [Cache.Delete], or clearing the cache with [Cache.Clear], removes
// both the archive and any extracted contents.
//
// Opening the cache and putting an archive:
//
//	c, err := cache.Open(root)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer c.Close()
//
//	entry, err := c.Put("acme/api 1.0.0", archiveReader)
//
// Extracting cached contents:
//
//	dir, err := c.Extract(entry.Digest)
package cache

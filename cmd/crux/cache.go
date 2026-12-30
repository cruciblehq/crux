package main

// Manages the local resource cache.
type CacheCmd struct {
	List   *CacheListCmd   `cmd:"" aliases:"ls" help:"List all cached entries."`
	Delete *CacheDeleteCmd `cmd:"" help:"Delete specific cached entries."`
	Clear  *CacheClearCmd  `cmd:"" help:"Clear all cached entries."`
}

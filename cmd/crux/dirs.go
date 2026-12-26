package main

import (
	"path/filepath"

	"github.com/adrg/xdg"
)

// Names of the directories of each part of crux, below its directory in each
// XDG base directory.
const (
	localDirName    = "local"    // Local provider, below the data and cache directories.
	registryDirName = "registry" // Registry cache, below the cache directory.
	trustDirName    = "trust"    // Certificate authority, below the data directory.
	secretsDirName  = "secrets"  // Credentials of registries, below the data directory.
	reportsDirName  = "reports"  // Reports of failures, below the data directory.
)

// Returns the directory for settings the user configures.
//
// Every directory of crux follows the XDG base directory layout and lives
// under the user's home, so no other user can create or replace it.
func configDir() string {
	return filepath.Join(xdg.ConfigHome, programName)
}

// Returns the directory for data crux keeps across runs.
func dataDir() string {
	return filepath.Join(xdg.DataHome, programName)
}

// Returns the directory for data crux can download or rebuild again.
func cacheDir() string {
	return filepath.Join(xdg.CacheHome, programName)
}

// Returns the directory of the files the local provider keeps.
func localDataDir() string {
	return filepath.Join(dataDir(), localDirName)
}

// Returns the directory of the files the local provider can create again.
//
// It sits in the cache directory rather than the system temporary directory,
// because a fixed name in a directory every user can write to can be taken
// over by another user.
func localCacheDir() string {
	return filepath.Join(cacheDir(), localDirName)
}

// Returns the directory for the registry cache.
func registryDir() string {
	return filepath.Join(cacheDir(), registryDirName)
}

// Returns the certificate authority's directory, which holds its certificates,
// its private keys, and its instances' records.
func trustDir() string {
	return filepath.Join(dataDir(), trustDirName)
}

// Returns the directory for the credentials of registries.
//
// The directory and its files are readable only by the user.
func secretsDir() string {
	return filepath.Join(dataDir(), secretsDirName)
}

// Returns the directory for reports of failures, kept so the user can read
// them before they are sent.
func reportsDir() string {
	return filepath.Join(dataDir(), reportsDirName)
}

package main

import (
	"path/filepath"

	"github.com/adrg/xdg"
)

// Names of the directories crux keeps, below its directory in each XDG base
// directory.
const (
	limaDirName      = "lima"      // Vendored Lima installation.
	limaHomeDirName  = "vm"        // Lima home holding the Lima VM.
	registryDirName  = "registry"  // Registry cache.
	tempDirName      = "tmp"       // Temporary staging files.
	trustDirName     = "trust"     // Certificate authority certificates and revocation list.
	instancesDirName = "instances" // Instance identifiers and enrollment tokens.
	secretsDirName   = "secrets"   // Private keys and credentials.
	reportsDirName   = "reports"   // Reports of failures.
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

// Returns the directory of the vendored Lima installation.
func limaDir() string {
	return filepath.Join(dataDir(), limaDirName)
}

// Returns the Lima home directory that holds the Lima VM.
func limaHomeDir() string {
	return filepath.Join(dataDir(), limaHomeDirName)
}

// Returns the directory for the registry cache.
func registryDir() string {
	return filepath.Join(cacheDir(), registryDirName)
}

// Returns the directory for the certificate authority's public files.
//
// The private keys are kept in [secretsDir], not here.
func trustDir() string {
	return filepath.Join(dataDir(), trustDirName)
}

// Returns the directory for instance records.
func instancesDir() string {
	return filepath.Join(dataDir(), instancesDirName)
}

// Returns the directory for private keys and credentials.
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

// Returns the directory for temporary files.
//
// It sits in the cache directory rather than the system temp directory,
// because a fixed name in a directory every user can write to can be taken
// over by another user.
func tempDir() string {
	return filepath.Join(cacheDir(), tempDirName)
}

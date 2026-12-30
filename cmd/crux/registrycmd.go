package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
	"github.com/cruciblehq/crux/xos"
	"golang.org/x/term"
)

// Registry settings.
const (
	builtinRegistry      = "crucible"        // Registry that is always available, at [DefaultRegistryURL].
	registriesFile       = "registries.yaml" // File in the configuration directory that lists the configured registries.
	registrySecretPrefix = "registry."       // Prefix of the file name in the secrets directory holding a registry's credential.
)

// Description of errors from reading or writing the registry settings.
const descRegistrySettings = "failed to use registry settings"

// Longest name of a configured registry.
const maxRegistryNameLength = 63

// Rule of names of configured registries, for error messages.
const registryNameRule = "1 to 63 lowercase letters and digits, starting with a letter, optionally separated by single hyphens"

// Matches a configured registry's name, as [registryNameRule] describes.
var registryNamePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)

// Manages the registries crux pushes to and pulls from.
type RegistryCmd struct {
	Add    RegistryAddCmd    `cmd:"" help:"Add a registry, or store the credential for one."`
	List   RegistryListCmd   `cmd:"" aliases:"ls" help:"List the registries."`
	Remove RegistryRemoveCmd `cmd:"" aliases:"rm" help:"Remove a registry and its credential."`
	Use    RegistryUseCmd    `cmd:"" help:"Set the default registry."`
}

// Returns the registry settings file's path.
func registryConfigPath() string {
	return filepath.Join(configDir(), registriesFile)
}

// Returns the path of the file holding the credential of the registry called name.
func registryCredentialPath(name string) string {
	return filepath.Join(secretsDir(), registrySecretPrefix+name)
}

// Returns the credential stored for the registry called name, or an empty string.
func readRegistryCredential(name string) (string, error) {
	credential, err := os.ReadFile(registryCredentialPath(name))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", crex.From(crex.Explain(err)).
			Description(descRegistrySettings).
			Reason("the credential of registry %q could not be read", name).
			Err()
	}
	return string(credential), nil
}

// Stores credential as the credential of the registry called name, readable
// only by the user.
func storeRegistryCredential(name, credential string) error {
	err := os.MkdirAll(secretsDir(), xos.OwnerDirMode)
	if err == nil {
		err = xos.WriteFile(registryCredentialPath(name), []byte(credential), xos.OwnerFileMode)
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description("failed to store credential").
			Reason("the credential could not be written to %s", secretsDir()).
			Err()
	}
	return nil
}

// Returns a source for the registry called name.
//
// An empty name selects the default registry. Each request carries the
// credential of the registry it goes to ([registryCredentials]). With
// --no-local-resources, the source refuses local resources.
func openRegistrySource(name string) (registry.Source, error) {
	c, err := loadRegistryConfig()
	if err != nil {
		return registry.Source{}, err
	}
	if name == "" {
		name = c.defaultName()
	}
	entry, ok := c.find(name)
	if !ok {
		return registry.Source{}, unknownRegistryError(name)
	}
	reg, err := parseRegistryURL(entry.URL)
	if err != nil {
		return registry.Source{}, err
	}
	credentials, err := c.credentials(entry.Name)
	if err != nil {
		return registry.Source{}, err
	}
	src, err := registry.NewSource(reg, defaultNamespace, registryDir(), credentials)
	if err != nil {
		return registry.Source{}, err
	}
	if rootCmd.NoLocalResources {
		src = src.WithoutLocalResources()
	}
	return src, nil
}

// Checks that name can name a registry, as [registryNameRule] describes.
//
// The name is one of the user's arguments, so one that breaks the rule is the
// user's fault.
func validateRegistryName(name string) error {
	if len(name) <= maxRegistryNameLength && registryNamePattern.MatchString(name) {
		return nil
	}
	return crex.Fail(nil).
		Description("invalid registry name").
		Reason("registry name %q must be %s", name, crex.Safe(registryNameRule)).
		Recovery("Choose a name such as 'staging', then try again.").
		Blame(crex.BlameUser).
		Err()
}

// Parses raw, a URL the user gave, as a registry URL.
func parseRegistryURL(raw string) (reference.Registry, error) {
	reg, err := reference.ParseRegistry(raw)
	if err != nil {
		return reference.Registry{}, crex.From(err).
			Description("invalid registry URL").
			Reason("registry URL %q is not an http or https URL with a host", raw).
			Recovery("Use a URL such as 'https://registry.example.com', then try again.").
			Blame(crex.BlameUser).
			Err()
	}
	return reg, nil
}

// Returns the error for a registry name that is not configured.
//
// The name is one of the user's arguments, so it is the user's fault.
func unknownRegistryError(name string) error {
	return crex.Fail(nil).
		Description("unknown registry").
		Reason("no registry named %q is configured", name).
		Recovery("Run 'crux registry list' to see the registries, or 'crux registry add' to add one.").
		Blame(crex.BlameUser).
		Err()
}

// Returns the error for a registry settings file that cannot be read or written.
func registryConfigError(err error) error {
	return crex.From(crex.Explain(err)).
		Description(descRegistrySettings).
		Reason("registry settings file %s could not be read or written", registryConfigPath()).
		Err()
}

// Reads a credential from standard input.
//
// On a terminal, prompt is shown and the input is not echoed. Otherwise the
// first line of standard input is read, so a credential can be piped in.
func readCredential(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		fmt.Fprint(os.Stderr, prompt)
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", crex.From(crex.Explain(err)).
				Reason("the credential could not be read from the terminal").
				Err()
		}
		return strings.TrimSpace(string(b)), nil
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", crex.From(crex.Explain(err)).
			Reason("the credential could not be read from standard input").
			Err()
	}
	return strings.TrimSpace(line), nil
}

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/cruciblehq/crux/codec"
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
const descRegistrySettings = "cannot use registry settings"

// Longest name of a configured registry.
const maxRegistryNameLength = 63

// Rule of names of configured registries, for error messages.
const registryNameRule = "1 to 63 lowercase letters and digits, starting with a letter, optionally separated by single hyphens"

// Matches a name of a configured registry, as [registryNameRule] describes.
var registryNamePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)

// Manages the registries crux pushes to and pulls from.
type RegistryCmd struct {
	Add    RegistryAddCmd    `cmd:"" help:"Add a registry, or store the credential for one."`
	List   RegistryListCmd   `cmd:"" aliases:"ls" help:"List the registries."`
	Remove RegistryRemoveCmd `cmd:"" aliases:"rm" help:"Remove a registry and its credential."`
	Use    RegistryUseCmd    `cmd:"" help:"Set the default registry."`
}

// Registry crux knows about.
type registryEntry struct {
	Name string `codec:"name"` // Name the registry is referred to by.
	URL  string `codec:"url"`  // Base URL of the registry.
}

// Registries the user configured, as kept in [registriesFile].
type registryConfig struct {
	Default    string          `codec:"default,omitempty"`    // The default registry's name; empty for [builtinRegistry].
	Registries []registryEntry `codec:"registries,omitempty"` // Configured registries other than [builtinRegistry].
}

// Reads the registry settings, or returns empty settings if there are none yet.
func loadRegistryConfig() (*registryConfig, error) {
	data, err := os.ReadFile(registryConfigPath())
	if errors.Is(err, fs.ErrNotExist) {
		return &registryConfig{}, nil
	}
	if err != nil {
		return nil, registryConfigError(err)
	}
	var c registryConfig
	if err := codec.Decode(data, &c, codec.YAML); err != nil {
		return nil, registryConfigError(err)
	}
	return &c, nil
}

// Writes the registry settings.
func (c *registryConfig) save() error {
	data, err := codec.Encode(c, codec.YAML)
	if err != nil {
		return registryConfigError(err)
	}
	if err := os.MkdirAll(configDir(), xos.DefaultDirMode); err != nil {
		return registryConfigError(err)
	}
	if err := xos.WriteFile(registryConfigPath(), data, xos.DefaultFileMode); err != nil {
		return registryConfigError(err)
	}
	return nil
}

// Returns the registry called name, including [builtinRegistry].
func (c *registryConfig) find(name string) (registryEntry, bool) {
	if name == builtinRegistry {
		return registryEntry{
			Name: builtinRegistry,
			URL:  defaultRegistryURL,
		}, true
	}
	for _, e := range c.Registries {
		if e.Name == name {
			return e, true
		}
	}
	return registryEntry{}, false
}

// Returns every registry, starting with [builtinRegistry].
func (c *registryConfig) all() []registryEntry {
	builtin, _ := c.find(builtinRegistry)
	return append([]registryEntry{builtin}, c.Registries...)
}

// Adds e, replacing a registry with the same name.
func (c *registryConfig) set(e registryEntry) {
	for i := range c.Registries {
		if c.Registries[i].Name == e.Name {
			c.Registries[i] = e
			return
		}
	}
	c.Registries = append(c.Registries, e)
}

// Removes the registry called name, and makes [builtinRegistry] the default if it was.
func (c *registryConfig) remove(name string) {
	c.Registries = slices.DeleteFunc(c.Registries, func(e registryEntry) bool {
		return e.Name == name
	})
	if c.Default == name {
		c.Default = ""
	}
}

// Returns the default registry's name.
func (c *registryConfig) defaultName() string {
	if c.Default == "" {
		return builtinRegistry
	}
	return c.Default
}

// Returns the path of the registry settings file.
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
			Description("cannot store credential").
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

// The configured registries' credentials.
//
// A credential is read from the secrets directory only when a request to its
// registry is made.
type registryCredentials struct {
	names map[reference.Registry]string // Name of the configured registry whose credential each registry gets.
}

// Returns every configured registry's credentials.
//
// Several names may have the same registry URL. The registry called selected
// then gets its own credential; any other registry gets the credential of the
// first name configured for it.
func (c *registryConfig) credentials(selected string) (registryCredentials, error) {
	names := make(map[reference.Registry]string)
	for _, e := range c.all() {
		reg, err := parseRegistryURL(e.URL)
		if err != nil {
			return registryCredentials{}, err
		}
		if _, ok := names[reg]; !ok || e.Name == selected {
			names[reg] = e.Name
		}
	}
	return registryCredentials{names: names}, nil
}

// Returns the stored credential for r, or an empty string when r is not
// configured or has no credential.
func (rc registryCredentials) Credential(_ context.Context, r reference.Registry) (string, error) {
	name, ok := rc.names[r]
	if !ok {
		return "", nil
	}
	return readRegistryCredential(name)
}

// Checks that name can name a registry, as [registryNameRule] describes.
//
// The name is an argument of the user, so one that breaks the rule is the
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
// The name is an argument of the user, so it is the user's fault.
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

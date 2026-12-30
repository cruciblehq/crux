package main

import (
	"errors"
	"io/fs"
	"os"
	"slices"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/xos"
)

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

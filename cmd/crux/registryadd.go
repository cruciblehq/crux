package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/cruciblehq/crux/crex"
)

// Represents the 'crux registry add' command.
type RegistryAddCmd struct {
	Name string `arg:"" help:"Name to refer to the registry by."`
	URL  string `arg:"" optional:"" help:"Base URL of the registry. Not needed for the built-in 'crucible' registry."`
}

// Adds a registry and stores its credential.
//
// For the built-in registry only the credential is stored. The credential is read
// from standard input, without echo on a terminal.
func (c *RegistryAddCmd) Run(ctx context.Context) error {
	if err := validateRegistryName(c.Name); err != nil {
		return err
	}
	if err := c.validateURL(); err != nil {
		return err
	}

	cfg, err := loadRegistryConfig()
	if err != nil {
		return err
	}
	credential, err := c.askCredential()
	if err != nil {
		return err
	}
	if err := storeRegistryCredential(c.Name, credential); err != nil {
		return err
	}

	if c.Name != builtinRegistry {
		cfg.set(registryEntry{
			Name: c.Name,
			URL:  c.URL,
		})
		if err := cfg.save(); err != nil {
			return err
		}
	}

	slog.InfoContext(ctx, "registry added", "name", c.Name)
	return nil
}

// Reads the registry's credential from standard input, without echo on a
// terminal. The user must enter one.
func (c *RegistryAddCmd) askCredential() (string, error) {
	credential, err := readCredential(fmt.Sprintf("Credential for %s: ", c.Name))
	if err != nil {
		return "", crex.From(crex.Explain(err)).
			Description("failed to read credential").
			Reason("the credential could not be read from standard input").
			Err()
	}
	if credential == "" {
		return "", crex.Fail(nil).
			Description("missing credential").
			Reason("no credential was entered").
			Recovery("Run 'crux registry add' again and enter the credential for the registry.").
			Blame(crex.BlameUser).
			Err()
	}
	return credential, nil
}

// Checks the URL against the registry name, and puts it in canonical form.
//
// The built-in registry takes no URL; every other registry needs one.
func (c *RegistryAddCmd) validateURL() error {
	if c.Name == builtinRegistry {
		if c.URL != "" {
			return crex.Fail(nil).
				Description("unexpected registry URL").
				Reason("registry %q is built in and has a fixed URL", crex.Safe(builtinRegistry)).
				Recovery("Run 'crux registry add %s' without a URL.", crex.Safe(builtinRegistry)).
				Blame(crex.BlameUser).
				Err()
		}
		return nil
	}
	if c.URL == "" {
		return crex.Fail(nil).
			Description("missing registry URL").
			Reason("registry %q needs a URL", c.Name).
			Recovery("Run 'crux registry add %s <url>'.", c.Name).
			Blame(crex.BlameUser).
			Err()
	}
	reg, err := parseRegistryURL(c.URL)
	if err != nil {
		return err
	}
	c.URL = reg.String()
	return nil
}

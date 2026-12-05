package cli

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/cruciblehq/crux/dirs"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/file"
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
func (c *RegistryAddCmd) Run(_ context.Context) error {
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

	credential, err := readCredential(fmt.Sprintf("Credential for %s: ", c.Name))
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description("cannot read credential").
			Reason("the credential could not be read from standard input").
			Err()
	}
	if credential == "" {
		return crex.Fail(nil).
			Description("missing credential").
			Reason("no credential was entered").
			Recovery("Run 'crux registry add' again and enter the credential for the registry.").
			Blame(crex.BlameUser).
			Err()
	}
	err = os.MkdirAll(dirs.Secrets(), file.OwnerDirMode)
	if err == nil {
		err = file.WriteFile(registryCredentialPath(c.Name), []byte(credential), file.OwnerFileMode)
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description("cannot store credential").
			Reason("the credential could not be written to %s", dirs.Secrets()).
			Err()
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

	slog.Info("registry added", "name", c.Name)
	return nil
}

// Checks the URL against the registry name, and puts it in canonical form.
//
// The built-in registry takes no URL; every other registry needs one.
func (c *RegistryAddCmd) validateURL() error {
	if c.Name == builtinRegistry {
		if c.URL != "" {
			return crex.Fail(nil).
				Description("unexpected registry URL").
				Reason("the %q registry is built in and has a fixed URL", crex.Safe(builtinRegistry)).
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

package main

import (
	"context"
	"fmt"
)

// Represents the 'crux version' command.
type VersionCmd struct{}

// Executes the version command.
func (c *VersionCmd) Run(ctx context.Context) error {
	fmt.Println(buildInfo.String())
	return nil
}

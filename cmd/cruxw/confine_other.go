//go:build !linux

package main

// Does nothing. cruxw serves only on Linux, so it fails before it would serve.
func confine() error {
	return nil
}

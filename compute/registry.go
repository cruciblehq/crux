package compute

import "github.com/cruciblehq/utils-go/crex"

// Provider registered under each name.
var providers = map[ProviderName]Provider{
	Local: localProvider{},
}

// Returns the [Provider] registered under name.
//
// Returns [ErrUnsupportedProvider] if no provider has that name.
func ProviderFor(name ProviderName) (Provider, error) {
	p, ok := providers[name]
	if !ok {
		return nil, crex.ProgrammingErrorf("unknown compute provider", "no provider is registered as %q", name).
			Cause(ErrUnsupportedProvider).
			Err()
	}
	return p, nil
}

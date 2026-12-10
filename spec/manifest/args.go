package manifest

import "github.com/cruciblehq/crux/utils/crex"

// Named string arguments.
//
// Each key must be a param name ([validateParamName]). Values are always
// plain strings; type coercion and interpolation may happen later, during
// the build stage.
type Args map[string]string

// Validates all keys in the argument map.
func (a Args) Validate() error {
	for k := range a {
		if err := validateParamName(k); err != nil {
			return crex.Wrap(ErrInvalidArgs, err)
		}
	}
	return nil
}

package crex

// Wraps err with identity.
//
// Use it when the code knows which failure err is, and nothing more. A nil
// err returns nil.
func Wrap(identity, err error) error {
	return From(err).
		Is(identity).
		build()
}

// Wraps err with identity and the formatted reason.
//
// A nil err returns nil.
func Wrapf(identity, err error, format string, args ...any) error {
	return From(err).
		Is(identity).
		Reason(format, args...).
		build()
}

// Wraps err with where in an ordered structure the failure was found, by the
// 1-based ordinal of an entry, as in "stage 2".
//
// A nil err returns nil.
func At(err error, label string, ordinal int) error {
	return From(err).
		At(label, ordinal).
		build()
}

// Wraps err with where in a structure the failure was found, by the name of
// an entry, as in `stage "build"`.
//
// A nil err returns nil.
func AtName(err error, label, name string) error {
	return From(err).
		AtName(label, name).
		build()
}

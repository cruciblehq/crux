// Package authority is crux's certificate authority.
//
// The root and issuer private keys are files readable only by the user, kept in
// their own directory. Their certificates and the revocation list are public
// and live in another directory.
//
// The root signs the issuer and every agent certificate. The issuer signs a
// new client certificate each time crux runs, and is renewed from the root
// before a client certificate could outlive it.
//
// The authority also keeps a record of each instance it enrolls, readable
// only by the user. Creating the record returns the enrollment data the
// instance boots with. Once the instance's agent listens, the authority
// enrolls it, signing its certificate after it proves it holds the record's
// token, and then connects to it over mutual TLS:
//
//	enrollment, err := auth.CreateInstance(name)
//	err = auth.AwaitInstance(ctx, name, addr)
//	a, err := auth.ConnectInstance(ctx, name, addr)
package authority

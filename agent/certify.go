package agent

// Requests installation of the agent's certificate.
//
// The client sends this to [PatternCertify] to finish enrollment. The root
// signs the certificate for the life of the instance, so it is never renewed.
// The agent checks that the certificate is signed by the root, names its
// instance, and holds its key. Installing it consumes the enrollment token.
// The agent answers 204 with no body.
type CertifyRequest struct {
	Certificate []byte `codec:"certificate"` // DER encoded agent certificate.
}

package httpx

// HTTP header names.
const (
	HeaderContentType   = "Content-Type"  // Media type of the message body.
	HeaderAccept        = "Accept"        // Media types the client accepts in the response.
	HeaderAuthorization = "Authorization" // Credentials that authenticate the client.
	HeaderLocation      = "Location"      // Path of the entity a request created.
)

// Authorization scheme for bearer tokens (RFC 6750).
const AuthSchemeBearer = "Bearer"

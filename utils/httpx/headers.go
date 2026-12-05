package httpx

// HTTP header names.
const (
	HeaderContentType        = "Content-Type"        // Media type of the message body.
	HeaderContentLength      = "Content-Length"      // Size of the message body in bytes.
	HeaderContentDisposition = "Content-Disposition" // How to present the body, such as a download with a file name.
	HeaderAccept             = "Accept"              // Media types the client accepts in the response.
	HeaderAuthorization      = "Authorization"       // Credentials that authenticate the client.
	HeaderLocation           = "Location"            // Path of the entity a request created.
	HeaderRequestID          = "X-Request-ID"        // Identifier of the request in the logs of the server.
)

// Authorization scheme for bearer tokens (RFC 6750).
const AuthSchemeBearer = "Bearer"

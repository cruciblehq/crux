package xhttp

// HTTP header names.
const (
	HeaderContentType        = "Content-Type"        // The message body's media type.
	HeaderContentLength      = "Content-Length"      // The message body's size in bytes.
	HeaderContentDisposition = "Content-Disposition" // How to present the body, such as a download with a file name.
	HeaderAccept             = "Accept"              // Media types the client accepts in the response.
	HeaderAuthorization      = "Authorization"       // Credentials that authenticate the client.
	HeaderLocation           = "Location"            // Path of the entity a request created.
	HeaderRequestID          = "X-Request-ID"        // The request's identifier in the server's logs.
)

// Authorization scheme for bearer tokens (RFC 6750).
const AuthSchemeBearer = "Bearer"

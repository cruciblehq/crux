package reference

import (
	"strings"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xhttp"
)

// Fewest slash separated parts of a location with a registry: the scheme, the
// empty part after it, the host, the namespace, and the name.
const minRegistryParts = 5

// Whitespace-tokenized identifier string parser.
type identifierParser struct {
	tokens []string // Tokenized input
	pos    int      // Parser position in tokens
}

// Parses the tokens into an Identifier, expecting contextType, or any type when
// contextType is empty.
func (p *identifierParser) parse(contextType string) (*Identifier, error) {
	if contextType != "" {
		if err := ValidateType(contextType); err != nil {
			return nil, crex.Wrap(ErrInvalidIdentifier, err)
		}
	}

	if len(p.tokens) == 0 {
		return nil, crex.Newf(ErrInvalidIdentifier, "the identifier is empty")
	}

	id := &Identifier{}

	if err := p.parseType(id, contextType); err != nil {
		return nil, err
	}

	if err := p.parseLocation(id); err != nil {
		return nil, err
	}

	if tok, ok := p.peek(); ok {
		return nil, crex.Newf(ErrInvalidIdentifier, "identifier %q has unexpected text %q after its location", strings.Join(p.tokens, " "), tok)
	}

	return id, nil
}

// Returns the current token without advancing.
func (p *identifierParser) peek() (string, bool) {
	if p.pos >= len(p.tokens) {
		return "", false
	}
	return p.tokens[p.pos], true
}

// Returns the current token and advances.
func (p *identifierParser) next() (string, bool) {
	tok, ok := p.peek()
	if ok {
		p.pos++
	}
	return tok, ok
}

// Parses the optional type prefix.
//
// A type given in the tokens must match contextType, unless contextType is
// empty, in which case the given type becomes the identifier's.
func (p *identifierParser) parseType(id *Identifier, contextType string) error {
	id.typ = contextType

	tok, ok := p.peek()
	if !ok || !typePattern.MatchString(tok) {
		return nil
	}

	// Look ahead: if the next token is a location with a slash or a scheme,
	// the current one is a type, not a location.
	if p.pos+1 < len(p.tokens) {
		next := p.tokens[p.pos+1]
		if !strings.Contains(next, "/") && !isFileLocation(next) {
			return nil
		}
	} else {
		// Single token remaining; it's a path, not a type.
		return nil
	}

	// Token is a type; must match context.
	if contextType == "" {
		id.typ = tok
	} else if tok != contextType {
		return crex.Newf(ErrInvalidIdentifier, "resource type %q is given where %q is expected", tok, contextType)
	}
	p.pos++

	return nil
}

// Parses the resource location.
//
// A file URL names a local bundle. A location with a registry starts with its
// URL, so everything before the namespace and name belongs to the registry.
// Without a registry, the location is a name or a namespace and name. Registry
// and namespace may be empty in the parsed result; callers are expected to
// apply defaults when needed.
func (p *identifierParser) parseLocation(id *Identifier) error {
	tok, ok := p.next()
	if !ok {
		return crex.Newf(ErrInvalidIdentifier, "identifier %q has a resource type but no location", strings.Join(p.tokens, " "))
	}

	if isFileLocation(tok) {
		file, err := parseFileLocation(tok)
		if err != nil {
			return crex.Wrap(ErrInvalidIdentifier, err)
		}
		id.file = file
		return nil
	}
	return parseResourceLocation(id, tok)
}

// Parses tok, the location of a resource that is not a local file, into id's
// registry, namespace, and name.
func parseResourceLocation(id *Identifier, tok string) error {
	parts := strings.Split(tok, "/")
	n := len(parts)

	switch {
	case strings.Contains(tok, schemeSeparator):
		if n < minRegistryParts {
			return crex.Newf(ErrInvalidIdentifier, "location %q has a registry but no namespace and name", tok)
		}
		registry, err := ParseRegistry(strings.Join(parts[:n-2], "/"))
		if err != nil {
			return crex.Wrap(ErrInvalidIdentifier, err)
		}
		id.registry = registry
		id.namespace = parts[n-2]
		id.name = parts[n-1]
	case n == 2:
		id.namespace = parts[0]
		id.name = parts[1]
	case n == 1:
		id.name = parts[0]
	default:
		return crex.Newf(ErrInvalidIdentifier, "location %q has more than a namespace and name, and a registry must start with %s%s or %s%s", tok, xhttp.SchemeHTTPS, schemeSeparator, xhttp.SchemeHTTP, schemeSeparator)
	}

	if n >= 2 {
		if err := ValidateNamespace(id.namespace); err != nil {
			return crex.Wrap(ErrInvalidIdentifier, err)
		}
	}
	if err := ValidateName(id.name); err != nil {
		return crex.Wrap(ErrInvalidIdentifier, err)
	}
	return nil
}

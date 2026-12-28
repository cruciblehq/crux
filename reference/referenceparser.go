package reference

import (
	"strings"

	"github.com/cruciblehq/crux/crex"
)

// Whitespace-tokenized reference string parser.
type referenceParser struct {
	tokens []string // Tokenized input.
	pos    int      // Parser position in tokens.
}

// Parses the tokens into a Reference.
func (p *referenceParser) parse(contextType string) (*Reference, error) {
	ref, err := p.parseIdentifier(contextType)
	if err != nil {
		return nil, err
	}
	if err := p.parseVersionFor(ref); err != nil {
		return nil, err
	}
	if err := p.parseDigest(ref); err != nil {
		return nil, err
	}
	if tok, ok := p.peek(); ok {
		return nil, crex.Newf(ErrInvalidReference, "reference %q has unexpected text %q after its digest", strings.Join(p.tokens, " "), tok)
	}
	return ref, nil
}

// Parses the identifier at the start of the tokens, in contextType, and moves
// past it.
func (p *referenceParser) parseIdentifier(contextType string) (*Reference, error) {
	idEnd := p.findIdentifierEnd()
	if idEnd == 0 {
		return nil, crex.Newf(ErrInvalidReference, "reference %q names no resource", strings.Join(p.tokens, " "))
	}
	idParser := &identifierParser{
		tokens: p.tokens[:idEnd],
	}
	id, err := idParser.parse(contextType)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidReference, err)
	}
	p.pos = idEnd
	return &Reference{
		Identifier: *id,
	}, nil
}

// Parses the reference's version. A local resource takes none, so only a digest
// may follow its identifier.
func (p *referenceParser) parseVersionFor(ref *Reference) error {
	if !ref.IsLocal() {
		return p.parseVersion(ref)
	}
	if tok, ok := p.peek(); ok && !isDigest(tok) {
		return crex.Newf(ErrInvalidReference, "local file %q takes no version but has version %q", ref.LocalPath(), tok)
	}
	return nil
}

// Finds the end position of identifier tokens.
//
// The identifier ends when we encounter a version constraint or digest. A
// file URL is always part of the identifier, even when it looks like a digest.
func (p *referenceParser) findIdentifierEnd() int {
	for i, tok := range p.tokens {
		if isFileLocation(tok) {
			continue
		}
		if isDigest(tok) {
			return i
		}
		if looksLikeVersion(tok) {
			return i
		}
	}
	return len(p.tokens)
}

// Returns the current token without advancing.
func (p *referenceParser) peek() (string, bool) {
	if p.pos >= len(p.tokens) {
		return "", false
	}
	return p.tokens[p.pos], true
}

// Returns the current token and advances.
func (p *referenceParser) next() (string, bool) {
	tok, ok := p.peek()
	if ok {
		p.pos++
	}
	return tok, ok
}

// Returns the number of remaining tokens.
func (p *referenceParser) remaining() int {
	return len(p.tokens) - p.pos
}

// Parses the version constraint (required).
//
// The constraint may span multiple tokens and ends at the digest, if any.
func (p *referenceParser) parseVersion(ref *Reference) error {
	var versionTokens []string
	for p.remaining() > 0 {
		tok, _ := p.peek()
		if isDigest(tok) {
			break
		}
		versionTokens = append(versionTokens, tok)
		p.next()
	}

	if len(versionTokens) == 0 {
		return crex.Newf(ErrInvalidReference, "reference %q has no version", strings.Join(p.tokens, " "))
	}

	versionStr := strings.Join(versionTokens, " ")
	constraint, err := ParseVersionConstraint(versionStr)
	if err != nil {
		return crex.Wrap(ErrInvalidReference, err)
	}

	ref.version = constraint
	return nil
}

// Parses the optional digest suffix.
func (p *referenceParser) parseDigest(ref *Reference) error {
	tok, ok := p.peek()
	if !ok {
		return nil
	}

	if !isDigest(tok) {
		return nil
	}

	p.next()
	digest, err := ParseDigest(tok)
	if err != nil {
		return crex.Wrap(ErrInvalidReference, err)
	}

	ref.digest = digest
	return nil
}

// Whether the string looks like a version.
func looksLikeVersion(s string) bool {
	if len(s) == 0 {
		return false
	}
	c := s[0]
	return c == '>' || c == '<' || c == '=' || c == '^' || c == '~' ||
		c == 'v' || c == 'V' || (c >= '0' && c <= '9')
}

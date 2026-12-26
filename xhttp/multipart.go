package xhttp

import (
	"bufio"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/textproto"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xmime"
)

// Media type of a body made of a message part followed by a data part.
const multipartRelated = "multipart/related"

// The multipart media type's parameters.
const (
	boundaryParam = "boundary" // Separator between the parts.
	typeParam     = "type"     // The message part's media type.
)

// Reason of a failure to write a part of a multipart body, with %s for the part.
const reasonWritePart = "the %s part could not be written"

// Writes a body made of a message part followed by a data part.
//
// The body is multipart/related (RFC 2387). The message part comes first and
// holds a value encoded in a codec format. Its media type is also the body's
// type parameter, so the Content-Type alone names the message. The data part
// holds a stream, such as an archive.
type MultipartWriter struct {
	w  *multipart.Writer // Writer of the parts, holding the boundary.
	mt xmime.MediaType   // The message part's media type.
	f  codec.Format      // Format the message part is encoded in.
}

// Returns a writer to w of a multipart body whose message has media type mt
// and is encoded in f.
func NewMultipartWriter(w io.Writer, mt xmime.MediaType, f codec.Format) *MultipartWriter {
	return &MultipartWriter{
		w:  multipart.NewWriter(w),
		mt: mt,
		f:  f,
	}
}

// Returns the body's Content-Type, with its message type and boundary.
func (m *MultipartWriter) ContentType() string {
	return mime.FormatMediaType(multipartRelated, map[string]string{
		typeParam:     m.mt.With(m.f),
		boundaryParam: m.w.Boundary(),
	})
}

// Writes v as the message part, then data as the data part, and ends the body.
//
// The data part has media type dataType. Nothing is written until data yields
// its first byte or ends, so when encoding v or reading data fails at once,
// the underlying writer is left untouched.
func (m *MultipartWriter) Write(v any, dataType xmime.MediaType, data io.Reader) error {
	msg, err := codec.Encode(v, m.f)
	if err != nil {
		return err
	}
	br := bufio.NewReader(data)
	if _, err := br.Peek(1); err != nil && !errors.Is(err, io.EOF) {
		return writeError(err, "the data part could not be read")
	}
	part, err := m.w.CreatePart(textproto.MIMEHeader{
		HeaderContentType: {m.mt.With(m.f)},
	})
	if err != nil {
		return writeError(err, reasonWritePart, "message")
	}
	if _, err := part.Write(msg); err != nil {
		return writeError(err, reasonWritePart, "message")
	}
	part, err = m.w.CreatePart(textproto.MIMEHeader{
		HeaderContentType: {dataType.String()},
	})
	if err != nil {
		return writeError(err, reasonWritePart, "data")
	}
	if _, err := io.Copy(part, br); err != nil {
		return writeError(err, reasonWritePart, "data")
	}
	if err := m.w.Close(); err != nil {
		return writeError(err, "the end of the multipart body could not be written")
	}
	return nil
}

// Returns err, a failure to write or read a body, with the reason format gives.
func writeError(err error, format string, args ...any) error {
	return crex.From(crex.Explain(err)).
		Reason(format, args...).
		Err()
}

// Decodes a multipart body's message part into v and returns the data part.
//
// contentType is the body's Content-Type. Its type parameter and the message
// part must both have media type mt with f's suffix, and the data part must
// have media type dataType. Returns [ErrUnexpectedContentType] when contentType
// is not multipart/related or a media type does not match, and [ErrInvalidBody]
// when the body is not a valid multipart body or the message cannot be decoded.
// The returned reader reads the data part from body, so body must stay open
// until the data part is read.
func ReadMultipart(contentType string, body io.Reader, mt xmime.MediaType, f codec.Format, v any, dataType xmime.MediaType) (io.Reader, error) {
	expected := mt.With(f)
	r, err := multipartReader(contentType, body, expected)
	if err != nil {
		return nil, err
	}
	if err := decodeMessagePart(r, expected, f, v); err != nil {
		return nil, err
	}
	part, err := r.NextRawPart()
	if err != nil {
		return nil, crex.Wrapf(ErrInvalidBody, err, "the data part could not be read")
	}
	if ct := part.Header.Get(HeaderContentType); !xmime.Matches(ct, dataType.String()) {
		return nil, crex.Newf(ErrUnexpectedContentType, "data part has media type %q where %q is expected", ct, dataType)
	}
	return part, nil
}

// Returns a reader of body's parts, a multipart/related body with Content-Type
// contentType, whose message parts have media type expected.
func multipartReader(contentType string, body io.Reader, expected string) (*multipart.Reader, error) {
	bodyType, params, err := mime.ParseMediaType(contentType)
	if err != nil || bodyType != multipartRelated || params[boundaryParam] == "" {
		return nil, crex.Newf(ErrUnexpectedContentType, "%q is not a multipart body", contentType)
	}
	if !xmime.Matches(params[typeParam], expected) {
		return nil, crex.Newf(ErrUnexpectedContentType, "multipart body declares message type %q where %q is expected", params[typeParam], expected)
	}
	return multipart.NewReader(body, params[boundaryParam]), nil
}

// Reads the next part of r, which must have media type expected, and decodes
// it from format f into v.
func decodeMessagePart(r *multipart.Reader, expected string, f codec.Format, v any) error {
	part, err := r.NextRawPart()
	if err != nil {
		return crex.Wrapf(ErrInvalidBody, err, "the message part could not be read")
	}
	if ct := part.Header.Get(HeaderContentType); !xmime.Matches(ct, expected) {
		return crex.Newf(ErrUnexpectedContentType, "message part has media type %q where %q is expected", ct, expected)
	}
	msg, err := io.ReadAll(part)
	if err != nil {
		return crex.Wrapf(ErrInvalidBody, err, "the message part could not be read")
	}
	if err := codec.Decode(msg, v, f); err != nil {
		return crex.Wrap(ErrInvalidBody, err)
	}
	return nil
}

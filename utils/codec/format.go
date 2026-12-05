package codec

// Serialization format supported by the codec.
type Format string

const (
	JSON Format = "json" // JSON serialization format.
	YAML Format = "yaml" // YAML serialization format.
)

// Returns the format as plain text, such as "json".
func (f Format) String() string {
	return string(f)
}

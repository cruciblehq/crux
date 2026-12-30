package recipe

// One line of step output.
type outputLine struct {
	stream string // Stream the line came from.
	text   string // Line without its newline.
}

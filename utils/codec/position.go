package codec

import (
	"reflect"

	"gopkg.in/yaml.v3"
)

// Where a value starts in the text it was decoded from.
//
// A struct that has a field of this type gets the position of the mapping it
// was decoded from, when the format keeps positions (YAML does, JSON does not).
// Tag the field with "-", so it is neither encoded nor read from the input.
type Position struct {
	Line   int // Line, counting from 1, or 0 when unknown.
	Column int // Column, counting from 1, or 0 when unknown.
}

// Type of [Position], to find fields of it.
var positionType = reflect.TypeFor[Position]()

// Adds the position of every mapping under n to out, keyed by the identity of
// the map v that n was decoded into.
//
// v is the value n decoded into, so the walk follows both together.
func collectPositions(n *yaml.Node, v any, out map[uintptr]Position) {
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) > 0 {
			collectPositions(n.Content[0], v, out)
		}
	case yaml.AliasNode:
		collectPositions(n.Alias, v, out)
	case yaml.MappingNode:
		collectMappingPositions(n, v, out)
	case yaml.SequenceNode:
		collectSequencePositions(n, v, out)
	}
}

// Adds the positions of the mappings under the sequence n, decoded into v, to
// out.
func collectSequencePositions(n *yaml.Node, v any, out map[uintptr]Position) {
	s, ok := v.([]any)
	if !ok {
		return
	}
	for i, child := range n.Content {
		if i < len(s) {
			collectPositions(child, s[i], out)
		}
	}
}

// Adds the position of the mapping n, decoded into v, and of the mappings
// under it, to out.
func collectMappingPositions(n *yaml.Node, v any, out map[uintptr]Position) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	out[reflect.ValueOf(m).Pointer()] = Position{
		Line:   n.Line,
		Column: n.Column,
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if child, ok := m[n.Content[i].Value]; ok {
			collectPositions(n.Content[i+1], child, out)
		}
	}
}

// Sets every [Position] field of the struct v to the position of from, the
// map v is decoded from.
//
// Does nothing when v is not a struct, from is not a map, or the codec knows
// no position for from.
func (c *Codec) setPosition(v, from reflect.Value) {
	if len(c.positions) == 0 || v.Kind() != reflect.Struct || from.Kind() != reflect.Map {
		return
	}
	pos, ok := c.positions[from.Pointer()]
	if !ok {
		return
	}
	t := v.Type()
	for i := range t.NumField() {
		if t.Field(i).Type == positionType && v.Field(i).CanSet() {
			v.Field(i).Set(reflect.ValueOf(pos))
		}
	}
}

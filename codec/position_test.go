package codec

import "testing"

type positionedStep struct {
	Position Position `codec:"-"`
	Run      string   `codec:"run"`
}

type positionedStage struct {
	Position Position         `codec:"-"`
	Name     string           `codec:"name"`
	Steps    []positionedStep `codec:"steps"`
}

type positionedRecipe struct {
	Stages []positionedStage `codec:"stages"`
}

const positionedYAML = `stages:
  - name: build
    steps:
      - run: make
      - run: make test
`

func TestDecodePosition(t *testing.T) {
	var r positionedRecipe
	if err := Decode([]byte(positionedYAML), &r, YAML); err != nil {
		t.Fatal(err)
	}
	if got, want := r.Stages[0].Position, (Position{Line: 2, Column: 5}); got != want {
		t.Errorf("stage Position = %+v, want %+v", got, want)
	}
	if got := r.Stages[0].Steps[0].Position.Line; got != 4 {
		t.Errorf("step 1 Line = %d, want 4", got)
	}
	if got := r.Stages[0].Steps[1].Position.Line; got != 5 {
		t.Errorf("step 2 Line = %d, want 5", got)
	}
}

func TestDecodePosition_JSON(t *testing.T) {
	var r positionedRecipe
	if err := Decode([]byte(`{"stages":[{"name":"build"}]}`), &r, JSON); err != nil {
		t.Fatal(err)
	}
	if got := r.Stages[0].Position; got != (Position{}) {
		t.Errorf("Position = %+v, want the zero position", got)
	}
}

func TestEncodeSkipsPosition(t *testing.T) {
	data, err := Encode(positionedStep{
		Position: Position{Line: 3},
		Run:      "make",
	}, YAML)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), "run: make\n"; got != want {
		t.Errorf("Encode() = %q, want %q", got, want)
	}
}

func TestDecodeEmptyYAML(t *testing.T) {
	var r positionedRecipe
	if err := Decode(nil, &r, YAML); err != nil {
		t.Errorf("Decode() = %v, want nil", err)
	}
}

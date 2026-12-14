package manifest

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/utils/codec"
)

func TestStageValidate(t *testing.T) {
	s := Stage{}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStageValidate_ValidNamedStage(t *testing.T) {
	s := Stage{
		Name: "builder",
		From: "crucible/runtime 0.1.0",
	}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStageValidate_ValidPlatform(t *testing.T) {
	s := Stage{Platform: "linux/arm64"}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStageValidate_ArgsWithFrom(t *testing.T) {
	s := Stage{
		From: "img",
		Args: Args{
			"key": "v",
		},
	}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStageValidate_InvalidName(t *testing.T) {
	s := Stage{Name: "bad name"}
	if err := s.Validate(); !errors.Is(err, ErrInvalidStageName) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidStageName)
	}
}

func TestStageValidate_InvalidPlatform(t *testing.T) {
	s := Stage{Platform: "not-a-platform"}
	if err := s.Validate(); !errors.Is(err, ErrInvalidPlatform) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidPlatform)
	}
}

func TestStageValidate_ArgsWithoutFrom(t *testing.T) {
	s := Stage{
		Args: Args{
			"k": "v",
		},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidStage) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidStage)
	}
}

func TestStageValidate_StepUsesPlatformInPlatformStage(t *testing.T) {
	s := Stage{
		Platform: "linux/arm64",
		Steps: []Step{
			{Platform: "linux/amd64"},
		},
	}
	if err := s.Validate(); !errors.Is(err, ErrInvalidStage) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidStage)
	}
}

func TestStageEncode(t *testing.T) {
	s := &Stage{
		Name:     "builder",
		Platform: "linux/arm64",
		From:     "img",
		Args: Args{
			"key": "val",
		},
		Steps: []Step{
			{Run: "echo hi"},
		},
	}
	m, err := s.Encode(&codec.Codec{})
	if err != nil {
		t.Fatalf("Stage.Encode: %v", err)
	}
	out := m.(map[string]any)
	for _, k := range []string{"name", "platform", "from", "args", "steps"} {
		if _, ok := out[k]; !ok {
			t.Fatalf("stage encode missing %q: %v", k, out)
		}
	}
}

func TestStageDecodeRejectsNonMap(t *testing.T) {
	if err := (&Stage{}).Decode(&codec.Codec{}, "not a map"); !errors.Is(err, ErrInvalidStage) {
		t.Fatalf("Stage.Decode(non-map) = %v, want ErrInvalidStage", err)
	}
}

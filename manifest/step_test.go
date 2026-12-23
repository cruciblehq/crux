package manifest

import (
	"errors"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/crex"
)

func TestStepDecodeKeepsLine(t *testing.T) {
	const yaml = `version: 0
resource:
  type: service
  name: acme/app
  version: 1.0.0
entrypoint: ["/app"]
stages:
  - name: service
    steps:
      - run: make
      - run: make test
`
	m, err := Decode(strings.NewReader(yaml))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := As[*Service](m)
	if err != nil {
		t.Fatal(err)
	}
	if got := svc.Stages[0].Steps[1].Position.Line; got != 11 {
		t.Errorf("Line = %d, want 11", got)
	}
}

func TestStepValidate_Unpack(t *testing.T) {
	s := Step{Unpack: "rootfs.tar.gz /"}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStepValidate_UnpackWithWorkdirAndUser(t *testing.T) {
	s := Step{
		Unpack:  "rootfs.tar.gz /",
		Workdir: "/app",
		User:    "0:0",
	}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStepValidate_UnpackAndRunMutuallyExclusive(t *testing.T) {
	s := Step{
		Unpack: "rootfs.tar.gz /",
		Run:    "echo hi",
	}
	const want = "the step sets more than one of run, copy, and unpack"
	if got := crex.Reason(s.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestStepValidate_UnpackAndCopyMutuallyExclusive(t *testing.T) {
	s := Step{
		Unpack: "rootfs.tar.gz /",
		Copy:   "a b",
	}
	const want = "the step sets more than one of run, copy, and unpack"
	if got := crex.Reason(s.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestStepValidate_UnpackRejectsShell(t *testing.T) {
	s := Step{
		Unpack: "rootfs.tar.gz /",
		Shell:  "/bin/bash",
	}
	const want = "the step sets a shell, which copy and unpack do not use"
	if got := crex.Reason(s.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestStepValidate_UnpackRejectsEnv(t *testing.T) {
	s := Step{
		Unpack: "rootfs.tar.gz /",
		Env: map[string]string{
			"A": "1",
		},
	}
	const want = "the step sets environment variables, which copy and unpack do not use"
	if got := crex.Reason(s.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestStepValidate(t *testing.T) {
	s := Step{Run: "echo hi"}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStepValidate_ValidPlatformGroup(t *testing.T) {
	s := Step{
		Platform: "linux/arm64",
		Steps: []Step{
			{Run: "x"},
		},
	}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestStepValidate_Empty(t *testing.T) {
	s := Step{}
	err := s.Validate()
	if !errors.Is(err, ErrInvalidStep) {
		t.Fatalf("Validate() = %v, want %v", err, ErrInvalidStep)
	}
	const want = "the step sets no fields"
	if got := crex.Reason(err); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestStepValidate_MutuallyExclusiveOps(t *testing.T) {
	s := Step{
		Run:  "x",
		Copy: "y",
	}
	const want = "the step sets more than one of run, copy, and unpack"
	if got := crex.Reason(s.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestStepValidate_StepsWithoutPlatform(t *testing.T) {
	s := Step{
		Steps: []Step{
			{Run: "x"},
		},
	}
	const want = "the step has child steps but no platform"
	if got := crex.Reason(s.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestStepValidate_PlatformWithOperation(t *testing.T) {
	s := Step{
		Run:      "x",
		Platform: "linux/arm64",
		Steps: []Step{
			{Run: "y"},
		},
	}
	const want = "the step has child steps, so it cannot also run, copy, or unpack"
	if got := crex.Reason(s.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestStepValidate_ShellWithCopy(t *testing.T) {
	s := Step{
		Copy:  "a b",
		Shell: "sh",
	}
	const want = "the step sets a shell, which copy and unpack do not use"
	if got := crex.Reason(s.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestStepValidate_EnvWithCopy(t *testing.T) {
	s := Step{
		Copy: "a b",
		Env: map[string]string{
			"K": "V",
		},
	}
	const want = "the step sets environment variables, which copy and unpack do not use"
	if got := crex.Reason(s.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestStepValidate_NestedPlatformGroup(t *testing.T) {
	s := Step{
		Platform: "linux/arm64",
		Steps: []Step{
			{Platform: "linux/amd64", Steps: []Step{{Run: "x"}}},
		},
	}
	const want = "the step is a platform group inside another platform group (at step 1)"
	if got := crex.Reason(s.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

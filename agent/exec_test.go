package agent

import (
	"errors"
	"testing"
)

func validExecOptions() ExecOptions {
	return ExecOptions{
		Shell: "/bin/bash",
		Env: map[string]string{
			"PATH": "/usr/bin",
		},
		Workdir: "/app",
		User:    "1000:2000",
	}
}

func TestParseUserUID(t *testing.T) {
	uid, gid, err := ParseUser("1000")
	if err != nil {
		t.Fatalf("ParseUser() = %v, want nil", err)
	}
	if uid != 1000 {
		t.Errorf("uid = %d, want 1000", uid)
	}
	if gid != nil {
		t.Errorf("gid = %d, want nil", *gid)
	}
}

func TestParseUserUIDAndGID(t *testing.T) {
	uid, gid, err := ParseUser("1000:2000")
	if err != nil {
		t.Fatalf("ParseUser() = %v, want nil", err)
	}
	if uid != 1000 {
		t.Errorf("uid = %d, want 1000", uid)
	}
	if gid == nil || *gid != 2000 {
		t.Errorf("gid = %v, want 2000", gid)
	}
}

func TestParseUserAcceptsLargestID(t *testing.T) {
	if _, _, err := ParseUser("2147483647:2147483647"); err != nil {
		t.Errorf("ParseUser() = %v, want nil", err)
	}
}

func TestParseUserRejectsLargeID(t *testing.T) {
	if _, _, err := ParseUser("2147483648"); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("ParseUser() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestParseUserRejectsLargeGID(t *testing.T) {
	if _, _, err := ParseUser("0:2147483648"); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("ParseUser() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestParseUserRejectsName(t *testing.T) {
	if _, _, err := ParseUser("root"); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("ParseUser() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestParseUserRejectsEmptyGID(t *testing.T) {
	if _, _, err := ParseUser("1000:"); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("ParseUser() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestParseUserRejectsThreeParts(t *testing.T) {
	if _, _, err := ParseUser("1:2:3"); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("ParseUser() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestParseUserRejectsSign(t *testing.T) {
	if _, _, err := ParseUser("-1"); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("ParseUser() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestExecOptionsValidate(t *testing.T) {
	if err := validExecOptions().Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestExecOptionsValidateEmpty(t *testing.T) {
	if err := (ExecOptions{}).Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestExecOptionsValidateRelativeShell(t *testing.T) {
	o := validExecOptions()
	o.Shell = "bash"
	if err := o.Validate(); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestExecOptionsValidateRelativeWorkdir(t *testing.T) {
	o := validExecOptions()
	o.Workdir = "app"
	if err := o.Validate(); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestExecOptionsValidateEmptyEnvName(t *testing.T) {
	o := validExecOptions()
	o.Env[""] = "x"
	if err := o.Validate(); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestExecOptionsValidateEnvNameWithEquals(t *testing.T) {
	o := validExecOptions()
	o.Env["A=B"] = "x"
	if err := o.Validate(); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestExecOptionsValidateEnvNameWithNUL(t *testing.T) {
	o := validExecOptions()
	o.Env["A\x00"] = "x"
	if err := o.Validate(); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestExecOptionsValidateEnvValueWithNUL(t *testing.T) {
	o := validExecOptions()
	o.Env["A"] = "x\x00y"
	if err := o.Validate(); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestExecOptionsValidateBadUser(t *testing.T) {
	o := validExecOptions()
	o.User = "root"
	if err := o.Validate(); !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestExecRequestValidate(t *testing.T) {
	r := ExecRequest{
		Command: "true",
		Options: validExecOptions(),
	}
	if err := r.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestExecRequestValidateNoCommand(t *testing.T) {
	if err := (ExecRequest{}).Validate(); !errors.Is(err, ErrInvalidExecRequest) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecRequest)
	}
}

func TestExecRequestValidateBadOptions(t *testing.T) {
	r := ExecRequest{
		Command: "true",
		Options: ExecOptions{
			Workdir: "app",
		},
	}
	err := r.Validate()
	if !errors.Is(err, ErrInvalidExecRequest) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecRequest)
	}
	if !errors.Is(err, ErrInvalidExecOptions) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecOptions)
	}
}

func TestExecResponseValidateOutput(t *testing.T) {
	m := ExecResponse{
		Type:   ExecOutput,
		Stream: StreamStdout,
		Data:   []byte("hi"),
	}
	if err := m.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestExecResponseValidateOutputNoStream(t *testing.T) {
	m := ExecResponse{
		Type: ExecOutput,
		Data: []byte("hi"),
	}
	err := m.Validate()
	if !errors.Is(err, ErrInvalidExecMessage) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecMessage)
	}
	if !errors.Is(err, ErrInvalidStream) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidStream)
	}
}

func TestExecResponseValidateExit(t *testing.T) {
	m := ExecResponse{
		Type: ExecExit,
		Code: 1,
	}
	if err := m.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestExecResponseValidateError(t *testing.T) {
	m := ExecResponse{
		Type: ExecError,
		Error: &Error{
			Code:    ErrorCodeInternalError,
			Message: "boom",
		},
	}
	if err := m.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestExecResponseValidateErrorMissing(t *testing.T) {
	if err := (ExecResponse{Type: ExecError}).Validate(); !errors.Is(err, ErrInvalidExecMessage) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecMessage)
	}
}

func TestExecResponseValidateErrorInvalid(t *testing.T) {
	m := ExecResponse{
		Type: ExecError,
		Error: &Error{
			Code: ErrorCodeInternalError,
		},
	}
	err := m.Validate()
	if !errors.Is(err, ErrInvalidExecMessage) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecMessage)
	}
	if !errors.Is(err, ErrInvalidError) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidError)
	}
}

func TestExecResponseValidateUnknownType(t *testing.T) {
	if err := (ExecResponse{Type: "progress"}).Validate(); !errors.Is(err, ErrInvalidExecMessage) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidExecMessage)
	}
}

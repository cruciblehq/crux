package crex

import "testing"

func TestBlameZeroIsUnknown(t *testing.T) {
	var b Blame
	if b != BlameUnknown {
		t.Errorf("zero Blame = %q, want %q", b, BlameUnknown)
	}
}

func TestBlameString(t *testing.T) {
	if got, want := BlameDeveloper.String(), "developer"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestIsUserRecoverable(t *testing.T) {
	if !IsUserRecoverable(Userf(New("x"), "x")) {
		t.Error("IsUserRecoverable() = false for a user error, want true")
	}
	if IsUserRecoverable(Developerf(New("x"), "x")) {
		t.Error("IsUserRecoverable() = true for a defect, want false")
	}
}

func TestIsReportable(t *testing.T) {
	if !IsReportable(Developerf(New("x"), "x")) {
		t.Error("IsReportable() = false for a defect, want true")
	}
	if !IsReportable(Newf(New("x"), "x")) {
		t.Error("IsReportable() = false when nobody knows who is at fault, want true")
	}
	if IsReportable(Systemf(New("x"), "x")) {
		t.Error("IsReportable() = true for a failure of the environment, want false")
	}
}

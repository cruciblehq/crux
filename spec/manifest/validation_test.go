package manifest

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateParamName(t *testing.T) {
	if err := validateParamName("bar_baz"); err != nil {
		t.Errorf("validateParamName(%q) = %v, want nil", "bar_baz", err)
	}
}

func TestValidateParamName_Uppercase(t *testing.T) {
	if err := validateParamName("Foo"); !errors.Is(err, ErrInvalidParamName) {
		t.Errorf("validateParamName(%q) = %v, want %v", "Foo", err, ErrInvalidParamName)
	}
}

func TestValidateParamName_Hyphen(t *testing.T) {
	if err := validateParamName("foo-bar"); !errors.Is(err, ErrInvalidParamName) {
		t.Errorf("validateParamName(%q) = %v, want %v", "foo-bar", err, ErrInvalidParamName)
	}
}

func TestValidateEnvName(t *testing.T) {
	if err := validateEnvName("DB_URL"); err != nil {
		t.Errorf("validateEnvName(%q) = %v, want nil", "DB_URL", err)
	}
}

func TestValidateEnvName_LeadingDigit(t *testing.T) {
	if err := validateEnvName("1FOO"); !errors.Is(err, ErrInvalidEnvironmentVariable) {
		t.Errorf("validateEnvName(%q) = %v, want %v", "1FOO", err, ErrInvalidEnvironmentVariable)
	}
}

func TestValidateEnvName_Equals(t *testing.T) {
	if err := validateEnvName("FOO=BAR"); !errors.Is(err, ErrInvalidEnvironmentVariable) {
		t.Errorf("validateEnvName(%q) = %v, want %v", "FOO=BAR", err, ErrInvalidEnvironmentVariable)
	}
}

func TestValidatePlatform(t *testing.T) {
	if err := validatePlatform("linux/arm64/v8"); err != nil {
		t.Errorf("validatePlatform(%q) = %v, want nil", "linux/arm64/v8", err)
	}
}

func TestValidatePlatform_NoArch(t *testing.T) {
	if err := validatePlatform("linux"); !errors.Is(err, ErrInvalidPlatform) {
		t.Errorf("validatePlatform(%q) = %v, want %v", "linux", err, ErrInvalidPlatform)
	}
}

func TestValidatePlatform_Uppercase(t *testing.T) {
	if err := validatePlatform("Linux/amd64"); !errors.Is(err, ErrInvalidPlatform) {
		t.Errorf("validatePlatform(%q) = %v, want %v", "Linux/amd64", err, ErrInvalidPlatform)
	}
}

func TestValidateRoutePattern(t *testing.T) {
	if err := validateRoutePattern("/a-b_c.d~e/f"); err != nil {
		t.Errorf("validateRoutePattern(%q) = %v, want nil", "/a-b_c.d~e/f", err)
	}
}

func TestValidateRoutePattern_Query(t *testing.T) {
	if err := validateRoutePattern("/foo?x=1"); !errors.Is(err, ErrInvalidRoutePattern) {
		t.Errorf("validateRoutePattern(%q) = %v, want %v", "/foo?x=1", err, ErrInvalidRoutePattern)
	}
}

func TestValidateRoutePattern_ConsecutiveSlashes(t *testing.T) {
	if err := validateRoutePattern("/foo//bar"); !errors.Is(err, ErrInvalidRoutePattern) {
		t.Errorf("validateRoutePattern(%q) = %v, want %v", "/foo//bar", err, ErrInvalidRoutePattern)
	}
}

func TestValidateServiceID(t *testing.T) {
	if err := validateServiceID("api-2"); err != nil {
		t.Errorf("validateServiceID(%q) = %v, want nil", "api-2", err)
	}
}

func TestValidateServiceID_Uppercase(t *testing.T) {
	if err := validateServiceID("Api"); !errors.Is(err, ErrInvalidServiceID) {
		t.Errorf("validateServiceID(%q) = %v, want %v", "Api", err, ErrInvalidServiceID)
	}
}

func TestValidateEnvironmentID(t *testing.T) {
	if err := validateEnvironmentID("prod"); err != nil {
		t.Errorf("validateEnvironmentID(%q) = %v, want nil", "prod", err)
	}
}

func TestValidateEnvironmentID_Empty(t *testing.T) {
	if err := validateEnvironmentID(""); !errors.Is(err, ErrInvalidEnvironmentID) {
		t.Errorf("validateEnvironmentID(%q) = %v, want %v", "", err, ErrInvalidEnvironmentID)
	}
}

func TestValidateSliceID(t *testing.T) {
	if err := validateSliceID("edge"); err != nil {
		t.Errorf("validateSliceID(%q) = %v, want nil", "edge", err)
	}
}

func TestValidateSliceID_DoubleHyphen(t *testing.T) {
	if err := validateSliceID("edge--1"); !errors.Is(err, ErrInvalidSliceID) {
		t.Errorf("validateSliceID(%q) = %v, want %v", "edge--1", err, ErrInvalidSliceID)
	}
}

func TestValidateReplicaID(t *testing.T) {
	if err := validateReplicaID("r1"); err != nil {
		t.Errorf("validateReplicaID(%q) = %v, want nil", "r1", err)
	}
}

func TestValidateReplicaID_TooLong(t *testing.T) {
	id := strings.Repeat("a", MaxReplicaIDLength+1)
	if err := validateReplicaID(id); !errors.Is(err, ErrInvalidReplicaID) {
		t.Errorf("validateReplicaID(%q) = %v, want %v", id, err, ErrInvalidReplicaID)
	}
}

func TestValidateReplicaID_LeadingDigit(t *testing.T) {
	if err := validateReplicaID("1r"); !errors.Is(err, ErrInvalidReplicaID) {
		t.Errorf("validateReplicaID(%q) = %v, want %v", "1r", err, ErrInvalidReplicaID)
	}
}

func TestValidateWorkerName(t *testing.T) {
	if err := validateWorkerName("main"); err != nil {
		t.Errorf("validateWorkerName(%q) = %v, want nil", "main", err)
	}
}

func TestValidateWorkerName_Underscore(t *testing.T) {
	if err := validateWorkerName("my_worker"); !errors.Is(err, ErrInvalidWorkerName) {
		t.Errorf("validateWorkerName(%q) = %v, want %v", "my_worker", err, ErrInvalidWorkerName)
	}
}

func TestValidateStageName(t *testing.T) {
	if err := validateStageName("build"); err != nil {
		t.Errorf("validateStageName(%q) = %v, want nil", "build", err)
	}
}

func TestValidateStageName_TrailingHyphen(t *testing.T) {
	if err := validateStageName("build-"); !errors.Is(err, ErrInvalidStageName) {
		t.Errorf("validateStageName(%q) = %v, want %v", "build-", err, ErrInvalidStageName)
	}
}

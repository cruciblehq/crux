package manifest

import (
	"errors"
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

func TestValidateVarName(t *testing.T) {
	if err := validateVarName("DB_URL"); err != nil {
		t.Errorf("validateVarName(%q) = %v, want nil", "DB_URL", err)
	}
}

func TestValidateVarName_LeadingDigit(t *testing.T) {
	if err := validateVarName("1FOO"); !errors.Is(err, ErrInvalidVarName) {
		t.Errorf("validateVarName(%q) = %v, want %v", "1FOO", err, ErrInvalidVarName)
	}
}

func TestValidateVarName_Equals(t *testing.T) {
	if err := validateVarName("FOO=BAR"); !errors.Is(err, ErrInvalidVarName) {
		t.Errorf("validateVarName(%q) = %v, want %v", "FOO=BAR", err, ErrInvalidVarName)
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
	if err := ValidateServiceID("api-2"); err != nil {
		t.Errorf("ValidateServiceID(%q) = %v, want nil", "api-2", err)
	}
}

func TestValidateServiceID_Uppercase(t *testing.T) {
	if err := ValidateServiceID("Api"); !errors.Is(err, ErrInvalidServiceID) {
		t.Errorf("ValidateServiceID(%q) = %v, want %v", "Api", err, ErrInvalidServiceID)
	}
}

func TestValidateEnvID(t *testing.T) {
	if err := validateEnvID("prod"); err != nil {
		t.Errorf("validateEnvID(%q) = %v, want nil", "prod", err)
	}
}

func TestValidateEnvID_Empty(t *testing.T) {
	if err := validateEnvID(""); !errors.Is(err, ErrInvalidEnvID) {
		t.Errorf("validateEnvID(%q) = %v, want %v", "", err, ErrInvalidEnvID)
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

package registry

import (
	"errors"
	"testing"
)

func TestPage_Validate_Zero(t *testing.T) {
	if err := (Page{}).Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestPage_Validate_MaxLimit(t *testing.T) {
	if err := (Page{
		Cursor: "abc",
		Limit:  MaxPageLimit,
	}).Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestPage_Validate_NegativeLimit(t *testing.T) {
	err := (Page{Limit: -1}).Validate()
	if !errors.Is(err, ErrInvalidPage) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidPage)
	}
}

func TestPage_Validate_LimitAboveMax(t *testing.T) {
	err := (Page{Limit: MaxPageLimit + 1}).Validate()
	if !errors.Is(err, ErrInvalidPage) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidPage)
	}
}

func TestPage_query_Empty(t *testing.T) {
	if got := (Page{}).query().Encode(); got != "" {
		t.Errorf("query() = %q, want empty", got)
	}
}

func TestPage_query_CursorAndLimit(t *testing.T) {
	query := (Page{
		Cursor: "abc",
		Limit:  5,
	}).query()
	if got := query.Get(ParamCursor); got != "abc" {
		t.Errorf("cursor = %q, want %q", got, "abc")
	}
	if got := query.Get(ParamLimit); got != "5" {
		t.Errorf("limit = %q, want %q", got, "5")
	}
}

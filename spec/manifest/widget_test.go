package manifest

import (
	"errors"
	"testing"
)

func TestWidgetValidate(t *testing.T) {
	w := Widget{Main: "index.js"}
	if err := w.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestWidgetValidate_MissingMain(t *testing.T) {
	w := Widget{Main: ""}
	if err := w.Validate(); !errors.Is(err, ErrInvalidWidget) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidWidget)
	}
}

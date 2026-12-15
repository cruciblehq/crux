package watch

import (
	"testing"

	"github.com/fsnotify/fsnotify"
)

func TestEventPath(t *testing.T) {
	e := &Event{
		event: fsnotify.Event{
			Name: "/tmp/a",
			Op:   fsnotify.Write,
		},
	}
	if got := e.Path(); got != "/tmp/a" {
		t.Errorf("Path() = %q, want %q", got, "/tmp/a")
	}
}

func TestEventIsCreate(t *testing.T) {
	e := &Event{event: fsnotify.Event{Op: fsnotify.Create}}
	if !e.IsCreate() {
		t.Error("IsCreate() = false, want true")
	}
	if e.IsWrite() || e.IsRemove() || e.IsRename() {
		t.Error("a create event reports another operation")
	}
}

func TestEventIsWrite(t *testing.T) {
	e := &Event{event: fsnotify.Event{Op: fsnotify.Write}}
	if !e.IsWrite() {
		t.Error("IsWrite() = false, want true")
	}
	if e.IsCreate() || e.IsRemove() || e.IsRename() {
		t.Error("a write event reports another operation")
	}
}

func TestEventIsRemove(t *testing.T) {
	e := &Event{event: fsnotify.Event{Op: fsnotify.Remove}}
	if !e.IsRemove() {
		t.Error("IsRemove() = false, want true")
	}
	if e.IsCreate() || e.IsWrite() || e.IsRename() {
		t.Error("a remove event reports another operation")
	}
}

func TestEventIsRename(t *testing.T) {
	e := &Event{event: fsnotify.Event{Op: fsnotify.Rename}}
	if !e.IsRename() {
		t.Error("IsRename() = false, want true")
	}
	if e.IsCreate() || e.IsWrite() || e.IsRemove() {
		t.Error("a rename event reports another operation")
	}
}

func TestEventCombinedOperations(t *testing.T) {
	e := &Event{event: fsnotify.Event{Op: fsnotify.Create | fsnotify.Write}}
	if !e.IsCreate() || !e.IsWrite() {
		t.Errorf("IsCreate() = %v, IsWrite() = %v, want both true", e.IsCreate(), e.IsWrite())
	}
}

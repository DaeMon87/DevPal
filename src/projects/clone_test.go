package projects

import (
	"context"
	"errors"
	"testing"
)

func TestCloneRejectsRootsOutsideConfig(t *testing.T) {
	s := newStore(t)
	allowed := []string{t.TempDir()}
	for _, root := range []string{"/tmp", t.TempDir(), allowed[0] + "/../x", ""} {
		_, err := Clone(context.Background(), s, allowed, "https://example.com/o/r.git", root, "", nil)
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("root %q: want ErrInvalid, got %v", root, err)
		}
	}
}

func TestCloneRejectsBadURLBeforeCloning(t *testing.T) {
	s := newStore(t)
	root := t.TempDir()
	_, err := Clone(context.Background(), s, []string{root}, "--upload-pack=x", root, "", nil)
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("want ErrInvalid, got %v", err)
	}
	if list, _ := s.List(); len(list) != 0 {
		t.Error("project registered despite failure")
	}
}

package model

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrorIsByCode(t *testing.T) {
	cause := errors.New("sqlite busy")
	err := fmt.Errorf("wrap: %w", NewError(CodeNotWriter, "other message", cause))
	if !errors.Is(err, ErrNotWriter) {
		t.Fatal("코드가 같으면 errors.Is 가 참이어야 한다")
	}
	if errors.Is(err, ErrSiteNotFound) {
		t.Fatal("코드가 다르면 거짓이어야 한다")
	}
	if !errors.Is(err, cause) {
		t.Fatal("원인을 따라갈 수 있어야 한다")
	}
	if got := CodeOf(err); got != CodeNotWriter {
		t.Fatalf("CodeOf = %q", got)
	}
	if got := CodeOf(errors.New("plain")); got != CodeInternal {
		t.Fatalf("코드가 없는 오류의 CodeOf = %q, want %q", got, CodeInternal)
	}
	if got := CodeOf(nil); got != "" {
		t.Fatalf("CodeOf(nil) = %q", got)
	}
}

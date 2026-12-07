package handlers

import "testing"

func TestNewCollectDefaultsBodyLimit(t *testing.T) {
	if got := NewCollect(nil, 0).maxBody; got != DefaultMaxBodyBytes {
		t.Fatalf("maxBody = %d, want %d", got, DefaultMaxBodyBytes)
	}
	if got := NewCollect(nil, -1).maxBody; got != DefaultMaxBodyBytes {
		t.Fatalf("maxBody = %d, want %d", got, DefaultMaxBodyBytes)
	}
	if got := NewCollect(nil, 100).maxBody; got != 100 {
		t.Fatalf("maxBody = %d, want 100", got)
	}
}

package admin

import (
	"slices"
	"testing"
)

func TestIPPrefixes(t *testing.T) {
	got, err := ipPrefixes([]string{" 203.0.113.9/24 ", "", "198.51.100.7", "::ffff:198.51.100.7", "2001:db8::1/64"})
	want := []string{"203.0.113.0/24", "198.51.100.7/32", "2001:db8::/64"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%v %v, want %v", got, err, want)
	}
	if got, err := ipPrefixes(nil); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("빈 목록: %#v %v", got, err)
	}
	for _, bad := range []string{"203.0.113.0/33", "example.com", "fe80::1%en0", "::ffff:203.0.113.0/120"} {
		if _, err := ipPrefixes([]string{bad}); err == nil {
			t.Errorf("%q 를 받았다", bad)
		}
	}
}

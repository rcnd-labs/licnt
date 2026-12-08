package handlers

import "testing"

func TestCSVText(t *testing.T) {
	for in, want := range map[string]string{
		"/posts/a": "/posts/a", "": "", "download": "download",
		"=1+1": "'=1+1", "+x": "'+x", "-x": "'-x", "@SUM(A1)": "'@SUM(A1)", "＝1": "'＝1",
	} {
		if got := csvText(in); got != want {
			t.Errorf("csvText(%q) = %q, want %q", in, got, want)
		}
	}
}

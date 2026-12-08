package server

import (
	"context"
	"net/http"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
)

type fakeTokens map[string]string

func (f fakeTokens) TokenSite(_ context.Context, raw string) (string, error) {
	if site, ok := f[raw]; ok {
		return site, nil
	}
	return "", model.NewError(model.CodeUnauthorized, "invalid token", nil)
}

func TestTokenAccess(t *testing.T) {
	e := echo.New()
	ok := func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) }
	e.GET("/v1/sites/:siteId", ok, sessionOrToken(nil, fakeTokens{"licnt_good": "a"}))
	e.GET("/v1/admin/sites", ok, requireSession(nil))

	for _, tc := range []struct {
		path, auth string
		want       int
	}{
		{"/v1/sites/a", "Bearer licnt_good", http.StatusNoContent},
		{"/v1/sites/a", "bearer licnt_good", http.StatusNoContent},
		{"/v1/sites/b", "Bearer licnt_good", http.StatusForbidden},
		{"/v1/sites/a", "Bearer licnt_bad", http.StatusUnauthorized},
		{"/v1/sites/a", "Basic licnt_good", http.StatusUnauthorized},
		{"/v1/sites/a", "", http.StatusUnauthorized},
		{"/v1/admin/sites", "Bearer licnt_good", http.StatusForbidden},
		{"/v1/admin/sites", "", http.StatusUnauthorized},
	} {
		if rec := serve(e, http.MethodGet, tc.path, "", "Authorization", tc.auth); rec.Code != tc.want {
			t.Errorf("%s %q: %d, want %d", tc.path, tc.auth, rec.Code, tc.want)
		}
	}
}

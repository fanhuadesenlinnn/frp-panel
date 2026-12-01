package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/gin-gonic/gin"
)

func newTestEntranceRouter(entrance string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	appInst := app.NewApp()
	cfg := conf.Config{}
	cfg.App.GlobalSecret = "test-strong-secret-123456"
	cfg.App.CookieAge = 3600
	cfg.App.SecurityEntrance = entrance
	cfg.App.SecurityEntranceCookieName = "frp-panel-entrance"
	cfg.Master.APIHost = "example.com"
	cfg.Master.APIPort = 9000
	appInst.SetConfig(cfg)

	r := gin.New()
	r.Use(SecurityEntrance(appInst))
	okHandler := func(c *gin.Context) { c.String(http.StatusOK, "ok") }
	r.GET("/", okHandler)
	r.GET("/login", okHandler)
	r.GET("/wsgrpc", okHandler)
	r.POST("/auth", okHandler)
	r.POST("/api/v1/auth/cert", okHandler)
	r.POST("/api/v1/auth/login", okHandler)
	r.POST("/api/v1/auth/register", okHandler)
	r.POST("/api/v1/client/init", okHandler)
	r.POST("/api/v1/client/get", okHandler)
	return r
}

func TestSecurityEntranceDisabled(t *testing.T) {
	r := newTestEntranceRouter("")
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 when entrance disabled, got %d", w.Code)
	}
}

func TestSecurityEntranceBlocksAndUnlocks(t *testing.T) {
	r := newTestEntranceRouter("secret-gate-99")

	// Direct WebUI and auth routes must return 404 without entrance cookie.
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/"},
		{http.MethodGet, "/login"},
		{http.MethodPost, "/api/v1/auth/login"},
		{http.MethodPost, "/api/v1/auth/register"},
		{http.MethodPost, "/api/v1/client/init"},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s %s: expected 404 without entrance cookie, got %d", tc.method, tc.path, w.Code)
		}
	}

	// M2M routes must bypass entrance gate.
	for _, tc := range []struct {
		method string
		path   string
		auth   string
	}{
		{http.MethodGet, "/wsgrpc", ""},
		{http.MethodPost, "/auth", ""},
		{http.MethodPost, "/api/v1/auth/cert", ""},
		{http.MethodPost, "/api/v1/client/init", "Bearer some-join-token"},
		{http.MethodPost, "/api/v1/client/get", "Bearer some-join-token"},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, nil)
		if tc.auth != "" {
			req.Header.Set("Authorization", tc.auth)
		}
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("M2M %s %s: expected 200, got %d", tc.method, tc.path, w.Code)
		}
	}

	// Visiting the secret entrance sets HttpOnly cookie and redirects to /.
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/secret-gate-99", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/" {
		t.Fatalf("expected 302 -> /, got %d -> %q", w.Code, w.Header().Get("Location"))
	}
	cookies := w.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != "frp-panel-entrance" || !cookies[0].HttpOnly || !cookies[0].Secure {
		t.Fatalf("expected HttpOnly Secure entrance cookie, got %+v", cookies)
	}

	// With valid entrance cookie, WebUI and login API succeed.
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req2.AddCookie(cookies[0])
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid entrance cookie, got %d", w2.Code)
	}

	// With tampered entrance cookie, request is rejected with 404.
	w3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/", nil)
	req3.AddCookie(&http.Cookie{Name: "frp-panel-entrance", Value: "forged-value"})
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusNotFound {
		t.Fatalf("expected 404 with forged entrance cookie, got %d", w3.Code)
	}
}

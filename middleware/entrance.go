package middleware

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/gin-gonic/gin"
)

func NormalizeSecurityEntrance(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	trimmed = strings.TrimRight(trimmed, "/")
	if trimmed == "" {
		return ""
	}
	return trimmed
}

func EntranceCookieValue(cfg conf.Config, normalizedEntrance string) string {
	mac := hmac.New(sha256.New, []byte(conf.JWTSecret(cfg)+":security-entrance"))
	mac.Write([]byte(normalizedEntrance))
	return hex.EncodeToString(mac.Sum(nil))
}

func isHTTPSRequest(c *gin.Context, cfg conf.Config) bool {
	if cfg.App.CookieSecure || c.Request.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")), "https")
}

func hasBearerAuthHeader(c *gin.Context) bool {
	auth := strings.TrimSpace(c.GetHeader(defs.AuthorizationKey))
	if auth == "" {
		return false
	}
	token := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	return token != "" && token != "null" && token != "undefined"
}

func isM2MRoute(c *gin.Context) bool {
	path := c.Request.URL.Path
	method := c.Request.Method

	switch {
	case method == http.MethodGet && path == "/wsgrpc":
		return true
	case method == http.MethodPost && path == "/api/v1/auth/cert":
		return true
	case method == http.MethodPost && path == "/auth":
		return true
	case method == http.MethodPost && (path == "/api/v1/client/init" || path == "/api/v1/client/get") && hasBearerAuthHeader(c):
		return true
	default:
		return false
	}
}

// SecurityEntrance enforces an optional secret URL entrance path for WebUI and admin APIs
// while keeping machine-to-machine (M2M) RPC/bootstrap routes reachable for frp-panel nodes.
func SecurityEntrance(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := appInstance.GetConfig()
		entrance := NormalizeSecurityEntrance(cfg.App.SecurityEntrance)
		if entrance == "" {
			c.Next()
			return
		}

		if isM2MRoute(c) {
			c.Next()
			return
		}

		cookieName := cfg.App.SecurityEntranceCookieName
		if cookieName == "" {
			cookieName = "frp-panel-entrance"
		}
		expectedCookie := EntranceCookieValue(cfg, entrance)

		reqPath := strings.TrimRight(c.Request.URL.Path, "/")
		if (c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead) &&
			subtle.ConstantTimeCompare([]byte(reqPath), []byte(entrance)) == 1 {
			c.SetSameSite(http.SameSiteLaxMode)
			c.SetCookie(
				cookieName,
				expectedCookie,
				cfg.App.CookieAge,
				"/",
				cfg.App.CookieDomain,
				isHTTPSRequest(c, cfg),
				true,
			)
			c.Redirect(http.StatusFound, "/")
			c.Abort()
			return
		}

		if cookieVal, err := c.Cookie(cookieName); err == nil &&
			subtle.ConstantTimeCompare([]byte(cookieVal), []byte(expectedCookie)) == 1 {
			c.Next()
			return
		}

		c.AbortWithStatus(http.StatusNotFound)
	}
}

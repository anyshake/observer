package auth_jwt

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/anyshake/observer/config"
	"github.com/anyshake/observer/internal/testsupport"
	"github.com/anyshake/observer/pkg/timesource"
	"github.com/gin-gonic/gin"
)

func TestJWTLifetime(t *testing.T) {
	ctx := t.Context()
	_, handler := testsupport.OpenDAO(t)
	id, err := handler.SysUserCreate(ctx, "guest", "GoodPass1!", false)
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(timesource.New(time.Now), handler)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	m.TimeFunc = func() time.Time { return now }
	router := gin.New()
	router.POST("/login", func(c *gin.Context) { c.Set(UserIdKey, id); m.LoginHandler(c) })
	router.POST("/refresh", m.RefreshHandler)
	issue := func(previous string, ttl time.Duration) string {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/login", nil)
		if previous != "" {
			req.URL.Path = "/refresh"
			req.Header.Set("Authorization", "Bearer "+previous)
		}
		router.ServeHTTP(w, req)
		var body struct{ Data token }
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Data.LifeTime != ttl.Milliseconds() {
			t.Fatalf("unexpected lifetime %d, want %v: %v", body.Data.LifeTime, ttl, err)
		}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		c.Request.Header.Set("Authorization", "Bearer "+body.Data.Token)
		claims, err := m.GetClaimsFromJWT(c)
		if err != nil {
			t.Fatal(err)
		}
		if expiry := claims["exp"]; expiry != float64(now.Add(ttl).Unix()) {
			t.Fatalf("unexpected expiry %v", expiry)
		}
		return body.Data.Token
	}
	issue("", 24*time.Hour)
	for _, invalid := range []any{0.0, 169.0, 1.5, "bad"} {
		if config.JWTLifetimeHours.Set(ctx, handler, invalid) == nil {
			t.Fatalf("accepted %v", invalid)
		}
	}
	if err := config.JWTLifetimeHours.Set(ctx, handler, json.Number("1")); err != nil {
		t.Fatal(err)
	}
	short := issue("", time.Hour)
	if err := config.JWTLifetimeHours.Set(ctx, handler, 168.0); err != nil {
		t.Fatal(err)
	}
	long := issue(short, 168*time.Hour)
	now = now.Add(25 * time.Hour)
	issue(long, 168*time.Hour)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/refresh", nil)
	req.Header.Set("Authorization", "Bearer "+short)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatal("expired short token was refreshed")
	}
}

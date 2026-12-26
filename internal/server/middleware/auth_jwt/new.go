package auth_jwt

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/anyshake/observer/config"
	"github.com/anyshake/observer/internal/dao/action"
	"github.com/anyshake/observer/internal/dao/model"
	"github.com/anyshake/observer/internal/server/response"
	"github.com/anyshake/observer/pkg/timesource"
	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
)

const maxUserCacheEntries = 1024

type userCacheEntry struct {
	isAdmin   bool
	expiresAt time.Time
}

type userRoleCache struct {
	mu      sync.RWMutex
	now     func() time.Time
	entries map[string]userCacheEntry
}

func newUserRoleCache(now func() time.Time) *userRoleCache {
	if now == nil {
		now = time.Now
	}
	return &userRoleCache{
		now:     now,
		entries: make(map[string]userCacheEntry),
	}
}

func (c *userRoleCache) Get(userID string) (bool, bool) {
	now := c.now()
	c.mu.RLock()
	entry, ok := c.entries[userID]
	c.mu.RUnlock()
	if !ok {
		return false, false
	}
	if !now.Before(entry.expiresAt) {
		c.Delete(userID)
		return false, false
	}
	return entry.isAdmin, true
}

func (c *userRoleCache) Set(userID string, isAdmin bool, ttl time.Duration) {
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= maxUserCacheEntries {
		for k, v := range c.entries {
			if !now.Before(v.expiresAt) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= maxUserCacheEntries {
			clear(c.entries)
		}
	}
	c.entries[userID] = userCacheEntry{
		isAdmin:   isAdmin,
		expiresAt: now.Add(ttl),
	}
}

func (c *userRoleCache) Delete(userID string) {
	c.mu.Lock()
	delete(c.entries, userID)
	c.mu.Unlock()
}

type Middleware struct {
	*jwt.GinJWTMiddleware
	handler *action.Handler
}

// Keep the signing key shared, but snapshot the lifetime for this issuance only.
func (m *Middleware) issuer(c *gin.Context, message string) *jwt.GinJWTMiddleware {
	ttl := time.Duration(config.JWTLifetimeHours.Value(c.Request.Context(), m.handler)) * time.Hour
	issuer := *m.GinJWTMiddleware
	issuer.TimeoutFunc = func(any) time.Duration { return ttl }
	respond := func(c *gin.Context, code int, tokenStr string, _ time.Time) {
		response.Data(c, code, message, token{Token: tokenStr, LifeTime: ttl.Milliseconds()})
	}
	issuer.LoginResponse = respond
	issuer.RefreshResponse = respond
	return &issuer
}

func (m *Middleware) LoginHandler(c *gin.Context) {
	m.issuer(c, "login succeed and token has been created").LoginHandler(c)
}

func (m *Middleware) RefreshHandler(c *gin.Context) {
	// gin-jwt's MaxRefresh alone would allow expired short-lived tokens to refresh.
	m.MiddlewareFunc()(c)
	if !c.IsAborted() {
		m.issuer(c, "token has been refreshed").RefreshHandler(c)
	}
}

func New(timeSource *timesource.Source, actionHandler *action.Handler) (*Middleware, error) {
	userCache := newUserRoleCache(timeSource.Now)

	secret, err := createJwtSecret()
	if err != nil {
		return nil, fmt.Errorf("failed to create JWT secret: %w", err)
	}

	authMiddleware, err := jwt.New(&jwt.GinJWTMiddleware{
		Authorizator: func(data any, c *gin.Context) bool {
			userId, ok := data.(string)
			if !ok || userId == "" {
				return false
			}

			if isAdmin, ok := userCache.Get(userId); ok {
				c.Set(IsAdminKey, isAdmin)
				return true
			}

			userModel, err := actionHandler.SysUserGetByUserId(c.Request.Context(), userId)
			if err != nil {
				return false
			}

			isAdmin := userModel.IsAdmin == model.ADMIN
			cacheTTL := time.Minute
			if !isAdmin {
				cacheTTL = 10 * time.Minute
			}
			userCache.Set(userId, isAdmin, cacheTTL)

			c.Set(IsAdminKey, isAdmin)
			return true
		},
		Unauthorized: func(c *gin.Context, code int, message string) {
			baseMessage := "access denied due to invalid authorization token"
			response.Error(c, http.StatusUnauthorized, fmt.Sprintf("%s: %s", baseMessage, message))
		},
		Authenticator: func(c *gin.Context) (any, error) {
			userId, ok := c.MustGet(UserIdKey).(string)
			if !ok {
				return nil, jwt.ErrInvalidAuthHeader
			}
			return map[string]any{UserIdKey: userId}, nil
		},
		PayloadFunc: func(data any) jwt.MapClaims {
			val, ok := data.(map[string]any)
			if !ok {
				return nil
			}
			return jwt.MapClaims{UserIdKey: val[UserIdKey]}
		},
		Key:         secret,
		IdentityKey: UserIdKey,
		Realm:       "anyshake-observer",
		MaxRefresh:  7 * 24 * time.Hour,
		TimeFunc:    timeSource.Now,
		TokenLookup: "header: Authorization",
	})
	if err != nil {
		return nil, err
	}

	err = authMiddleware.MiddlewareInit()
	if err != nil {
		return nil, err
	}

	return &Middleware{authMiddleware, actionHandler}, nil
}

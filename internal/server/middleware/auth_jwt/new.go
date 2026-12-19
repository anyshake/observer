package auth_jwt

import (
	"fmt"
	"net/http"
	"time"

	"github.com/anyshake/observer/config"
	"github.com/anyshake/observer/internal/dao/action"
	"github.com/anyshake/observer/internal/dao/model"
	"github.com/anyshake/observer/internal/server/response"
	"github.com/anyshake/observer/pkg/timesource"
	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/dgraph-io/ristretto"
	"github.com/gin-gonic/gin"
)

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
	userCache, err := ristretto.NewCache(&ristretto.Config{
		NumCounters: 1e6,
		MaxCost:     1 << 26,
		BufferItems: 64,
	})
	if err != nil {
		return nil, err
	}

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

			if v, ok := userCache.Get(userId); ok {
				if ua, ok := v.(*cache); ok {
					c.Set(IsAdminKey, ua.IsAdmin)
					return true
				}
				userCache.Del(userId)
			}

			userModel, err := actionHandler.SysUserGetByUserId(c.Request.Context(), userId)
			if err != nil {
				return false
			}

			ua := &cache{IsAdmin: userModel.IsAdmin == model.ADMIN}

			cacheTTL := time.Minute
			if userModel.IsAdmin != model.ADMIN {
				cacheTTL = 10 * time.Minute
			}
			userCache.SetWithTTL(userId, ua, 1, cacheTTL)

			c.Set(IsAdminKey, ua.IsAdmin)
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

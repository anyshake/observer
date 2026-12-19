package server

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/anyshake/observer/internal/server/middleware/auth_jwt"
	"github.com/anyshake/observer/internal/server/middleware/date_header"
	"github.com/anyshake/observer/internal/server/middleware/httplog"
	"github.com/anyshake/observer/internal/server/middleware/recovery"
	"github.com/anyshake/observer/internal/server/response"
	"github.com/anyshake/observer/internal/server/router/auth"
	"github.com/anyshake/observer/internal/server/router/export"
	"github.com/anyshake/observer/internal/server/router/fdsnws"
	"github.com/anyshake/observer/internal/server/router/files"
	graph_resolver "github.com/anyshake/observer/internal/server/router/graph"
	"github.com/anyshake/observer/internal/server/router/notifications"
	"github.com/anyshake/observer/internal/server/router/socket"
	"github.com/anyshake/observer/internal/server/router/tiles"
	"github.com/anyshake/observer/web"
	"github.com/gin-contrib/cors"
	gzipHandler "github.com/gin-contrib/gzip"
	"github.com/gin-contrib/static"
	"github.com/gin-gonic/contrib/secure"
	"github.com/gin-gonic/gin"
)

func (s *HttpServer) Setup(listen string) error {
	s.engine = gin.New()

	s.engine.Use(date_header.New(s.resolver.TimeSource))
	s.engine.Use(recovery.New(s.log))
	s.engine.Use(httplog.New(s.log))
	s.engine.Use(gzipHandler.Gzip(
		gzip.BestCompression,
		gzipHandler.WithExcludedPaths([]string{
			"/api/notifications",
			"/api/tiles", // Map tiles are already compressed
		}),
	))
	s.engine.Use(secure.Secure(secure.Options{
		FrameDeny:             true,
		BrowserXssFilter:      true,
		ContentTypeNosniff:    true,
		ContentSecurityPolicy: "default-src 'self'; connect-src 'self' https://anyshake.org; style-src 'self' https://cdn.jsdelivr.net 'unsafe-inline'; script-src 'self' https://cdn.jsdelivr.net 'unsafe-inline' 'wasm-unsafe-eval'; font-src 'self' data:; img-src 'self' data: blob:;worker-src 'self' blob:;",
	}))
	if s.cors {
		s.engine.Use(cors.New(cors.Config{
			MaxAge:        time.Hour,
			AllowOrigins:  []string{"*"},
			ExposeHeaders: []string{"Content-Length", "Content-Disposition"},
			AllowMethods:  []string{"GET", "POST", "PATCH"},
			AllowHeaders:  []string{"Content-Type", "Authorization"},
		}))
	}

	s.engine.NoRoute(func(ctx *gin.Context) {
		uri := ctx.Request.RequestURI
		msg := fmt.Sprintf("resource not found on %s", uri)
		response.Error(ctx, http.StatusNotFound, msg)
	})

	if err := fdsnws.Setup(s.engine, s.resolver.ActionHandler, s.resolver.HardwareDev, s.resolver.TimeSource.Now); err != nil {
		return fmt.Errorf("failed to setup FDSN router: %w", err)
	}

	jwtHandler, err := auth_jwt.New(s.resolver.TimeSource, s.resolver.ActionHandler, authTimeout)
	if err != nil {
		return fmt.Errorf("failed to create JWT handler: %w", err)
	}
	jwtMiddlewareFn := jwtHandler.MiddlewareFunc()

	api := s.engine.Group("/api")
	auth.Setup(api, s.resolver.ActionHandler, jwtMiddlewareFn, jwtHandler.LoginHandler, jwtHandler.RefreshHandler, s.shutdownCtx)
	export.Setup(api, s.resolver.ActionHandler, s.resolver.HardwareDev, jwtMiddlewareFn)
	notifications.Setup(api, s.notificationHub, jwtMiddlewareFn, s.shutdownCtx)
	s.closeSocket = socket.Setup(api, s.resolver.TimeSource, s.resolver.HardwareDev, jwtMiddlewareFn, s.shutdownCtx)
	if err := files.Setup(api, s.resolver.ServiceMap, jwtMiddlewareFn); err != nil {
		return fmt.Errorf("failed to setup files router: %w", err)
	}
	tiles.Setup(api, s.resolver.CurrentVersion.String(), jwtMiddlewareFn)

	graphql := graph_resolver.NewHandler(s.resolver)
	graphql.SetRecoverFunc(func(ctx context.Context, err any) (userMessage error) {
		s.log.Errorf("recovered from panic in GraphQL: %v\n%s", err, debug.Stack())
		return errors.New("fatal error occurred")
	})

	api.POST("/graphql", jwtMiddlewareFn, func(ctx *gin.Context) {
		if ctx.Request.ContentLength > graph_resolver.MaxRequestBytes {
			response.Error(ctx, http.StatusRequestEntityTooLarge, "request body is too large")
			return
		}
		ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, graph_resolver.MaxRequestBytes)
		requestCtx, cancel := context.WithTimeout(ctx.Request.Context(), graph_resolver.RequestTimeout)
		defer cancel()
		ctxWithUserStatus := context.WithValue(requestCtx, graph_resolver.ContextKey("user_status"), map[string]any{
			auth_jwt.IsAdminKey: ctx.GetBool(auth_jwt.IsAdminKey),
			auth_jwt.UserIdKey:  ctx.GetString(auth_jwt.UserIdKey),
		})
		ctx.Request = ctx.Request.WithContext(ctxWithUserStatus)
		graphql.ServeHTTP(ctx.Writer, ctx.Request)
	})
	if s.debug {
		api.GET("/graphql", func(ctx *gin.Context) {
			writer, request := ctx.Writer, ctx.Request
			playground.Handler("GraphQL API Debug", request.URL.Path).ServeHTTP(writer, request)
		})
	}

	webFs, webPath := web.NewWebDist()
	s.engine.Use(static.Serve("/", static.EmbedFolder(webFs, webPath)))

	s.server.Addr = listen
	s.server.Handler = s.engine.Handler()

	return nil
}

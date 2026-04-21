package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"subscription-server/internal/authn"
	"subscription-server/internal/ctxutil"
	"subscription-server/internal/httperr"
)

func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.Header.Get("X-Request-Id"))
		if id == "" {
			id = uuid.NewString()
		}
		w.Header().Set("X-Request-Id", id)
		ctx := ctxutil.WithRequestID(r.Context(), id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func Recoverer(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					log.Error("panic recovered", "recover", rec)
					httperr.Write(w, http.StatusInternalServerError, ctxutil.RequestID(r.Context()), &httperr.APIError{
						Code:    httperr.InternalError,
						Message: "Внутренняя ошибка сервера",
					})
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

func Timeout(dt time.Duration) func(http.Handler) http.Handler {
	return middleware.Timeout(dt)
}

func RealIP() func(http.Handler) http.Handler {
	return middleware.RealIP
}

func Logger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			log.Info("http",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"dur_ms", time.Since(start).Milliseconds(),
				"request_id", ctxutil.RequestID(r.Context()),
			)
		})
	}
}

type ctxKey int

const claimsKey ctxKey = iota

func WithClaims(ctx context.Context, c authn.Claims) context.Context {
	return context.WithValue(ctx, claimsKey, c)
}

func Claims(ctx context.Context) (authn.Claims, bool) {
	c, ok := ctx.Value(claimsKey).(authn.Claims)
	return c, ok
}

func RequireAccess(secret []byte) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(authn.AccessCookie)
			if err != nil || cookie.Value == "" {
				httperr.Write(w, http.StatusUnauthorized, ctxutil.RequestID(r.Context()), httperr.ErrUnauthorized(""))
				return
			}
			claims, err := authn.ParseAccess(secret, cookie.Value)
			if err != nil {
				httperr.Write(w, http.StatusUnauthorized, ctxutil.RequestID(r.Context()), httperr.ErrUnauthorized("Недействительный токен"))
				return
			}
			next.ServeHTTP(w, r.WithContext(WithClaims(r.Context(), claims)))
		})
	}
}

func RequireRoles(allowed ...string) func(http.Handler) http.Handler {
	allow := make(map[string]struct{}, len(allowed))
	for _, a := range allowed {
		allow[a] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, ok := Claims(r.Context())
			if !ok {
				httperr.Write(w, http.StatusUnauthorized, ctxutil.RequestID(r.Context()), httperr.ErrUnauthorized(""))
				return
			}
			if !hasAnyRole(c.Roles, allow) {
				httperr.Write(w, http.StatusForbidden, ctxutil.RequestID(r.Context()), httperr.ErrForbidden(""))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func hasAnyRole(roles []string, allow map[string]struct{}) bool {
	for _, r := range roles {
		if _, ok := allow[r]; ok {
			return true
		}
		if r == "superadmin" {
			if _, ok := allow["admin"]; ok {
				return true
			}
		}
	}
	return false
}

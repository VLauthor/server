package handlers

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/crypto/bcrypt"

	"subscription-server/internal/authn"
	"subscription-server/internal/config"
	"subscription-server/internal/conv"
	"subscription-server/internal/ctxutil"
	"subscription-server/internal/db"
	"subscription-server/internal/httperr"
	"subscription-server/internal/middleware"
)

type loginBody struct {
	Email            string `json:"email"`
	Password         string `json:"password"`
	OrganizationSlug string `json:"organizationSlug"`
}

func (h *Handlers) Login(w http.ResponseWriter, r *http.Request) {
	reqID := ctxutil.RequestID(r.Context())
	ip := clientIP(r).String()
	if !h.lim.allow(ip) {
		httperr.Write(w, http.StatusTooManyRequests, reqID, httperr.Validation("Слишком много попыток входа", httperr.FieldError{Field: "email", Message: "Повторите позже"}))
		return
	}
	var body loginBody
	if err := decodeJSON(r, &body); err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректное тело запроса"))
		return
	}
	if body.Email == "" || body.Password == "" {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("email и password обязательны"))
		return
	}
	ctx := r.Context()
	var row db.GetUserForLoginBySlugRow
	var err error
	if body.OrganizationSlug != "" {
		row, err = h.q.GetUserForLoginBySlug(ctx, db.GetUserForLoginBySlugParams{
			Column1: body.Email,
			Slug:    body.OrganizationSlug,
		})
	} else {
		r2, err2 := h.q.GetUserForLoginFirstOrg(ctx, body.Email)
		if err2 != nil {
			httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized("Неверные учётные данные"))
			return
		}
		row = db.GetUserForLoginBySlugRow{
			ID:                 r2.ID,
			OrganizationID:     r2.OrganizationID,
			Email:              r2.Email,
			PasswordHash:       r2.PasswordHash,
			FullName:           r2.FullName,
			IsActive:           r2.IsActive,
			DepartmentID:       r2.DepartmentID,
			Locale:             r2.Locale,
			Timezone:           r2.Timezone,
			OrganizationSlug:   r2.OrganizationSlug,
			OrganizationName:   r2.OrganizationName,
		}
	}
	if err != nil || !row.ID.Valid {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized("Неверные учётные данные"))
		return
	}
	if !row.IsActive {
		httperr.Write(w, http.StatusForbidden, reqID, httperr.ErrForbidden("Пользователь деактивирован"))
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(row.PasswordHash), []byte(body.Password)) != nil {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized("Неверные учётные данные"))
		return
	}
	userID, _ := conv.UUID(row.ID)
	orgID, _ := conv.UUID(row.OrganizationID)
	rr, err := h.q.ListRolesByUserID(ctx, row.ID)
	if err != nil {
		h.log.Error("roles", "err", err)
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	roleCodes := make([]string, 0, len(rr))
	for _, x := range rr {
		roleCodes = append(roleCodes, x.Code)
	}
	rawRefresh := make([]byte, 32)
	if _, err := rand.Read(rawRefresh); err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	refreshHex := hex.EncodeToString(rawRefresh)
	refreshHash := refreshTokenHash(refreshHex)
	sess, err := h.q.CreateSession(ctx, db.CreateSessionParams{
		UserID:           row.ID,
		RefreshTokenHash: refreshHash,
		ExpiresAt:        pgtype.Timestamptz{Time: time.Now().Add(h.cfg.RefreshTTL), Valid: true},
	})
	if err != nil {
		h.log.Error("session", "err", err)
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	sid, _ := conv.UUID(sess.ID)
	var deptPtr *uuid.UUID
	if d, ok := conv.UUID(row.DepartmentID); ok {
		deptPtr = &d
	}
	access, err := authn.IssueAccess(h.secret, userID, orgID, sid, deptPtr, roleCodes, h.cfg.AccessTTL)
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	_ = h.q.UpdateUserLastLogin(ctx, row.ID)
	ua := r.UserAgent()
	_ = h.q.InsertAuditLog(ctx, db.InsertAuditLogParams{
		OrganizationID: row.OrganizationID,
		ActorUserID:    row.ID,
		Action:         "auth.login",
		EntityType:     "session",
		EntityID:       sess.ID,
		Diff:           nil,
		Column7:        clientIP(r),
		UserAgent:      &ua,
	})
	setAuthCookies(w, h.cfg, access, refreshHex)
	writeJSON(w, http.StatusOK, buildLoginResponse(row, rr))
}

func refreshTokenHash(refreshHex string) string {
	sum := sha256.Sum256([]byte(refreshHex))
	return hex.EncodeToString(sum[:])
}

func setAuthCookies(w http.ResponseWriter, cfg config.Config, access, refreshHex string) {
	http.SetCookie(w, &http.Cookie{
		Name:     authn.AccessCookie,
		Value:    access,
		Path:     "/",
		HttpOnly: true,
		Secure:   cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(cfg.AccessTTL.Seconds()),
	})
	http.SetCookie(w, &http.Cookie{
		Name:     authn.RefreshCookie,
		Value:    refreshHex,
		Path:     "/api/v1/auth",
		HttpOnly: true,
		Secure:   cfg.CookieSecure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(cfg.RefreshTTL.Seconds()),
	})
}

func clearAuthCookies(w http.ResponseWriter, cfg config.Config) {
	http.SetCookie(w, &http.Cookie{
		Name:     authn.AccessCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   cfg.CookieSecure,
		MaxAge:   -1,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     authn.RefreshCookie,
		Value:    "",
		Path:     "/api/v1/auth",
		HttpOnly: true,
		Secure:   cfg.CookieSecure,
		MaxAge:   -1,
	})
}

type roleDTO struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type deptDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type loginResponseBody struct {
	User struct {
		ID             string    `json:"id"`
		Email          string    `json:"email"`
		FullName       string    `json:"fullName"`
		OrganizationID string    `json:"organizationId"`
		Roles          []roleDTO `json:"roles"`
		Department     *deptDTO  `json:"department"`
	} `json:"user"`
}

func buildLoginResponse(row db.GetUserForLoginBySlugRow, roles []db.ListRolesByUserIDRow) loginResponseBody {
	var out loginResponseBody
	uid, _ := conv.UUID(row.ID)
	out.User.ID = uid.String()
	out.User.Email = row.Email
	out.User.FullName = row.FullName
	oid, _ := conv.UUID(row.OrganizationID)
	out.User.OrganizationID = oid.String()
	if d, ok := conv.UUID(row.DepartmentID); ok {
		out.User.Department = &deptDTO{ID: d.String(), Name: ""}
	}
	for _, rr := range roles {
		out.User.Roles = append(out.User.Roles, roleDTO{Code: rr.Code, Name: rr.Name})
	}
	return out
}

func (h *Handlers) Refresh(w http.ResponseWriter, r *http.Request) {
	reqID := ctxutil.RequestID(r.Context())
	cookie, err := r.Cookie(authn.RefreshCookie)
	if err != nil || cookie.Value == "" {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	ctx := r.Context()
	hash := refreshTokenHash(cookie.Value)
	sess, err := h.q.GetSessionByRefreshHash(ctx, hash)
	if err != nil {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	user, err := h.q.GetUserByID(ctx, sess.UserID)
	if err != nil {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	if !user.IsActive || user.DeletedAt.Valid {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	userID, _ := conv.UUID(user.ID)
	orgID, _ := conv.UUID(user.OrganizationID)
	rr, err := h.q.ListRolesByUserID(ctx, user.ID)
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	roleCodes := make([]string, 0, len(rr))
	for _, x := range rr {
		roleCodes = append(roleCodes, x.Code)
	}
	_ = h.q.RevokeSession(ctx, sess.ID)
	rawRefresh := make([]byte, 32)
	if _, err := rand.Read(rawRefresh); err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	refreshHex := hex.EncodeToString(rawRefresh)
	newSess, err := h.q.CreateSession(ctx, db.CreateSessionParams{
		UserID:           user.ID,
		RefreshTokenHash: refreshTokenHash(refreshHex),
		ExpiresAt:        pgtype.Timestamptz{Time: time.Now().Add(h.cfg.RefreshTTL), Valid: true},
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	sid, _ := conv.UUID(newSess.ID)
	var deptPtr *uuid.UUID
	if d, ok := conv.UUID(user.DepartmentID); ok {
		deptPtr = &d
	}
	access, err := authn.IssueAccess(h.secret, userID, orgID, sid, deptPtr, roleCodes, h.cfg.AccessTTL)
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	setAuthCookies(w, h.cfg, access, refreshHex)
	row := db.GetUserForLoginBySlugRow{
		ID:             user.ID,
		OrganizationID: user.OrganizationID,
		Email:          user.Email,
		FullName:       user.FullName,
		DepartmentID:   user.DepartmentID,
	}
	writeJSON(w, http.StatusOK, buildLoginResponse(row, rr))
}

func (h *Handlers) Logout(w http.ResponseWriter, r *http.Request) {
	if c, ok := middleware.Claims(r.Context()); ok {
		if sid, err := c.SessionUUID(); err == nil {
			_ = h.q.RevokeSession(r.Context(), conv.PgUUID(sid))
		}
	} else if cookie, err := r.Cookie(authn.RefreshCookie); err == nil && cookie.Value != "" {
		if sess, err := h.q.GetSessionByRefreshHash(r.Context(), refreshTokenHash(cookie.Value)); err == nil {
			_ = h.q.RevokeSession(r.Context(), sess.ID)
		}
	}
	clearAuthCookies(w, h.cfg)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	_ = decodeJSON(r, &struct{}{})
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true})
}

func auditDiff(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

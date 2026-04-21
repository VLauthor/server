package handlers

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/crypto/bcrypt"

	"subscription-server/internal/conv"
	"subscription-server/internal/ctxutil"
	"subscription-server/internal/db"
	"subscription-server/internal/httperr"
	"subscription-server/internal/middleware"
)

type createPasswordSupportRequestBody struct {
	Email            string `json:"email"`
	OrganizationSlug string `json:"organizationSlug"`
	Message          string `json:"message"`
}

func (h *Handlers) CreatePasswordSupportRequestPublic(w http.ResponseWriter, r *http.Request) {
	reqID := ctxutil.RequestID(r.Context())
	var body createPasswordSupportRequestBody
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Email) == "" {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("email обязателен"))
		return
	}
	ctx := r.Context()
	email := strings.TrimSpace(body.Email)
	slug := strings.TrimSpace(body.OrganizationSlug)
	var user db.GetUserForLoginFirstOrgRow
	var err error
	if slug != "" {
		row, e := h.q.GetUserForLoginBySlug(ctx, db.GetUserForLoginBySlugParams{
			Column1: email,
			Slug:    slug,
		})
		if e == nil {
			user = db.GetUserForLoginFirstOrgRow{
				ID:               row.ID,
				OrganizationID:   row.OrganizationID,
				Email:            row.Email,
				PasswordHash:     row.PasswordHash,
				FullName:         row.FullName,
				IsActive:         row.IsActive,
				DepartmentID:     row.DepartmentID,
				Locale:           row.Locale,
				Timezone:         row.Timezone,
				OrganizationSlug: row.OrganizationSlug,
				OrganizationName: row.OrganizationName,
			}
		} else {
			err = e
		}
	} else {
		user, err = h.q.GetUserForLoginFirstOrg(ctx, email)
	}
	if err != nil {
		writeJSON(w, http.StatusAccepted, map[string]any{"ok": true})
		return
	}
	_, _ = h.q.CreatePasswordSupportRequest(ctx, db.CreatePasswordSupportRequestParams{
		OrganizationID: user.OrganizationID,
		UserID:         user.ID,
		RequestedEmail: email,
		Message:        strPtr(strings.TrimSpace(body.Message)),
	})
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true})
}

func (h *Handlers) AdminListPasswordSupportRequests(w http.ResponseWriter, r *http.Request) {
	reqID := ctxutil.RequestID(r.Context())
	c, ok := middleware.Claims(r.Context())
	if !ok || !hasRole(c, "admin", "superadmin") {
		httperr.Write(w, http.StatusForbidden, reqID, httperr.ErrForbidden(""))
		return
	}
	orgID, err := c.OrgUUID()
	if err != nil {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	page, limit, off := parsePageLimit(r, 20)
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	sort := strings.TrimSpace(r.URL.Query().Get("sort"))
	if sort == "" {
		sort = "createdAt"
	}
	order := strings.TrimSpace(r.URL.Query().Get("order"))
	if order != "asc" {
		order = "desc"
	}
	ctx := r.Context()
	oid := conv.PgUUID(orgID)
	total, err := h.q.CountPasswordSupportRequests(ctx, db.CountPasswordSupportRequestsParams{
		OrganizationID: oid,
		Column2:        status,
		Column3:        search,
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	rows, err := h.q.ListPasswordSupportRequests(ctx, db.ListPasswordSupportRequestsParams{
		OrganizationID: oid,
		Column2:        status,
		Column3:        search,
		Column4:        sort,
		Column5:        order,
		Limit:          int32(limit),
		Offset:         int32(off),
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		userID := ""
		if row.UserID.Valid {
			userID = conv.UUIDString(row.UserID)
		}
		out = append(out, map[string]any{
			"id":             conv.UUIDString(row.ID),
			"userId":         userID,
			"userFullName":   derefStr(row.UserFullName),
			"requestedEmail": row.RequestedEmail,
			"message":        derefStr(row.Message),
			"status":         row.Status,
			"createdAt":      row.CreatedAt.Time.UTC().Format(time.RFC3339),
			"updatedAt":      row.UpdatedAt.Time.UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": out,
		"meta": listMeta{Page: page, Limit: limit, Total: total, TotalPages: totalPages(total, limit)},
	})
}

type patchPasswordSupportRequestBody struct {
	Status      string  `json:"status"`
	NewPassword *string `json:"newPassword"`
}

func (h *Handlers) AdminPatchPasswordSupportRequest(w http.ResponseWriter, r *http.Request) {
	reqID := ctxutil.RequestID(r.Context())
	c, ok := middleware.Claims(r.Context())
	if !ok || !hasRole(c, "admin", "superadmin") {
		httperr.Write(w, http.StatusForbidden, reqID, httperr.ErrForbidden(""))
		return
	}
	orgID, err := c.OrgUUID()
	if err != nil {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	actorID, _ := c.UserUUID()
	rid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	var body patchPasswordSupportRequestBody
	if err := decodeJSON(r, &body); err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректное тело"))
		return
	}
	status := strings.TrimSpace(body.Status)
	if status != "new" && status != "completed" && status != "rejected" {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("status: new|completed|rejected"))
		return
	}
	ctx := r.Context()
	row, err := h.q.GetPasswordSupportRequestByID(ctx, db.GetPasswordSupportRequestByIDParams{
		ID:             conv.PgUUID(rid),
		OrganizationID: conv.PgUUID(orgID),
	})
	if err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	if status == "completed" && row.UserID.Valid && body.NewPassword != nil && strings.TrimSpace(*body.NewPassword) != "" {
		if len(*body.NewPassword) < 8 {
			httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Пароль должен содержать минимум 8 символов"))
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(*body.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
			return
		}
		if err := h.q.UpdateUserPasswordAdmin(ctx, db.UpdateUserPasswordAdminParams{
			ID:             row.UserID,
			OrganizationID: conv.PgUUID(orgID),
			PasswordHash:   string(hash),
		}); err != nil {
			httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
			return
		}
	}
	now := pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
	updated, err := h.q.UpdatePasswordSupportRequestStatus(ctx, db.UpdatePasswordSupportRequestStatusParams{
		ID:             conv.PgUUID(rid),
		OrganizationID: conv.PgUUID(orgID),
		Status:         status,
		ProcessedBy:    conv.PgUUID(actorID),
		ProcessedAt:    now,
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":     conv.UUIDString(updated.ID),
		"status": updated.Status,
	})
}

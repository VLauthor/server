package handlers

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"subscription-server/internal/conv"
	"subscription-server/internal/ctxutil"
	"subscription-server/internal/db"
	"subscription-server/internal/httperr"
	"subscription-server/internal/middleware"
)

func (h *Handlers) ListNotifications(w http.ResponseWriter, r *http.Request) {
	reqID := ctxutil.RequestID(r.Context())
	c, ok := middleware.Claims(r.Context())
	if !ok {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	uid, err := c.UserUUID()
	if err != nil {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	page, limit, off := parsePageLimit(r, 20)
	unread := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("unreadOnly")), "true")
	ctx := r.Context()
	total, err := h.q.CountNotifications(ctx, db.CountNotificationsParams{
		UserID: conv.PgUUID(uid),
		Column2: unread,
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	rows, err := h.q.ListNotifications(ctx, db.ListNotificationsParams{
		UserID:  conv.PgUUID(uid),
		Column2: unread,
		Limit:   int32(limit),
		Offset:  int32(off),
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	type item struct {
		ID        string  `json:"id"`
		Kind      string  `json:"kind"`
		Title     string  `json:"title"`
		ReadAt    *string `json:"readAt"`
		CreatedAt string  `json:"createdAt"`
	}
	out := make([]item, 0, len(rows))
	for _, row := range rows {
		var ra *string
		if row.ReadAt.Valid {
			s := row.ReadAt.Time.UTC().Format(time.RFC3339)
			ra = &s
		}
		out = append(out, item{
			ID:        conv.UUIDString(row.ID),
			Kind:      row.Kind,
			Title:     row.Title,
			ReadAt:    ra,
			CreatedAt: row.CreatedAt.Time.UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": out,
		"meta": listMeta{Page: page, Limit: limit, Total: total, TotalPages: totalPages(total, limit)},
	})
}

func (h *Handlers) MarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	reqID := ctxutil.RequestID(r.Context())
	c, ok := middleware.Claims(r.Context())
	if !ok {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	uid, err := c.UserUUID()
	if err != nil {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	nid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	res, err := h.q.MarkNotificationRead(r.Context(), db.MarkNotificationReadParams{
		ID:     conv.PgUUID(nid),
		UserID: conv.PgUUID(uid),
	})
	if err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":     conv.UUIDString(res.ID),
		"readAt": res.ReadAt.Time.UTC().Format(time.RFC3339),
	})
}

package handlers

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"subscription-server/internal/conv"
	"subscription-server/internal/ctxutil"
	"subscription-server/internal/db"
	"subscription-server/internal/httperr"
	"subscription-server/internal/middleware"
)

func (h *Handlers) GetMe(w http.ResponseWriter, r *http.Request) {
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
	row, err := h.q.GetMeProfile(r.Context(), conv.PgUUID(uid))
	if err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	roles, _ := h.q.ListRolesByUserID(r.Context(), conv.PgUUID(uid))
	type orgDTO struct {
		ID              string `json:"id"`
		Name            string `json:"name"`
		Slug            string `json:"slug"`
		DefaultCurrency string `json:"defaultCurrency"`
	}
	out := map[string]any{
		"id":        conv.UUIDString(row.ID),
		"email":     row.Email,
		"fullName":  row.FullName,
		"locale":    row.Locale,
		"timezone":  row.Timezone,
		"roles":     []map[string]string{},
		"organization": orgDTO{
			ID:              conv.UUIDString(row.OrgID),
			Name:            row.OrgName,
			Slug:            row.OrgSlug,
			DefaultCurrency: row.OrgDefaultCurrency,
		},
	}
	rs := make([]map[string]string, 0, len(roles))
	for _, rr := range roles {
		rs = append(rs, map[string]string{"code": rr.Code, "name": rr.Name})
	}
	out["roles"] = rs
	if row.DepartmentID.Valid {
		out["department"] = map[string]string{
			"id":   conv.UUIDString(row.DepartmentID),
			"name": derefStr(row.DepartmentName),
		}
	} else {
		out["department"] = nil
	}
	writeJSON(w, http.StatusOK, out)
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

type patchMeBody struct {
	FullName *string `json:"fullName"`
	Locale   *string `json:"locale"`
	Timezone *string `json:"timezone"`
}

func (h *Handlers) PatchMe(w http.ResponseWriter, r *http.Request) {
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
	var body patchMeBody
	if err := decodeJSON(r, &body); err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректное тело"))
		return
	}
	u, err := h.q.GetUserByID(r.Context(), conv.PgUUID(uid))
	if err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	fn := u.FullName
	if body.FullName != nil {
		fn = *body.FullName
	}
	loc := u.Locale
	if body.Locale != nil {
		loc = *body.Locale
	}
	tz := u.Timezone
	if body.Timezone != nil {
		tz = *body.Timezone
	}
	_, err = h.q.UpdateUserProfile(r.Context(), db.UpdateUserProfileParams{
		ID:       conv.PgUUID(uid),
		FullName: fn,
		Locale:   loc,
		Timezone: tz,
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	h.GetMe(w, r)
}

func (h *Handlers) GetMySubscriptions(w http.ResponseWriter, r *http.Request) {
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
	rows, err := h.q.ListMySubscriptions(r.Context(), conv.PgUUID(uid))
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	type item struct {
		SubscriptionID     string  `json:"subscriptionId"`
		Name               string  `json:"name"`
		Status             string  `json:"status"`
		NextPaymentOn      string  `json:"nextPaymentOn"`
		DaysUntilRenewal   int32   `json:"daysUntilRenewal"`
	}
	list := make([]item, 0, len(rows))
	for _, row := range rows {
		list = append(list, item{
			SubscriptionID:   conv.UUIDString(row.ID),
			Name:               row.Name,
			Status:             row.Status,
			NextPaymentOn:      row.NextPaymentOn.Time.Format("2006-01-02"),
			DaysUntilRenewal:   row.DaysUntilRenewal,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": list})
}

func (h *Handlers) GetNotificationSettings(w http.ResponseWriter, r *http.Request) {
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
	row, err := h.q.GetNotificationSettings(r.Context(), conv.PgUUID(uid))
	if err != nil && errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusOK, map[string]any{
			"reminderDays":  []int32{7, 14, 30},
			"emailEnabled": true,
		})
		return
	}
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	days := row.ReminderDays
	if days == nil {
		days = []int32{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"reminderDays":  days,
		"emailEnabled": row.EmailEnabled,
	})
	_ = reqID
}

type notifSettingsBody struct {
	ReminderDays  []int32 `json:"reminderDays"`
	EmailEnabled  bool    `json:"emailEnabled"`
}

func (h *Handlers) PutNotificationSettings(w http.ResponseWriter, r *http.Request) {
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
	var body notifSettingsBody
	if err := decodeJSON(r, &body); err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректное тело"))
		return
	}
	row, err := h.q.UpsertNotificationSettings(r.Context(), db.UpsertNotificationSettingsParams{
		UserID:        conv.PgUUID(uid),
		ReminderDays:  body.ReminderDays,
		EmailEnabled:  body.EmailEnabled,
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"reminderDays":  row.ReminderDays,
		"emailEnabled": row.EmailEnabled,
	})
	_ = reqID
}

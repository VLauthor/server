package handlers

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"subscription-server/internal/conv"
	"subscription-server/internal/ctxutil"
	"subscription-server/internal/db"
	"subscription-server/internal/httperr"
	"subscription-server/internal/middleware"
)

func (h *Handlers) ListEmployees(w http.ResponseWriter, r *http.Request) {
	reqID := ctxutil.RequestID(r.Context())
	c, ok := middleware.Claims(r.Context())
	if !ok {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	orgID, err := c.OrgUUID()
	if err != nil {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	if !hasRole(c, "admin", "superadmin", "manager") {
		httperr.Write(w, http.StatusForbidden, reqID, httperr.ErrForbidden(""))
		return
	}
	page, limit, off := parsePageLimit(r, 20)
	sort := strings.TrimSpace(r.URL.Query().Get("sort"))
	if sort == "" {
		sort = "name"
	}
	order := strings.TrimSpace(r.URL.Query().Get("order"))
	if order != "desc" {
		order = "asc"
	}
	var dep pgtype.UUID
	if v := strings.TrimSpace(r.URL.Query().Get("departmentId")); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			dep = conv.PgUUID(id)
		}
	}
	if mf, _ := deptFilterForManager(r); mf != nil {
		dep = conv.PgUUID(*mf)
	}
	roleCode := strings.TrimSpace(r.URL.Query().Get("roleCode"))
	ctx := r.Context()
	oid := conv.PgUUID(orgID)
	total, err := h.q.CountEmployees(ctx, db.CountEmployeesParams{
		OrganizationID: oid,
		Column2:        dep,
		Column3:        roleCode,
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	rows, err := h.q.ListEmployees(ctx, db.ListEmployeesParams{
		OrganizationID: oid,
		Column2:        dep,
		Column3:        roleCode,
		Column4:        sort,
		Column5:        order,
		Limit:          int32(limit),
		Offset:         int32(off),
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	type item struct {
		ID                  string `json:"id"`
		FullName            string `json:"fullName"`
		Email               string `json:"email"`
		Department          string `json:"department"`
		Role                string `json:"role"`
		SubscriptionsCount  int64  `json:"subscriptionsCount"`
	}
	out := make([]item, 0, len(rows))
	for _, row := range rows {
		dept := ""
		if row.DepartmentName != nil {
			dept = *row.DepartmentName
		}
		rn := ""
		if s, ok := row.RoleName.(string); ok {
			rn = s
		}
		out = append(out, item{
			ID:                 conv.UUIDString(row.ID),
			FullName:           row.FullName,
			Email:              row.Email,
			Department:         dept,
			Role:               rn,
			SubscriptionsCount: row.SubscriptionsCount,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": out,
		"meta": listMeta{Page: page, Limit: limit, Total: total, TotalPages: totalPages(total, limit)},
	})
}

func (h *Handlers) GetEmployee(w http.ResponseWriter, r *http.Request) {
	reqID := ctxutil.RequestID(r.Context())
	c, ok := middleware.Claims(r.Context())
	if !ok {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	orgID, err := c.OrgUUID()
	if err != nil {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	selfID, _ := c.UserUUID()
	eid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	if !hasRole(c, "admin", "superadmin", "manager") && eid != selfID {
		httperr.Write(w, http.StatusForbidden, reqID, httperr.ErrForbidden(""))
		return
	}
	ctx := r.Context()
	emp, err := h.q.GetEmployeeByID(ctx, db.GetEmployeeByIDParams{
		ID:             conv.PgUUID(eid),
		OrganizationID: conv.PgUUID(orgID),
	})
	if err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	subs, _ := h.q.ListMySubscriptions(ctx, conv.PgUUID(eid))
	type subItem struct {
		SubscriptionID   string `json:"subscriptionId"`
		Name             string `json:"name"`
		Status           string `json:"status"`
		NextPaymentOn    string `json:"nextPaymentOn"`
		DaysUntilRenewal int32  `json:"daysUntilRenewal"`
	}
	ss := make([]subItem, 0, len(subs))
	for _, s := range subs {
		ss = append(ss, subItem{
			SubscriptionID:   conv.UUIDString(s.ID),
			Name:             s.Name,
			Status:           s.Status,
			NextPaymentOn:    s.NextPaymentOn.Time.Format("2006-01-02"),
			DaysUntilRenewal: s.DaysUntilRenewal,
		})
	}
	dept := ""
	if emp.DepartmentName != nil {
		dept = *emp.DepartmentName
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":            conv.UUIDString(emp.ID),
		"fullName":      emp.FullName,
		"email":         emp.Email,
		"department":    dept,
		"subscriptions": map[string]any{"data": ss},
	})
}

package handlers

import (
	"net/http"
	"strings"
	"time"

	"subscription-server/internal/conv"
	"subscription-server/internal/ctxutil"
	"subscription-server/internal/db"
	"subscription-server/internal/httperr"
	"subscription-server/internal/middleware"
)

func (h *Handlers) ReportsSummary(w http.ResponseWriter, r *http.Request) {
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
	from := strings.TrimSpace(r.URL.Query().Get("from"))
	to := strings.TrimSpace(r.URL.Query().Get("to"))
	if from == "" || to == "" {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Укажите from и to в формате YYYY-MM-DD"))
		return
	}
	d1, err1 := time.Parse("2006-01-02", from)
	d2, err2 := time.Parse("2006-01-02", to)
	if err1 != nil || err2 != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректные даты"))
		return
	}
	ctx := r.Context()
	oid := conv.PgUUID(orgID)
	total, err := h.q.ReportTotalSpend(ctx, db.ReportTotalSpendParams{
		OrganizationID: oid,
		Column2:        pgDate(d1),
		Column3:        pgDate(d2),
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	byCat, err := h.q.ReportSpendByCategory(ctx, db.ReportSpendByCategoryParams{
		OrganizationID: oid,
		Column2:        pgDate(d1),
		Column3:        pgDate(d2),
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	byDep, err := h.q.ReportSpendByDepartment(ctx, db.ReportSpendByDepartmentParams{
		OrganizationID: oid,
		Column2:          pgDate(d1),
		Column3:          pgDate(d2),
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	monthly, err := h.q.ReportMonthlyTotals(ctx, db.ReportMonthlyTotalsParams{
		OrganizationID: oid,
		Column2:        pgDate(d1),
		Column3:        pgDate(d2),
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	cur := strings.TrimSpace(r.URL.Query().Get("currency"))
	if cur == "" {
		cur = "RUB"
	}
	type pair struct {
		Name  string  `json:"name"`
		Value float64 `json:"value"`
	}
	cats := make([]pair, 0, len(byCat))
	for _, x := range byCat {
		cats = append(cats, pair{Name: x.Name, Value: decToFloat(x.Value)})
	}
	deps := make([]pair, 0, len(byDep))
	for _, x := range byDep {
		deps = append(deps, pair{Name: x.Name, Value: decToFloat(x.Value)})
	}
	mons := make([]map[string]any, 0, len(monthly))
	for _, x := range monthly {
		mons = append(mons, map[string]any{
			"month": x.Month,
			"value": decToFloat(x.Value),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"totalSpend":   decToFloat(total),
		"currency":     cur,
		"byCategory":   cats,
		"byDepartment": deps,
		"monthly":      mons,
		"unused":       []any{},
	})
}

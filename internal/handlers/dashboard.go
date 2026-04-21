package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"subscription-server/internal/conv"
	"subscription-server/internal/ctxutil"
	"subscription-server/internal/db"
	"subscription-server/internal/httperr"
	"subscription-server/internal/middleware"
)

func (h *Handlers) Dashboard(w http.ResponseWriter, r *http.Request) {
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
	ctx := r.Context()
	oid := conv.PgUUID(orgID)
	total, err := h.q.DashboardActiveSubscriptions(ctx, oid)
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	spend, err := h.q.DashboardMonthlySpend(ctx, oid)
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	cur := "RUB"
	switch v := spend.Currency.(type) {
	case string:
		cur = strings.TrimSpace(v)
	case []byte:
		cur = strings.TrimSpace(string(v))
	}
	exp, err := h.q.DashboardExpiringCounts(ctx, oid)
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	up, err := h.q.DashboardUpcomingRenewals(ctx, db.DashboardUpcomingRenewalsParams{
		OrganizationID: oid,
		Limit:          5,
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	rc, err := h.q.DashboardRecentChanges(ctx, db.DashboardRecentChangesParams{
		OrganizationID: oid,
		Limit:          5,
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	type renewal struct {
		ID       string  `json:"id"`
		Name     string  `json:"name"`
		Date     string  `json:"date"`
		Cost     float64 `json:"cost"`
		Currency string  `json:"currency"`
	}
	urs := make([]renewal, 0, len(up))
	for _, x := range up {
		urs = append(urs, renewal{
			ID:       conv.UUIDString(x.ID),
			Name:     x.Name,
			Date:     x.NextPaymentOn.Time.Format("2006-01-02"),
			Cost:     decToFloat(x.CostAmount),
			Currency: strings.TrimSpace(x.CostCurrency),
		})
	}
	type chg struct {
		ID   string `json:"id"`
		Text string `json:"text"`
		At   string `json:"at"`
	}
	chgs := make([]chg, 0, len(rc))
	for _, x := range rc {
		chgs = append(chgs, chg{
			ID:   fmt.Sprintf("%d", x.ID),
			Text: humanizeAudit(x.TextAction),
			At:   x.CreatedAt.Time.UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"totalSubscriptions": total,
		"monthlySpend":       decToFloat(spend.MonthlySpend),
		"currency":           cur,
		"expiring": []map[string]any{
			{"days": 30, "count": exp.Cnt30},
			{"days": 90, "count": exp.Cnt90},
		},
		"upcomingRenewals": urs,
		"recentChanges":    chgs,
	})
}

func humanizeAudit(action string) string {
	switch action {
	case "subscription.create":
		return "Создана подписка"
	case "subscription.update":
		return "Подписка обновлена"
	case "subscription.delete":
		return "Подписка удалена"
	case "assignment.create":
		return "Назначение подписки"
	case "assignment.revoke":
		return "Отзыв назначения"
	default:
		return action
	}
}

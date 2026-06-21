package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"subscription-server/internal/conv"
	"subscription-server/internal/ctxutil"
	"subscription-server/internal/db"
	"subscription-server/internal/httperr"
	"subscription-server/internal/middleware"
)

func subscriptionDeptFilter(r *http.Request) (*uuid.UUID, error) {
	c, ok := middleware.Claims(r.Context())
	if !ok {
		return nil, nil
	}
	if hasRole(c, "admin", "superadmin") {
		return nil, nil
	}
	if hasRole(c, "manager") {
		if d, ok := c.DeptUUID(); ok {
			return &d, nil
		}
	}
	return nil, nil
}

func (h *Handlers) ListSubscriptions(w http.ResponseWriter, r *http.Request) {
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
	if !hasRole(c, "admin", "superadmin", "manager", "employee") {
		httperr.Write(w, http.StatusForbidden, reqID, httperr.ErrForbidden(""))
		return
	}
	page, limit, off := parsePageLimit(r, 20)
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status == "" {
		status = "all"
	}
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	sort := strings.TrimSpace(r.URL.Query().Get("sort"))
	if sort == "" {
		sort = "name"
	}
	order := strings.TrimSpace(r.URL.Query().Get("order"))
	if order != "desc" {
		order = "asc"
	}
	var catID, depID pgtype.UUID
	if v := strings.TrimSpace(r.URL.Query().Get("categoryId")); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			catID = conv.PgUUID(id)
		}
	}
	if v := strings.TrimSpace(r.URL.Query().Get("departmentId")); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			depID = conv.PgUUID(id)
		}
	}
	if mf, _ := subscriptionDeptFilter(r); mf != nil {
		depID = conv.PgUUID(*mf)
	}
	ctx := r.Context()
	oid := conv.PgUUID(orgID)
	countArg := db.CountSubscriptionsParams{
		OrganizationID: oid,
		Column2:        status,
		Column3:        search,
		Column4:        catID,
		Column5:        depID,
	}
	total, err := h.q.CountSubscriptions(ctx, countArg)
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	rows, err := h.q.ListSubscriptions(ctx, db.ListSubscriptionsParams{
		OrganizationID: oid,
		Column2:        status,
		Column3:        search,
		Column4:        catID,
		Column5:        depID,
		Column6:        sort,
		Column7:        order,
		Limit:          int32(limit),
		Offset:         int32(off),
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	type item struct {
		ID            string  `json:"id"`
		Name          string  `json:"name"`
		Category      string  `json:"category"`
		Status        string  `json:"status"`
		Department    string  `json:"department"`
		Cost          float64 `json:"cost"`
		Currency      string  `json:"currency"`
		BillingCycle  string  `json:"billingCycle"`
		NextPaymentOn string  `json:"nextPaymentOn"`
	}
	out := make([]item, 0, len(rows))
	for _, row := range rows {
		dept := ""
		if row.DepartmentName != nil {
			dept = *row.DepartmentName
		}
		out = append(out, item{
			ID:            conv.UUIDString(row.ID),
			Name:          row.Name,
			Category:      row.CategoryName,
			Status:        row.Status,
			Department:    dept,
			Cost:          decToFloat(row.CostAmount),
			Currency:      strings.TrimSpace(row.CostCurrency),
			BillingCycle:  row.BillingCycle,
			NextPaymentOn: row.NextPaymentOn.Time.Format("2006-01-02"),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": out,
		"meta": listMeta{
			Page:       page,
			Limit:      limit,
			Total:      total,
			TotalPages: totalPages(total, limit),
		},
	})
}

func (h *Handlers) GetSubscription(w http.ResponseWriter, r *http.Request) {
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
	sid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	ctx := r.Context()
	det, err := h.q.GetSubscriptionDetail(ctx, db.GetSubscriptionDetailParams{
		ID:             conv.PgUUID(sid),
		OrganizationID: conv.PgUUID(orgID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
			return
		}
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	if mf, _ := subscriptionDeptFilter(r); mf != nil {
		did, _ := conv.UUID(det.DepartmentID)
		if !det.DepartmentID.Valid || did != *mf {
			httperr.Write(w, http.StatusForbidden, reqID, httperr.ErrForbidden(""))
			return
		}
	}
	pays, _ := h.q.ListSubscriptionPayments(ctx, det.ID)
	docs, _ := h.q.ListSubscriptionDocuments(ctx, det.ID)
	users, _ := h.q.ListSubscriptionAssignedUsers(ctx, det.ID)
	type pay struct {
		ID       string  `json:"id"`
		Amount   float64 `json:"amount"`
		Currency string  `json:"currency"`
		PaidOn   string  `json:"paidOn"`
	}
	ps := make([]pay, 0, len(pays))
	for _, p := range pays {
		ps = append(ps, pay{
			ID:       conv.UUIDString(p.ID),
			Amount:   decToFloat(p.Amount),
			Currency: strings.TrimSpace(p.Currency),
			PaidOn:   p.PaidOn.Time.Format("2006-01-02"),
		})
	}
	type doc struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Title   string `json:"title"`
		FileURL string `json:"fileUrl"`
	}
	ds := make([]doc, 0, len(docs))
	for _, d := range docs {
		t := ""
		if d.Title != nil {
			t = *d.Title
		}
		ds = append(ds, doc{
			ID:      conv.UUIDString(d.ID),
			Type:    d.Type,
			Title:   t,
			FileURL: d.FileUrl,
		})
	}
	type u struct {
		ID       string `json:"id"`
		FullName string `json:"fullName"`
		Email    string `json:"email"`
	}
	us := make([]u, 0, len(users))
	for _, x := range users {
		us = append(us, u{ID: conv.UUIDString(x.ID), FullName: x.FullName, Email: x.Email})
	}
	od := map[string]any{"id": conv.UUIDString(det.DepartmentID), "name": derefStrPtr(det.DepartmentName)}
	if !det.DepartmentID.Valid {
		od = nil
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":              conv.UUIDString(det.ID),
		"name":            det.Name,
		"category":        map[string]string{"id": conv.UUIDString(det.CategoryID), "name": det.CategoryName},
		"status":          det.Status,
		"ownerDepartment": od,
		"cost":            decToFloat(det.CostAmount),
		"currency":        strings.TrimSpace(det.CostCurrency),
		"billingCycle":    det.BillingCycle,
		"nextPaymentOn":   det.NextPaymentOn.Time.Format("2006-01-02"),
		"assignedUsers":   us,
		"payments":        ps,
		"documents":       ds,
	})
}

func derefStrPtr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

type createSubBody struct {
	Name                string     `json:"name"`
	CategoryID          uuid.UUID  `json:"categoryId"`
	OwnerDepartmentID   *uuid.UUID `json:"ownerDepartmentId"`
	Status              string     `json:"status"`
	BillingCycle        string     `json:"billingCycle"`
	CostAmount          float64    `json:"costAmount"`
	CostCurrency        string     `json:"costCurrency"`
	NextPaymentOn       string     `json:"nextPaymentOn"`
	RenewalReminderDays []int32    `json:"renewalReminderDays"`
}

func (h *Handlers) CreateSubscription(w http.ResponseWriter, r *http.Request) {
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
	actor, _ := c.UserUUID()
	var body createSubBody
	if err := decodeJSON(r, &body); err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректное тело"))
		return
	}
	nd, err := pgDateFromString(body.NextPaymentOn)
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("nextPaymentOn должен быть YYYY-MM-DD"))
		return
	}
	ctx := r.Context()
	sub, err := h.q.CreateSubscription(ctx, db.CreateSubscriptionParams{
		OrganizationID:      conv.PgUUID(orgID),
		CategoryID:          conv.PgUUID(body.CategoryID),
		Name:                body.Name,
		Vendor:              nil,
		Status:              body.Status,
		BillingCycle:        body.BillingCycle,
		CostAmount:          decimal.NewFromFloat(body.CostAmount),
		CostCurrency:        strings.TrimSpace(body.CostCurrency),
		NextPaymentOn:       nd,
		RenewalReminderDays: body.RenewalReminderDays,
		OwnerDepartmentID:   uuidToPgNull(body.OwnerDepartmentID),
		Metadata:            []byte("{}"),
	})
	if err != nil {
		h.log.Error("create sub", "err", err)
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Не удалось создать подписку"))
		return
	}
	_, _ = h.q.RefreshSubscriptionStatus(ctx, sub.ID)
	sub, _ = h.q.GetSubscriptionByID(ctx, db.GetSubscriptionByIDParams{ID: sub.ID, OrganizationID: conv.PgUUID(orgID)})
	_ = h.q.InsertAuditLog(ctx, db.InsertAuditLogParams{
		OrganizationID: conv.PgUUID(orgID),
		ActorUserID:    conv.PgUUID(actor),
		Action:         "subscription.create",
		EntityType:     "subscription",
		EntityID:       sub.ID,
		Diff:           auditDiff(map[string]string{"name": sub.Name}),
		Column7:        clientIP(r),
		UserAgent:      strPtr(r.UserAgent()),
	})
	w.Header().Set("Location", "/api/v1/subscriptions/"+conv.UUIDString(sub.ID))
	writeJSON(w, http.StatusCreated, map[string]string{"id": conv.UUIDString(sub.ID)})
}

func strPtr(s string) *string { return &s }

type patchSubBody struct {
	Name                *string    `json:"name"`
	CategoryID          *uuid.UUID `json:"categoryId"`
	OwnerDepartmentID   *uuid.UUID `json:"ownerDepartmentId"`
	Status              *string    `json:"status"`
	BillingCycle        *string    `json:"billingCycle"`
	CostAmount          *float64   `json:"costAmount"`
	CostCurrency        *string    `json:"costCurrency"`
	NextPaymentOn       *string    `json:"nextPaymentOn"`
	RenewalReminderDays []int32    `json:"renewalReminderDays"`
}

func (h *Handlers) PatchSubscription(w http.ResponseWriter, r *http.Request) {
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
	actor, _ := c.UserUUID()
	sid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	var body patchSubBody
	if err := decodeJSON(r, &body); err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректное тело"))
		return
	}
	ctx := r.Context()
	cur, err := h.q.GetSubscriptionByID(ctx, db.GetSubscriptionByIDParams{
		ID:             conv.PgUUID(sid),
		OrganizationID: conv.PgUUID(orgID),
	})
	if err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	name := cur.Name
	if body.Name != nil {
		name = *body.Name
	}
	cat := cur.CategoryID
	if body.CategoryID != nil {
		cat = conv.PgUUID(*body.CategoryID)
	}
	owner := cur.OwnerDepartmentID
	if body.OwnerDepartmentID != nil {
		owner = conv.PgUUID(*body.OwnerDepartmentID)
	}
	st := cur.Status
	if body.Status != nil {
		st = *body.Status
	}
	bc := cur.BillingCycle
	if body.BillingCycle != nil {
		bc = *body.BillingCycle
	}
	ca := cur.CostAmount
	if body.CostAmount != nil {
		ca = decimal.NewFromFloat(*body.CostAmount)
	}
	cc := cur.CostCurrency
	if body.CostCurrency != nil {
		cc = strings.TrimSpace(*body.CostCurrency)
	}
	np := cur.NextPaymentOn
	if body.NextPaymentOn != nil {
		nd, err := pgDateFromString(*body.NextPaymentOn)
		if err != nil {
			httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("nextPaymentOn"))
			return
		}
		np = nd
	}
	rr := cur.RenewalReminderDays
	if body.RenewalReminderDays != nil {
		rr = body.RenewalReminderDays
	}
	sub, err := h.q.UpdateSubscription(ctx, db.UpdateSubscriptionParams{
		ID:                  conv.PgUUID(sid),
		OrganizationID:      conv.PgUUID(orgID),
		CategoryID:          cat,
		Name:                name,
		Vendor:              cur.Vendor,
		Status:              st,
		BillingCycle:        bc,
		CostAmount:          ca,
		CostCurrency:        cc,
		NextPaymentOn:       np,
		RenewalReminderDays: rr,
		OwnerDepartmentID:   owner,
		Metadata:            cur.Metadata,
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	_, _ = h.q.RefreshSubscriptionStatus(ctx, sub.ID)
	_ = h.q.InsertAuditLog(ctx, db.InsertAuditLogParams{
		OrganizationID: conv.PgUUID(orgID),
		ActorUserID:    conv.PgUUID(actor),
		Action:         "subscription.update",
		EntityType:     "subscription",
		EntityID:       sub.ID,
		Diff:           auditDiff(map[string]string{"name": sub.Name, "status": sub.Status}),
		Column7:        clientIP(r),
		UserAgent:      strPtr(r.UserAgent()),
	})
	writeJSON(w, http.StatusOK, map[string]string{"id": conv.UUIDString(sub.ID)})
}

func (h *Handlers) DeleteSubscription(w http.ResponseWriter, r *http.Request) {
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
	actor, _ := c.UserUUID()
	sid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	ctx := r.Context()
	if err := h.q.SoftDeleteSubscription(ctx, db.SoftDeleteSubscriptionParams{
		ID:             conv.PgUUID(sid),
		OrganizationID: conv.PgUUID(orgID),
	}); err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	_ = h.q.InsertAuditLog(ctx, db.InsertAuditLogParams{
		OrganizationID: conv.PgUUID(orgID),
		ActorUserID:    conv.PgUUID(actor),
		Action:         "subscription.delete",
		EntityType:     "subscription",
		EntityID:       conv.PgUUID(sid),
		Diff:           nil,
		Column7:        clientIP(r),
		UserAgent:      strPtr(r.UserAgent()),
	})
	w.WriteHeader(http.StatusNoContent)
	_ = reqID
}

type assignBody struct {
	UserID       uuid.UUID `json:"userId"`
	SeatCount    int32     `json:"seatCount"`
	DurationDays int32     `json:"durationDays"`
}

func normalizeSubscriptionDurationDays(days int32) (int32, bool) {
	if days == 0 {
		return 30, true
	}
	switch days {
	case 30, 60, 90, 180, 365:
		return days, true
	default:
		return 0, false
	}
}

func (h *Handlers) CreateAssignment(w http.ResponseWriter, r *http.Request) {
	reqID := ctxutil.RequestID(r.Context())
	c, ok := middleware.Claims(r.Context())
	if !ok || !hasRole(c, "admin", "superadmin", "manager") {
		httperr.Write(w, http.StatusForbidden, reqID, httperr.ErrForbidden(""))
		return
	}
	orgID, err := c.OrgUUID()
	if err != nil {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	actor, _ := c.UserUUID()
	sid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	var body assignBody
	if err := decodeJSON(r, &body); err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректное тело"))
		return
	}
	if body.SeatCount < 1 {
		body.SeatCount = 1
	}
	durationDays, ok := normalizeSubscriptionDurationDays(body.DurationDays)
	if !ok {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("durationDays должен быть одним из: 30, 60, 90, 180, 365"))
		return
	}
	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	txq := h.q.WithTx(tx)
	sub, err := txq.GetSubscriptionByID(ctx, db.GetSubscriptionByIDParams{
		ID:             conv.PgUUID(sid),
		OrganizationID: conv.PgUUID(orgID),
	})
	if err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	if _, err := txq.GetEmployeeByID(ctx, db.GetEmployeeByIDParams{
		ID:             conv.PgUUID(body.UserID),
		OrganizationID: conv.PgUUID(orgID),
	}); err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg("Пользователь не найден"))
		return
	}
	as, err := txq.CreateAssignment(ctx, db.CreateAssignmentParams{
		SubscriptionID: conv.PgUUID(sid),
		UserID:         conv.PgUUID(body.UserID),
		SeatCount:      body.SeatCount,
	})
	if err != nil {
		httperr.Write(w, http.StatusConflict, reqID, httperr.ConflictMsg("Назначение уже существует или ошибка БД"))
		return
	}
	if _, err := txq.UpdateSubscriptionNextPaymentByDuration(ctx, db.UpdateSubscriptionNextPaymentByDurationParams{
		ID:             conv.PgUUID(sid),
		OrganizationID: conv.PgUUID(orgID),
		DurationDays:   durationDays,
	}); err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	if _, err := txq.RefreshSubscriptionStatus(ctx, sub.ID); err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	payload, _ := json.Marshal(map[string]string{
		"event":          "assignment.create",
		"assignmentId":   conv.UUIDString(as.ID),
		"subscriptionId": sid.String(),
	})
	if _, err := txq.CreateNotification(ctx, db.CreateNotificationParams{
		OrganizationID: conv.PgUUID(orgID),
		Kind:           "subscription_assigned",
		Title:          fmt.Sprintf("Вам назначена подписка «%s».", sub.Name),
		Body:           fmt.Sprintf("Вам назначена подписка «%s».", sub.Name),
		Payload:        payload,
		UserID:         conv.PgUUID(body.UserID),
	}); err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	_ = h.q.InsertAuditLog(ctx, db.InsertAuditLogParams{
		OrganizationID: conv.PgUUID(orgID),
		ActorUserID:    conv.PgUUID(actor),
		Action:         "assignment.create",
		EntityType:     "assignment",
		EntityID:       as.ID,
		Diff:           auditDiff(map[string]string{"userId": body.UserID.String()}),
		Column7:        clientIP(r),
		UserAgent:      strPtr(r.UserAgent()),
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":             conv.UUIDString(as.ID),
		"subscriptionId": sid.String(),
		"userId":         body.UserID.String(),
		"assignedAt":     as.AssignedAt.Time.UTC().Format(time.RFC3339),
	})
}

func (h *Handlers) RevokeAssignment(w http.ResponseWriter, r *http.Request) {
	reqID := ctxutil.RequestID(r.Context())
	c, ok := middleware.Claims(r.Context())
	if !ok || !hasRole(c, "admin", "superadmin", "manager") {
		httperr.Write(w, http.StatusForbidden, reqID, httperr.ErrForbidden(""))
		return
	}
	orgID, err := c.OrgUUID()
	if err != nil {
		httperr.Write(w, http.StatusUnauthorized, reqID, httperr.ErrUnauthorized(""))
		return
	}
	actor, _ := c.UserUUID()
	sid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	aid, err := uuid.Parse(chi.URLParam(r, "assignmentId"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный assignmentId"))
		return
	}
	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	txq := h.q.WithTx(tx)
	sub, err := txq.GetSubscriptionByID(ctx, db.GetSubscriptionByIDParams{
		ID:             conv.PgUUID(sid),
		OrganizationID: conv.PgUUID(orgID),
	})
	if err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	as, err := txq.GetAssignmentByID(ctx, db.GetAssignmentByIDParams{
		ID:             conv.PgUUID(aid),
		SubscriptionID: conv.PgUUID(sid),
	})
	if err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	if err := txq.RevokeAssignment(ctx, db.RevokeAssignmentParams{
		ID:             conv.PgUUID(aid),
		SubscriptionID: conv.PgUUID(sid),
	}); err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	payload, _ := json.Marshal(map[string]string{
		"event":          "assignment.revoke",
		"assignmentId":   aid.String(),
		"subscriptionId": sid.String(),
	})
	if _, err := txq.CreateNotification(ctx, db.CreateNotificationParams{
		OrganizationID: conv.PgUUID(orgID),
		Kind:           "subscription_revoked",
		Title:          fmt.Sprintf("С вас снята подписка «%s».", sub.Name),
		Body:           fmt.Sprintf("С вас снята подписка «%s».", sub.Name),
		Payload:        payload,
		UserID:         as.UserID,
	}); err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	_ = h.q.InsertAuditLog(ctx, db.InsertAuditLogParams{
		OrganizationID: conv.PgUUID(orgID),
		ActorUserID:    conv.PgUUID(actor),
		Action:         "assignment.revoke",
		EntityType:     "assignment",
		EntityID:       conv.PgUUID(aid),
		Diff:           nil,
		Column7:        clientIP(r),
		UserAgent:      strPtr(r.UserAgent()),
	})
	w.WriteHeader(http.StatusNoContent)
}

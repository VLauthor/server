package handlers

import (
	"encoding/json"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"
	"golang.org/x/crypto/bcrypt"

	"subscription-server/internal/conv"
	"subscription-server/internal/ctxutil"
	"subscription-server/internal/db"
	"subscription-server/internal/httperr"
	"subscription-server/internal/middleware"
)

func (h *Handlers) AdminListUsers(w http.ResponseWriter, r *http.Request) {
	h.ListEmployees(w, r)
}

func (h *Handlers) AdminCheckUserEmailAvailability(w http.ResponseWriter, r *http.Request) {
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
	email := strings.TrimSpace(r.URL.Query().Get("email"))
	if email == "" {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("email обязателен"))
		return
	}
	if _, err := mail.ParseAddress(email); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"valid":     false,
			"available": false,
			"message":   "Невалидный email",
		})
		return
	}
	cnt, err := h.q.CountActiveUsersByEmail(r.Context(), db.CountActiveUsersByEmailParams{
		OrganizationID: conv.PgUUID(orgID),
		Column2:        email,
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"valid":     true,
		"available": cnt == 0,
	})
}

type adminCreateUserBody struct {
	Email        string     `json:"email"`
	Password     string     `json:"password"`
	FullName     string     `json:"fullName"`
	DepartmentID *uuid.UUID `json:"departmentId"`
	RoleCodes    []string   `json:"roleCodes"`
}

func (h *Handlers) AdminCreateUser(w http.ResponseWriter, r *http.Request) {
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
	var body adminCreateUserBody
	if err := decodeJSON(r, &body); err != nil || body.Email == "" || body.Password == "" || body.FullName == "" {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("email, password, fullName обязательны"))
		return
	}
	body.Email = strings.TrimSpace(body.Email)
	body.FullName = strings.TrimSpace(body.FullName)
	if _, err := mail.ParseAddress(body.Email); err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный email"))
		return
	}
	if len(body.Password) < 8 {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Пароль должен содержать минимум 8 символов"))
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	ctx := r.Context()
	cnt, err := h.q.CountActiveUsersByEmail(ctx, db.CountActiveUsersByEmailParams{
		OrganizationID: conv.PgUUID(orgID),
		Column2:        body.Email,
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	if cnt > 0 {
		httperr.Write(w, http.StatusConflict, reqID, httperr.ConflictMsg("Email уже занят в организации"))
		return
	}
	u, err := h.q.CreateUser(ctx, db.CreateUserParams{
		OrganizationID: conv.PgUUID(orgID),
		Email:          body.Email,
		PasswordHash:   string(hash),
		FullName:       body.FullName,
		DepartmentID:   uuidToPgNull(body.DepartmentID),
		IsActive:       true,
	})
	if err != nil {
		httperr.Write(w, http.StatusConflict, reqID, httperr.ConflictMsg("Пользователь с таким email уже существует"))
		return
	}
	if len(body.RoleCodes) == 0 {
		body.RoleCodes = []string{"employee"}
	}
	for _, code := range body.RoleCodes {
		role, err := h.q.GetRoleByCode(ctx, db.GetRoleByCodeParams{
			OrganizationID: conv.PgUUID(orgID),
			Code:           code,
		})
		if err != nil {
			continue
		}
		_ = h.q.AssignUserRole(ctx, db.AssignUserRoleParams{UserID: u.ID, RoleID: role.ID})
	}
	_ = h.q.InsertAuditLog(ctx, db.InsertAuditLogParams{
		OrganizationID: conv.PgUUID(orgID),
		ActorUserID:    conv.PgUUID(actor),
		Action:         "user.create",
		EntityType:     "user",
		EntityID:       u.ID,
		Diff:           auditDiff(map[string]string{"email": body.Email}),
		Column7:        clientIP(r),
		UserAgent:      strPtr(r.UserAgent()),
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":       conv.UUIDString(u.ID),
		"email":    u.Email,
		"fullName": u.FullName,
	})
}

type adminPatchUserBody struct {
	FullName        *string    `json:"fullName"`
	DepartmentID    *uuid.UUID `json:"departmentId"`
	ClearDepartment bool       `json:"clearDepartment"`
	Password        *string    `json:"password"`
	IsActive        *bool      `json:"isActive"`
	RoleCodes       []string   `json:"roleCodes"`
}

func (h *Handlers) AdminPatchUser(w http.ResponseWriter, r *http.Request) {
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
	uid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	var body adminPatchUserBody
	if err := decodeJSON(r, &body); err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректное тело"))
		return
	}
	ctx := r.Context()
	cur, err := h.q.GetUserByID(ctx, conv.PgUUID(uid))
	if err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	oid, _ := conv.UUID(cur.OrganizationID)
	if oid != orgID {
		httperr.Write(w, http.StatusForbidden, reqID, httperr.ErrForbidden(""))
		return
	}
	fn := cur.FullName
	if body.FullName != nil {
		fn = *body.FullName
	}
	dep := cur.DepartmentID
	if body.ClearDepartment {
		dep = pgtype.UUID{}
	} else if body.DepartmentID != nil {
		dep = conv.PgUUID(*body.DepartmentID)
	}
	active := cur.IsActive
	if body.IsActive != nil {
		active = *body.IsActive
	}
	u, err := h.q.UpdateUserAdmin(ctx, db.UpdateUserAdminParams{
		ID:             conv.PgUUID(uid),
		OrganizationID: conv.PgUUID(orgID),
		FullName:       fn,
		DepartmentID:   dep,
		IsActive:       active,
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	if len(body.RoleCodes) > 0 {
		_ = h.q.ReplaceUserRoles(ctx, u.ID)
		for _, code := range body.RoleCodes {
			role, err := h.q.GetRoleByCode(ctx, db.GetRoleByCodeParams{
				OrganizationID: conv.PgUUID(orgID),
				Code:           code,
			})
			if err != nil {
				continue
			}
			_ = h.q.AssignUserRole(ctx, db.AssignUserRoleParams{UserID: u.ID, RoleID: role.ID})
		}
	}
	if body.Password != nil && strings.TrimSpace(*body.Password) != "" {
		if len(*body.Password) < 8 {
			httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Пароль должен содержать минимум 8 символов"))
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(*body.Password), bcrypt.DefaultCost)
		if err != nil {
			httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
			return
		}
		if err := h.q.UpdateUserPasswordAdmin(ctx, db.UpdateUserPasswordAdminParams{
			ID:             conv.PgUUID(uid),
			OrganizationID: conv.PgUUID(orgID),
			PasswordHash:   string(hash),
		}); err != nil {
			httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": conv.UUIDString(u.ID), "email": u.Email, "fullName": u.FullName})
}

func (h *Handlers) AdminDeleteUser(w http.ResponseWriter, r *http.Request) {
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
	uid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	ctx := r.Context()
	_ = h.q.RevokeAllUserSessions(ctx, conv.PgUUID(uid))
	if err := h.q.SoftDeleteUser(ctx, db.SoftDeleteUserParams{
		ID:             conv.PgUUID(uid),
		OrganizationID: conv.PgUUID(orgID),
	}); err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	w.WriteHeader(http.StatusNoContent)
	_ = reqID
}

func (h *Handlers) AdminListDepartments(w http.ResponseWriter, r *http.Request) {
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
	rows, err := h.q.ListDepartments(r.Context(), conv.PgUUID(orgID))
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, d := range rows {
		out = append(out, map[string]any{
			"id":   conv.UUIDString(d.ID),
			"name": d.Name,
			"code": derefStrPtr(d.Code),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

type deptBody struct {
	Name           string     `json:"name"`
	Code           *string    `json:"code"`
	ParentID       *uuid.UUID `json:"parentId"`
	BudgetAmount   *float64   `json:"budgetAmount"`
	BudgetCurrency *string    `json:"budgetCurrency"`
}

func (h *Handlers) AdminCreateDepartment(w http.ResponseWriter, r *http.Request) {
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
	var body deptBody
	if err := decodeJSON(r, &body); err != nil || body.Name == "" {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("name обязателен"))
		return
	}
	var num pgtype.Numeric
	if body.BudgetAmount != nil {
		d := decimal.NewFromFloat(*body.BudgetAmount)
		_ = num.Scan(d.String())
		num.Valid = true
	}
	d, err := h.q.CreateDepartment(r.Context(), db.CreateDepartmentParams{
		OrganizationID: conv.PgUUID(orgID),
		Name:           body.Name,
		Code:           body.Code,
		ParentID:       uuidToPgNull(body.ParentID),
		BudgetAmount:   num,
		BudgetCurrency: body.BudgetCurrency,
	})
	if err != nil {
		httperr.Write(w, http.StatusConflict, reqID, httperr.ConflictMsg("Не удалось создать отдел"))
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": conv.UUIDString(d.ID)})
}

func (h *Handlers) AdminPatchDepartment(w http.ResponseWriter, r *http.Request) {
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
	did, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	var body deptBody
	if err := decodeJSON(r, &body); err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректное тело"))
		return
	}
	ctx := r.Context()
	cur, err := h.q.GetDepartmentByID(ctx, db.GetDepartmentByIDParams{
		ID:             conv.PgUUID(did),
		OrganizationID: conv.PgUUID(orgID),
	})
	if err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	name := cur.Name
	if strings.TrimSpace(body.Name) != "" {
		name = body.Name
	}
	code := cur.Code
	if body.Code != nil {
		code = body.Code
	}
	parent := cur.ParentID
	if body.ParentID != nil {
		parent = conv.PgUUID(*body.ParentID)
	}
	num := cur.BudgetAmount
	if body.BudgetAmount != nil {
		d := decimal.NewFromFloat(*body.BudgetAmount)
		_ = num.Scan(d.String())
		num.Valid = true
	}
	bc := cur.BudgetCurrency
	if body.BudgetCurrency != nil {
		bc = body.BudgetCurrency
	}
	d, err := h.q.UpdateDepartment(ctx, db.UpdateDepartmentParams{
		ID:             conv.PgUUID(did),
		OrganizationID: conv.PgUUID(orgID),
		Name:           name,
		Code:           code,
		ParentID:       parent,
		BudgetAmount:   num,
		BudgetCurrency: bc,
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": conv.UUIDString(d.ID)})
}

func (h *Handlers) AdminDeleteDepartment(w http.ResponseWriter, r *http.Request) {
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
	did, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	ctx := r.Context()
	_ = h.q.ClearUserDepartment(ctx, conv.PgUUID(did))
	if err := h.q.SoftDeleteDepartment(ctx, db.SoftDeleteDepartmentParams{
		ID:             conv.PgUUID(did),
		OrganizationID: conv.PgUUID(orgID),
	}); err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	w.WriteHeader(http.StatusNoContent)
	_ = reqID
}

func (h *Handlers) AdminListRoles(w http.ResponseWriter, r *http.Request) {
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
	rows, err := h.q.ListRolesForOrganization(r.Context(), conv.PgUUID(orgID))
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, role := range rows {
		out = append(out, map[string]any{
			"id":   conv.UUIDString(role.ID),
			"code": role.Code,
			"name": role.Name,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (h *Handlers) AdminListSubscriptionCategories(w http.ResponseWriter, r *http.Request) {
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
	rows, err := h.q.ListSubscriptionCategories(r.Context(), conv.PgUUID(orgID))
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]any{
			"id":   conv.UUIDString(row.ID),
			"name": row.Name,
			"slug": row.Slug,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

type adminCategoryBody struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

var categorySlugRx = regexp.MustCompile(`[^a-z0-9-]+`)

func normalizeSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = categorySlugRx.ReplaceAllString(s, "-")
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	return strings.Trim(s, "-")
}

func (h *Handlers) AdminCreateSubscriptionCategory(w http.ResponseWriter, r *http.Request) {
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
	var body adminCategoryBody
	if err := decodeJSON(r, &body); err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректное тело"))
		return
	}
	name := strings.TrimSpace(body.Name)
	slug := normalizeSlug(body.Slug)
	if slug == "" {
		slug = normalizeSlug(name)
	}
	if name == "" || slug == "" {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("name и slug обязательны"))
		return
	}
	row, err := h.q.CreateSubscriptionCategory(r.Context(), db.CreateSubscriptionCategoryParams{
		OrganizationID: conv.PgUUID(orgID),
		Name:           name,
		Slug:           slug,
	})
	if err != nil {
		httperr.Write(w, http.StatusConflict, reqID, httperr.ConflictMsg("Не удалось создать категорию"))
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":   conv.UUIDString(row.ID),
		"name": row.Name,
		"slug": row.Slug,
	})
}

func (h *Handlers) AdminPatchSubscriptionCategory(w http.ResponseWriter, r *http.Request) {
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
	cid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	var body adminCategoryBody
	if err := decodeJSON(r, &body); err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректное тело"))
		return
	}
	cur, err := h.q.GetSubscriptionCategoryByID(r.Context(), db.GetSubscriptionCategoryByIDParams{
		ID:             conv.PgUUID(cid),
		OrganizationID: conv.PgUUID(orgID),
	})
	if err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = cur.Name
	}
	slug := normalizeSlug(body.Slug)
	if slug == "" {
		slug = normalizeSlug(name)
	}
	row, err := h.q.UpdateSubscriptionCategory(r.Context(), db.UpdateSubscriptionCategoryParams{
		ID:             conv.PgUUID(cid),
		OrganizationID: conv.PgUUID(orgID),
		Name:           name,
		Slug:           slug,
	})
	if err != nil {
		httperr.Write(w, http.StatusConflict, reqID, httperr.ConflictMsg("Не удалось обновить категорию"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":   conv.UUIDString(row.ID),
		"name": row.Name,
		"slug": row.Slug,
	})
}

func (h *Handlers) AdminDeleteSubscriptionCategory(w http.ResponseWriter, r *http.Request) {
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
	cid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	if err := h.q.SoftDeleteSubscriptionCategory(r.Context(), db.SoftDeleteSubscriptionCategoryParams{
		ID:             conv.PgUUID(cid),
		OrganizationID: conv.PgUUID(orgID),
	}); err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) AdminListUserAssignments(w http.ResponseWriter, r *http.Request) {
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
	uid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	if _, err := h.q.GetEmployeeByID(r.Context(), db.GetEmployeeByIDParams{
		ID:             conv.PgUUID(uid),
		OrganizationID: conv.PgUUID(orgID),
	}); err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	rows, err := h.q.ListUserActiveAssignments(r.Context(), conv.PgUUID(uid))
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]any{
			"assignmentId":       conv.UUIDString(row.ID),
			"subscriptionId":     conv.UUIDString(row.SubscriptionID),
			"subscriptionName":   row.SubscriptionName,
			"subscriptionStatus": row.SubscriptionStatus,
			"nextPaymentOn":      row.NextPaymentOn.Time.Format("2006-01-02"),
			"costAmount":         decToFloat(row.CostAmount),
			"costCurrency":       strings.TrimSpace(row.CostCurrency),
			"billingCycle":       row.BillingCycle,
			"seatCount":          row.SeatCount,
			"assignedAt":         row.AssignedAt.Time.UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (h *Handlers) AdminListOrganizationAssignments(w http.ResponseWriter, r *http.Request) {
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
	rows, err := h.q.ListOrganizationActiveAssignments(r.Context(), conv.PgUUID(orgID))
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		dept := ""
		if row.DepartmentName != nil {
			dept = *row.DepartmentName
		}
		out = append(out, map[string]any{
			"assignmentId":       conv.UUIDString(row.ID),
			"subscriptionId":     conv.UUIDString(row.SubscriptionID),
			"subscriptionName":   row.SubscriptionName,
			"subscriptionStatus": row.SubscriptionStatus,
			"nextPaymentOn":      row.NextPaymentOn.Time.Format("2006-01-02"),
			"costAmount":         decToFloat(row.CostAmount),
			"costCurrency":       strings.TrimSpace(row.CostCurrency),
			"billingCycle":       row.BillingCycle,
			"userId":             conv.UUIDString(row.UserID),
			"userName":           row.FullName,
			"userEmail":          row.Email,
			"departmentName":     dept,
			"seatCount":          row.SeatCount,
			"assignedAt":         row.AssignedAt.Time.UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (h *Handlers) AdminGetUser(w http.ResponseWriter, r *http.Request) {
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
	uid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httperr.Write(w, http.StatusBadRequest, reqID, httperr.Validation("Некорректный id"))
		return
	}
	ctx := r.Context()
	emp, err := h.q.GetEmployeeByID(ctx, db.GetEmployeeByIDParams{
		ID:             conv.PgUUID(uid),
		OrganizationID: conv.PgUUID(orgID),
	})
	if err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	u, err := h.q.GetUserByID(ctx, conv.PgUUID(uid))
	if err != nil {
		httperr.Write(w, http.StatusNotFound, reqID, httperr.NotFoundMsg(""))
		return
	}
	oid, _ := conv.UUID(u.OrganizationID)
	if oid != orgID {
		httperr.Write(w, http.StatusForbidden, reqID, httperr.ErrForbidden(""))
		return
	}
	roleRows, _ := h.q.ListRolesByUserID(ctx, emp.ID)
	roleCodes := make([]string, 0, len(roleRows))
	roles := make([]map[string]string, 0, len(roleRows))
	for _, rr := range roleRows {
		roleCodes = append(roleCodes, rr.Code)
		roles = append(roles, map[string]string{"code": rr.Code, "name": rr.Name})
	}
	out := map[string]any{
		"id":        conv.UUIDString(emp.ID),
		"email":     emp.Email,
		"fullName":  emp.FullName,
		"isActive":  u.IsActive,
		"roles":     roles,
		"roleCodes": roleCodes,
	}
	if emp.DepartmentID.Valid {
		out["departmentId"] = conv.UUIDString(emp.DepartmentID)
	} else {
		out["departmentId"] = nil
	}
	if emp.DepartmentName != nil {
		out["departmentName"] = *emp.DepartmentName
	} else {
		out["departmentName"] = ""
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) AdminAuditLog(w http.ResponseWriter, r *http.Request) {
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
	var actor pgtype.UUID
	if v := strings.TrimSpace(r.URL.Query().Get("actorUserId")); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			actor = conv.PgUUID(id)
		}
	}
	action := strings.TrimSpace(r.URL.Query().Get("action"))
	var fromTs, toTs pgtype.Timestamptz
	if v := strings.TrimSpace(r.URL.Query().Get("from")); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			fromTs = pgtype.Timestamptz{Time: t.UTC(), Valid: true}
		}
	}
	if v := strings.TrimSpace(r.URL.Query().Get("to")); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			toTs = pgtype.Timestamptz{Time: t.Add(24*time.Hour - time.Nanosecond).UTC(), Valid: true}
		}
	}
	ctx := r.Context()
	oid := conv.PgUUID(orgID)
	total, err := h.q.CountAuditLog(ctx, db.CountAuditLogParams{
		OrganizationID: oid,
		Column2:        actor,
		Column3:        action,
		Column4:        fromTs,
		Column5:        toTs,
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	rows, err := h.q.ListAuditLog(ctx, db.ListAuditLogParams{
		OrganizationID: oid,
		Column2:        actor,
		Column3:        action,
		Column4:        fromTs,
		Column5:        toTs,
		Limit:          int32(limit),
		Offset:         int32(off),
	})
	if err != nil {
		httperr.Write(w, http.StatusInternalServerError, reqID, httperr.Internal())
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		m := map[string]any{
			"id":         strconv.FormatInt(row.ID, 10),
			"action":     row.Action,
			"entityType": row.EntityType,
			"createdAt":  row.CreatedAt.Time.UTC().Format(time.RFC3339),
		}
		if row.ActorUserID.Valid {
			m["actorUserId"] = conv.UUIDString(row.ActorUserID)
		}
		if row.EntityID.Valid {
			m["entityId"] = conv.UUIDString(row.EntityID)
		}
		if len(row.Diff) > 0 {
			m["diff"] = json.RawMessage(row.Diff)
		}
		out = append(out, m)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": out,
		"meta": listMeta{Page: page, Limit: limit, Total: total, TotalPages: totalPages(total, limit)},
	})
}

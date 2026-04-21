package handlers

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"subscription-server/internal/authn"
	"subscription-server/internal/conv"
	"subscription-server/internal/db"
	"subscription-server/internal/middleware"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

type listMeta struct {
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"totalPages"`
}

func parsePageLimit(r *http.Request, defLimit int) (page, limit, offset int) {
	page = intQuery(r, "page", 1)
	if page < 1 {
		page = 1
	}
	limit = intQuery(r, "limit", defLimit)
	if limit < 1 {
		limit = defLimit
	}
	if limit > 100 {
		limit = 100
	}
	offset = (page - 1) * limit
	return page, limit, offset
}

func intQuery(r *http.Request, key string, def int) int {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func totalPages(total int64, limit int) int {
	if limit <= 0 {
		return 0
	}
	pages := int((total + int64(limit) - 1) / int64(limit))
	if pages == 0 {
		return 1
	}
	return pages
}

func clientIP(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if a, err := netip.ParseAddr(host); err == nil {
		return a
	}
	return netip.IPv4Unspecified()
}

func claimsOrg(r *http.Request) (uuid.UUID, error) {
	c, ok := middleware.Claims(r.Context())
	if !ok {
		return uuid.Nil, http.ErrNoCookie
	}
	return c.OrgUUID()
}

func claimsUser(r *http.Request) (uuid.UUID, error) {
	c, ok := middleware.Claims(r.Context())
	if !ok {
		return uuid.Nil, http.ErrNoCookie
	}
	return c.UserUUID()
}

func hasRole(c authn.Claims, codes ...string) bool {
	set := make(map[string]struct{}, len(codes))
	for _, x := range codes {
		set[x] = struct{}{}
	}
	for _, r := range c.Roles {
		if _, ok := set[r]; ok {
			return true
		}
		if r == "superadmin" {
			if _, ok := set["admin"]; ok {
				return true
			}
		}
	}
	return false
}

func decToFloat(d decimal.Decimal) float64 {
	f, _ := d.Float64()
	return f
}

func pgDate(t time.Time) pgtype.Date {
	return pgtype.Date{Time: t, Valid: true}
}

func pgDateFromString(s string) (pgtype.Date, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return pgtype.Date{}, err
	}
	return pgDate(t), nil
}

func uuidToPgNull(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return conv.PgUUID(*id)
}

func deptFilterForManager(r *http.Request) (*uuid.UUID, error) {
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

func loadRoles(ctx context.Context, q *db.Queries, userID uuid.UUID) ([]string, error) {
	rows, err := q.ListRolesByUserID(ctx, conv.PgUUID(userID))
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.Code)
	}
	return out, nil
}

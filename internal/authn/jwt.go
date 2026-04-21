package authn

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	AccessCookie  = "access_token"
	RefreshCookie = "refresh_token"
)

type Claims struct {
	UserID       string   `json:"uid"`
	OrgID        string   `json:"org"`
	SessionID    string   `json:"sid"`
	DepartmentID string   `json:"dept,omitempty"`
	Roles        []string `json:"roles"`
	jwt.RegisteredClaims
}

func (c Claims) UserUUID() (uuid.UUID, error) {
	return uuid.Parse(c.UserID)
}

func (c Claims) OrgUUID() (uuid.UUID, error) {
	return uuid.Parse(c.OrgID)
}

func (c Claims) SessionUUID() (uuid.UUID, error) {
	return uuid.Parse(c.SessionID)
}

func (c Claims) DeptUUID() (uuid.UUID, bool) {
	if c.DepartmentID == "" {
		return uuid.Nil, false
	}
	d, err := uuid.Parse(c.DepartmentID)
	return d, err == nil
}

func IssueAccess(secret []byte, userID, orgID, sessionID uuid.UUID, deptID *uuid.UUID, roles []string, ttl time.Duration) (string, error) {
	now := time.Now()
	dept := ""
	if deptID != nil {
		dept = deptID.String()
	}
	cl := Claims{
		UserID:       userID.String(),
		OrgID:        orgID.String(),
		SessionID:    sessionID.String(),
		DepartmentID: dept,
		Roles:        roles,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			ID:        sessionID.String(),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, cl)
	return t.SignedString(secret)
}

func ParseAccess(secret []byte, token string) (Claims, error) {
	parsed, err := jwt.ParseWithClaims(token, &Claims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return secret, nil
	})
	if err != nil || !parsed.Valid {
		return Claims{}, fmt.Errorf("invalid token")
	}
	c, ok := parsed.Claims.(*Claims)
	if !ok {
		return Claims{}, fmt.Errorf("invalid claims type")
	}
	return *c, nil
}

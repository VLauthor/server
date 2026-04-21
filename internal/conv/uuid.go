package conv

import (
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func PgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte(id), Valid: true}
}

func PgUUIDPtr(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return PgUUID(*id)
}

func UUID(p pgtype.UUID) (uuid.UUID, bool) {
	if !p.Valid {
		return uuid.Nil, false
	}
	return uuid.UUID(p.Bytes), true
}

func UUIDString(p pgtype.UUID) string {
	u, ok := UUID(p)
	if !ok {
		return ""
	}
	return u.String()
}

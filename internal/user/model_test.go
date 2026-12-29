package user

import (
	"testing"

	"github.com/FINTLabs/flais-console/internal/user/usersql"
	"github.com/google/uuid"
)

func TestFromSQL(t *testing.T) {
	row := usersql.User{ID: uuid.UUID{1}, TenantID: uuid.UUID{2}, ObjectID: uuid.UUID{3}}
	u := FromSQL(row)
	if u.ID != row.ID || u.TenantID != row.TenantID || u.ObjectID != row.ObjectID || u.Name != nil || u.Email != nil || u.Admin {
		t.Fatal("unexpected developer")
	}
	row.DisplayName = new("Example")
	row.Email = new("example@example.test")
	row.IsAdmin = true
	u = FromSQL(row)
	if u.Name == nil || *u.Name != *row.DisplayName || u.Email == nil || *u.Email != *row.Email || !u.Admin {
		t.Fatal("unexpected administrator")
	}
}

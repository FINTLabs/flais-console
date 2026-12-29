// Package user represents accounts provisioned from Entra.
package user

import (
	"github.com/FINTLabs/flais-console/internal/user/usersql"
	"github.com/google/uuid"
)

type User struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	ObjectID uuid.UUID
	Name     *string
	Email    *string
	Admin    bool
}

func FromSQL(row usersql.User) User {
	return User{
		ID: row.ID, TenantID: row.TenantID, ObjectID: row.ObjectID,
		Name: row.DisplayName, Email: row.Email,
		Admin: row.IsAdmin,
	}
}

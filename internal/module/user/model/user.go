package model

import "github.com/syncnest-io/syncnest-server/pkg/db"

type Role string

type Status string

const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"

	StatusEnabled  Status = "enabled"
	StatusDisabled Status = "disabled"
)

type User struct {
	db.Model
	Username     string `gorm:"type:varchar(191);not null;default:'';uniqueIndex:uk_user_users_username" json:"username"`
	PasswordHash []byte `gorm:"type:varbinary(60);not null" json:"-"`
	DisplayName  string `gorm:"type:varchar(255);not null;default:''" json:"display_name"`
	Role         Role   `gorm:"type:varchar(32);not null;default:'user';index:idx_user_users_role" json:"role"`
	Status       Status `gorm:"type:varchar(32);not null;default:'enabled';index:idx_user_users_status" json:"status"`
	// SessionVersion invalidates cached sessions after security-sensitive changes.
	SessionVersion uint64 `gorm:"type:bigint unsigned;not null;default:1" json:"-"`
}

func (User) TableName() string {
	return "user_users"
}

type UserFilter struct {
	ID       db.F[int64]
	Username db.F[string]
	Role     db.F[Role]
	Status   db.F[Status]
}

type CreateUserParams struct {
	Username    string
	Password    string
	DisplayName string
	Role        Role
}

type UpdateUserParams struct {
	ID          int64
	Password    string
	DisplayName string
	Role        Role
	Status      Status
}

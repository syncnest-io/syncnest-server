package model

import "github.com/syncnest-io/syncnest-server/pkg/db"

type Role string

const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"
)

type User struct {
	db.Model
	Username     string `gorm:"type:varchar(191);not null;default:'';uniqueIndex:uk_user_users_username" json:"username"`
	PasswordHash []byte `gorm:"type:varbinary(60);not null" json:"-"`
	DisplayName  string `gorm:"type:varchar(255);not null;default:''" json:"display_name"`
	Role         Role   `gorm:"type:varchar(32);not null;default:'user';index:idx_user_users_role" json:"role"`
}

func (User) TableName() string {
	return "user_users"
}

type UserFilter struct {
	ID       db.F[int64]
	Username db.F[string]
	Role     db.F[Role]
}

type CreateUserParams struct {
	Username    string
	Password    string
	DisplayName string
	Role        Role
}

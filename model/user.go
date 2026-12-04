package model

import "gorm.io/gorm"

// User is a platform account: supplier (供应商, role 1) or admin (role >= 10).
// Accounts are created by admins only; there is no self sign-up.
// Fields are a subset of new-api's model.User so the reused frontend keeps working.
type User struct {
	Id          int            `json:"id"`
	Username    string         `json:"username" gorm:"type:varchar(64);uniqueIndex"`
	Password    string         `json:"password,omitempty" gorm:"not null"` // bcrypt hash, never returned to clients
	DisplayName string         `json:"display_name" gorm:"type:varchar(64);index"`
	Role        int            `json:"role" gorm:"type:int;default:1"`
	Status      int            `json:"status" gorm:"type:int;default:1"`
	Email       string         `json:"email" gorm:"type:varchar(128);index"`
	AccessToken *string        `json:"-" gorm:"type:char(32);column:access_token;uniqueIndex"` // personal API access token
	Remark      string         `json:"remark,omitempty" gorm:"type:varchar(255)"`
	Setting     string         `json:"setting" gorm:"type:text"`
	CreatedAt   int64          `json:"created_at" gorm:"autoCreateTime"`
	LastLoginAt int64          `json:"last_login_at" gorm:"default:0"`
	AuthVersion int64          `json:"-" gorm:"type:bigint;not null;default:1"` // bump to invalidate sessions
	DeletedAt   gorm.DeletedAt `json:"-" gorm:"index"`
}

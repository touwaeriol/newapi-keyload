package model

import (
	"errors"
	"strings"

	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// User is a platform account: supplier (供应商, role 1) or admin (role >= 10).
// Accounts are created by admins only; there is no self sign-up.
// Login is username + password only: no 2FA, passkey, OAuth or access tokens.
// Fields are a subset of new-api's model.User so the reused frontend keeps working.
type User struct {
	Id          int            `json:"id"`
	Username    string         `json:"username" gorm:"type:varchar(64);uniqueIndex"`
	Password    string         `json:"-" gorm:"not null"` // bcrypt hash, never serialized; responses use dto.UserView
	DisplayName string         `json:"display_name" gorm:"type:varchar(64);index"`
	Role        int            `json:"role" gorm:"type:int;default:1"`
	Status      int            `json:"status" gorm:"type:int;default:1"`
	Email       string         `json:"email" gorm:"type:varchar(128);index"`
	Remark      string         `json:"remark,omitempty" gorm:"type:varchar(255)"`
	Setting     string         `json:"setting" gorm:"type:text"`
	CreatedAt   int64          `json:"created_at" gorm:"autoCreateTime"`
	LastLoginAt int64          `json:"last_login_at" gorm:"default:0"`
	AuthVersion int64          `json:"-" gorm:"type:bigint;not null;default:1"` // bump to invalidate sessions
	DeletedAt   gorm.DeletedAt `json:"-" gorm:"index"`
}

var (
	ErrUserNotFound  = errors.New("用户不存在")
	ErrUsernameTaken = errors.New("用户名已存在")
	ErrLastAdmin     = errors.New("至少要保留一个启用的管理员，不能删除、禁用或降级最后一个管理员")
)

// IsAdminRole reports whether the role has admin rights (admin is a superset of supplier).
func IsAdminRole(role int) bool {
	return role >= constant.RoleAdmin
}

func (u *User) IsAdmin() bool {
	return IsAdminRole(u.Role)
}

func GetUserById(id int) (*User, error) {
	if id <= 0 {
		return nil, ErrUserNotFound
	}
	var user User
	if err := DB.First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

func GetUserByUsername(username string) (*User, error) {
	var user User
	if err := DB.Where("username = ?", strings.TrimSpace(username)).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

// CreateUser hashes the plain password and inserts the user.
func CreateUser(user *User, plainPassword string) error {
	hashed, err := common.Password2Hash(plainPassword)
	if err != nil {
		return err
	}
	user.Password = hashed
	if user.AuthVersion <= 0 {
		user.AuthVersion = 1
	}
	if err := DB.Create(user).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(err.Error(), "duplicate key") {
			return ErrUsernameTaken
		}
		return err
	}
	return nil
}

// UsernameExists also sees soft-deleted rows, because the unique index covers them.
func UsernameExists(username string, exceptId int) (bool, error) {
	var count int64
	err := DB.Unscoped().Model(&User{}).Where("username = ? AND id <> ?", username, exceptId).Count(&count).Error
	return count > 0, err
}

func CountEnabledAdmins() (int64, error) {
	var count int64
	err := DB.Model(&User{}).Where("role >= ? AND status = ?", constant.RoleAdmin, constant.StatusEnabled).Count(&count).Error
	return count, err
}

func CountUserChannels(userId int) (int64, error) {
	var count int64
	err := DB.Model(&Channel{}).Where("owner_id = ?", userId).Count(&count).Error
	return count, err
}

// UpdateUserGuarded applies updates to one user inside a transaction. When the change would leave
// the platform without an enabled admin (keepsAdmin=false for a current enabled admin), it is
// refused with ErrLastAdmin. Enabled admin rows are locked first so two concurrent demotions
// cannot both pass the check.
func UpdateUserGuarded(id int, keepsAdmin bool, updates map[string]any) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := ensureNotLastAdmin(tx, id, keepsAdmin); err != nil {
			return err
		}
		result := tx.Model(&User{}).Where("id = ?", id).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrUserNotFound
		}
		return nil
	})
}

// DeleteUserGuarded hard-deletes a user (so the username can be reused) together with its
// login sessions. The last enabled admin cannot be deleted.
func DeleteUserGuarded(id int) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := ensureNotLastAdmin(tx, id, false); err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", id).Delete(&UserSession{}).Error; err != nil {
			return err
		}
		result := tx.Unscoped().Delete(&User{}, id)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrUserNotFound
		}
		return nil
	})
}

func ensureNotLastAdmin(tx *gorm.DB, id int, keepsAdmin bool) error {
	if keepsAdmin {
		return nil
	}
	var adminIds []int
	err := tx.Model(&User{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("role >= ? AND status = ?", constant.RoleAdmin, constant.StatusEnabled).
		Pluck("id", &adminIds).Error
	if err != nil {
		return err
	}
	isEnabledAdmin := false
	for _, adminId := range adminIds {
		if adminId == id {
			isEnabledAdmin = true
			break
		}
	}
	if isEnabledAdmin && len(adminIds) <= 1 {
		return ErrLastAdmin
	}
	return nil
}

// BumpUserAuthVersion invalidates every login session of the user.
func BumpUserAuthVersion(tx *gorm.DB, id int) error {
	return tx.Model(&User{}).Where("id = ?", id).Update("auth_version", gorm.Expr("auth_version + 1")).Error
}

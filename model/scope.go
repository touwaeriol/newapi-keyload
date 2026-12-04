package model

import "gorm.io/gorm"

// ScopeOwnedBy limits a query on a table with an owner_id column to rows owned by userId.
// Admins (isAdmin) see every row.
func ScopeOwnedBy(userId int, isAdmin bool) func(db *gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if isAdmin {
			return db
		}
		return db.Where("owner_id = ?", userId)
	}
}

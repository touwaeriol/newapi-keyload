package model

import "gorm.io/gorm/clause"

// Option is a system setting key/value pair (new-api style).
type Option struct {
	Key   string `json:"key" gorm:"primaryKey;type:varchar(128)"`
	Value string `json:"value" gorm:"type:text"`
}

func AllOptions() ([]Option, error) {
	var options []Option
	err := DB.Find(&options).Error
	return options, err
}

// SaveOption inserts or overwrites one setting.
func SaveOption(key string, value string) error {
	return DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value"}),
	}).Create(&Option{Key: key, Value: value}).Error
}

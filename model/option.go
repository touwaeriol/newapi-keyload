package model

// Option is a system setting key/value pair (new-api style).
type Option struct {
	Key   string `json:"key" gorm:"primaryKey;type:varchar(128)"`
	Value string `json:"value" gorm:"type:text"`
}

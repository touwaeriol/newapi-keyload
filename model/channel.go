package model

import (
	"database/sql/driver"
	"errors"

	"github.com/touwaeriol/newapi-keyload/common"
)

// Channel is an upstream key uploaded by a supplier (or admin). Fields mirror the main
// fields of new-api's model.Channel so they can be pushed to remote sites unchanged.
// Nullable pointer fields mean "not filled by the supplier" and may be filled by a site template.
type Channel struct {
	Id                 int         `json:"id"`
	Type               int         `json:"type" gorm:"default:0"`
	Key                string      `json:"key" gorm:"not null"`
	OpenAIOrganization *string     `json:"openai_organization"`
	TestModel          *string     `json:"test_model"`
	Status             int         `json:"status" gorm:"default:1"`
	Name               string      `json:"name" gorm:"index"`
	Weight             *uint       `json:"weight"`
	CreatedTime        int64       `json:"created_time" gorm:"bigint"`
	TestTime           int64       `json:"test_time" gorm:"bigint"`
	ResponseTime       int         `json:"response_time"`
	BaseURL            *string     `json:"base_url" gorm:"column:base_url"`
	Other              string      `json:"other"`
	Balance            float64     `json:"balance"`
	BalanceUpdatedTime int64       `json:"balance_updated_time" gorm:"bigint"`
	Models             string      `json:"models"`
	Group              string      `json:"group" gorm:"type:varchar(64)"`
	UsedQuota          int64       `json:"used_quota" gorm:"bigint;default:0"` // sum of remote used quota (sync)
	ModelMapping       *string     `json:"model_mapping" gorm:"type:text"`
	StatusCodeMapping  *string     `json:"status_code_mapping" gorm:"type:varchar(1024)"`
	Priority           *int64      `json:"priority" gorm:"bigint"`
	AutoBan            *int        `json:"auto_ban"`
	OtherInfo          string      `json:"other_info"`
	Tag                *string     `json:"tag" gorm:"index"`
	Setting            *string     `json:"setting" gorm:"type:text"`
	ParamOverride      *string     `json:"param_override" gorm:"type:text"`
	HeaderOverride     *string     `json:"header_override" gorm:"type:text"`
	Remark             *string     `json:"remark" gorm:"type:varchar(255)"`
	ChannelInfo        ChannelInfo `json:"channel_info" gorm:"type:text"`
	OtherSettings      string      `json:"settings" gorm:"column:settings"`

	// keyload specific
	OwnerId      int    `json:"owner_id" gorm:"index;not null;default:0"` // user who owns the channel
	DeleteState  int    `json:"delete_state" gorm:"default:0"`            // constant.ChannelDelete*
	DeleteReason string `json:"delete_reason" gorm:"type:text"`
	DeleteAt     int64  `json:"delete_at" gorm:"bigint;default:0"` // when the current delete started
	UpdatedTime  int64  `json:"updated_time" gorm:"bigint"`
}

// Deleting reports whether the channel is frozen by a pending/partially failed delete.
func (c *Channel) Deleting() bool {
	return c.DeleteState != 0
}

// ChannelInfo is new-api's multi-key info, stored as JSON text.
type ChannelInfo struct {
	IsMultiKey             bool           `json:"is_multi_key"`
	MultiKeySize           int            `json:"multi_key_size"`
	MultiKeyStatusList     map[int]int    `json:"multi_key_status_list"`
	MultiKeyDisabledReason map[int]string `json:"multi_key_disabled_reason,omitempty"`
	MultiKeyDisabledTime   map[int]int64  `json:"multi_key_disabled_time,omitempty"`
	MultiKeyPollingIndex   int            `json:"multi_key_polling_index"`
	MultiKeyMode           string         `json:"multi_key_mode"` // "random" | "polling"
}

func (c ChannelInfo) Value() (driver.Value, error) {
	b, err := common.Marshal(&c)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (c *ChannelInfo) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*c = ChannelInfo{}
		return nil
	case []byte:
		if len(v) == 0 {
			*c = ChannelInfo{}
			return nil
		}
		return common.Unmarshal(v, c)
	case string:
		if v == "" {
			*c = ChannelInfo{}
			return nil
		}
		return common.UnmarshalJsonStr(v, c)
	default:
		return errors.New("unsupported ChannelInfo column type")
	}
}

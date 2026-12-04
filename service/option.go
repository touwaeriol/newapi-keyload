package service

import (
	"errors"
	"fmt"
	"strconv"
	"sync"

	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/model"
)

// Option keys kept from new-api's system settings. Only the four settings sections the platform
// shows are backed (站点与品牌、身份验证、安全与限制、运维); any other key is rejected.
const (
	OptionSystemName             = "SystemName"
	OptionLogo                   = "Logo"
	OptionServerAddress          = "ServerAddress"
	OptionFooter                 = "Footer"
	OptionAbout                  = "About"
	OptionHomePageContent        = "HomePageContent"
	OptionNotice                 = "Notice"
	OptionHeaderNavModules       = "HeaderNavModules"
	OptionSidebarModulesAdmin    = "SidebarModulesAdmin"
	OptionPasswordLoginEnabled   = "PasswordLoginEnabled"
	OptionLoginFailLimitCount    = "LoginFailLimitCount"
	OptionLoginFailLimitMinutes  = "LoginFailLimitWindowMinutes"
	OptionDefaultCollapseSidebar = "DefaultCollapseSidebar"
)

type optionKind int

const (
	optionString optionKind = iota
	optionBool
	optionPositiveInt
)

type optionDef struct {
	def  string
	kind optionKind
}

// optionDefs is the whitelist of settings and their defaults.
var optionDefs = map[string]optionDef{
	// 站点与品牌
	OptionSystemName:          {def: common.SystemName},
	OptionLogo:                {},
	OptionServerAddress:       {},
	OptionFooter:              {},
	OptionAbout:               {},
	OptionHomePageContent:     {},
	OptionNotice:              {},
	OptionHeaderNavModules:    {def: `{"home":false,"console":false,"pricing":{"enabled":false},"rankings":false,"docs":false,"about":false}`},
	OptionSidebarModulesAdmin: {},
	// 身份验证：只有用户名 + 密码登录，这一项固定为开启
	OptionPasswordLoginEnabled: {def: "true", kind: optionBool},
	// 安全与限制：登录失败限流（同一用户名在窗口内失败达到次数后锁定；同一 IP 的上限是它的 4 倍）
	OptionLoginFailLimitCount:   {def: "5", kind: optionPositiveInt},
	OptionLoginFailLimitMinutes: {def: "15", kind: optionPositiveInt},
	// 运维
	OptionDefaultCollapseSidebar: {def: "false", kind: optionBool},
}

var (
	optionMu  sync.RWMutex
	optionMap = map[string]string{}

	ErrOptionUnknown = errors.New("不支持的设置项")
)

// InitOptionMap loads stored settings over the defaults. Unknown stored keys are ignored.
func InitOptionMap() error {
	stored, err := model.AllOptions()
	if err != nil {
		return err
	}
	next := make(map[string]string, len(optionDefs))
	for key, def := range optionDefs {
		next[key] = def.def
	}
	for _, option := range stored {
		if _, ok := optionDefs[option.Key]; ok {
			next[option.Key] = option.Value
		}
	}
	optionMu.Lock()
	optionMap = next
	optionMu.Unlock()
	return nil
}

// AllOptionValues returns a copy of the current settings (whitelisted keys only).
func AllOptionValues() map[string]string {
	optionMu.RLock()
	defer optionMu.RUnlock()
	values := make(map[string]string, len(optionDefs))
	for key, def := range optionDefs {
		value, ok := optionMap[key]
		if !ok {
			value = def.def
		}
		values[key] = value
	}
	return values
}

func GetOption(key string) string {
	optionMu.RLock()
	value, ok := optionMap[key]
	optionMu.RUnlock()
	if ok {
		return value
	}
	return optionDefs[key].def
}

func GetOptionBool(key string) bool {
	value, err := strconv.ParseBool(GetOption(key))
	if err != nil {
		value, _ = strconv.ParseBool(optionDefs[key].def)
	}
	return value
}

func GetOptionInt(key string) int {
	value, err := strconv.Atoi(GetOption(key))
	if err != nil || value <= 0 {
		value, _ = strconv.Atoi(optionDefs[key].def)
	}
	return value
}

// UpdateOption validates and persists one setting, then updates the in-memory copy.
func UpdateOption(key string, value string) error {
	def, ok := optionDefs[key]
	if !ok {
		return fmt.Errorf("%w：%s", ErrOptionUnknown, key)
	}
	switch def.kind {
	case optionBool:
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("%s 需要布尔值", key)
		}
		value = strconv.FormatBool(parsed)
		if key == OptionPasswordLoginEnabled && !parsed {
			return errors.New("用户名 + 密码是唯一的登录方式，不能关闭")
		}
	case optionPositiveInt:
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed <= 0 || parsed > 100000 {
			return fmt.Errorf("%s 需要 1 到 100000 之间的整数", key)
		}
		value = strconv.Itoa(parsed)
	}
	if err := model.SaveOption(key, value); err != nil {
		return err
	}
	optionMu.Lock()
	optionMap[key] = value
	optionMu.Unlock()
	return nil
}

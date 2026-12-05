// Package authz holds the Casbin role model and route policies (model.conf, policy.csv).
package authz

import (
	_ "embed"
	"strings"
	"sync"

	"github.com/casbin/casbin/v2"
	casbinmodel "github.com/casbin/casbin/v2/model"
	stringadapter "github.com/casbin/casbin/v2/persist/string-adapter"
	"github.com/touwaeriol/newapi-keyload/constant"
)

const (
	RoleSupplier = "supplier"
	RoleAdmin    = "admin"
)

var (
	//go:embed model.conf
	modelText string
	//go:embed policy.csv
	policyText string

	enforcerOnce sync.Once
	enforcer     *casbin.SyncedEnforcer
	enforcerErr  error
)

// RoleName maps a numeric user role to its Casbin subject; "" means no role (deny everything).
func RoleName(role int) string {
	switch {
	case role >= constant.RoleAdmin:
		return RoleAdmin
	case role >= constant.RoleSupplier:
		return RoleSupplier
	default:
		return ""
	}
}

// Enforcer returns the process-wide enforcer built from the embedded model and policy.
func Enforcer() (*casbin.SyncedEnforcer, error) {
	enforcerOnce.Do(func() {
		m, err := casbinmodel.NewModelFromString(modelText)
		if err != nil {
			enforcerErr = err
			return
		}
		var lines []string
		for _, line := range strings.Split(policyText, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			lines = append(lines, line)
		}
		enforcer, enforcerErr = casbin.NewSyncedEnforcer(m, stringadapter.NewAdapter(strings.Join(lines, "\n")))
	})
	return enforcer, enforcerErr
}

// Allowed reports whether a user with the given numeric role may call method on path.
func Allowed(role int, path string, method string) (bool, error) {
	subject := RoleName(role)
	if subject == "" {
		return false, nil
	}
	e, err := Enforcer()
	if err != nil {
		return false, err
	}
	return e.Enforce(subject, path, method)
}

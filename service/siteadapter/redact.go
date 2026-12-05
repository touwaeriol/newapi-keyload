package siteadapter

import (
	"strings"

	"github.com/touwaeriol/newapi-keyload/common"
)

// maxSummaryBytes bounds stored request/response bodies.
const maxSummaryBytes = 4096

// sensitiveJSONKeys are masked wherever they appear in a JSON body (case-insensitive).
var sensitiveJSONKeys = map[string]struct{}{
	"key":           {},
	"keys":          {},
	"password":      {},
	"access_token":  {},
	"refresh_token": {},
	"token":         {},
	"api_key":       {},
	"secret":        {},
	"credential":    {},
	"authorization": {},
	"cookie":        {},
	"session":       {},
}

// redactBody masks sensitive JSON fields and any known secret literal, then truncates.
func redactBody(body []byte, secrets []string) string {
	if len(body) == 0 {
		return ""
	}
	text := string(body)
	var v any
	if err := common.Unmarshal(body, &v); err == nil {
		if b, err := common.Marshal(redactValue(v)); err == nil {
			text = string(b)
		}
	}
	text = redactLiterals(text, secrets)
	if len(text) > maxSummaryBytes {
		text = text[:maxSummaryBytes] + "…(truncated)"
	}
	return text
}

func redactValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if strings.EqualFold(k, "password") {
				// unlike a key, a password's prefix/suffix tells nothing useful: hide it completely
				if val != nil {
					t[k] = "********"
				}
				continue
			}
			if _, ok := sensitiveJSONKeys[strings.ToLower(k)]; ok {
				t[k] = maskAny(val)
				continue
			}
			t[k] = redactValue(val)
		}
		return t
	case []any:
		for i := range t {
			t[i] = redactValue(t[i])
		}
		return t
	default:
		return v
	}
}

func maskAny(v any) any {
	switch t := v.(type) {
	case string:
		return maskMultiline(t)
	case nil:
		return nil
	case map[string]any, []any:
		return "****"
	default:
		return v
	}
}

// maskMultiline masks each key of a newline separated key list separately.
func maskMultiline(s string) string {
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			lines[i] = common.MaskSecret(strings.TrimSpace(line))
		}
	}
	return strings.Join(lines, "\n")
}

func redactLiterals(text string, secrets []string) string {
	for _, s := range secrets {
		if len(s) >= 4 {
			text = strings.ReplaceAll(text, s, common.MaskSecret(s))
		}
	}
	return text
}

// redactHeader masks credential headers.
func redactHeader(name, value string) string {
	switch strings.ToLower(name) {
	case "authorization":
		if strings.HasPrefix(value, "Bearer ") {
			return "Bearer " + common.MaskSecret(strings.TrimPrefix(value, "Bearer "))
		}
		return common.MaskSecret(value)
	case "cookie", "set-cookie":
		parts := strings.Split(value, ";")
		for i, p := range parts {
			name, val, ok := strings.Cut(strings.TrimSpace(p), "=")
			if ok {
				parts[i] = name + "=" + common.MaskSecret(val)
			}
		}
		return strings.Join(parts, "; ")
	}
	return value
}

// Package baseurlrule implements the site base_url rule language. It must behave exactly like
// web/src/features/kd/base-url-rule.ts; both sides run testdata/base_url_rule_cases.json.
//
// Grammar (no parentheses; && binds tighter than ||):
//
//	rule := and ( "||" and )*
//	and  := cond ( "&&" cond )*
//	cond := "base_url" ( "==" | "!=" ) ( "null" | STRING )
//	      | "base_url" "not"? "in" "[" STRING ( "," STRING )* "]"
//	      | "base_url" "matches" STRING        (JavaScript (ECMAScript) regular expression)
//	      | "true"
//
// STRING is double-quoted. An empty / whitespace base_url counts as null. Values are compared
// after trimming spaces and trailing slashes. An empty rule means DefaultRule.
package baseurlrule

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/dlclark/regexp2"
	"github.com/touwaeriol/newapi-keyload/constant"
)

// DefaultRule applies when a site leaves the rule of an accepted channel type empty.
const DefaultRule = constant.DefaultBaseURLRule

// regexTimeout bounds a single regex match so a pathological pattern cannot stall the push engine.
const regexTimeout = 100 * time.Millisecond

// Rule is a compiled base_url rule.
type Rule struct {
	source string
	or     [][]cond // OR of AND groups
}

type cond func(v *string) bool

// Source returns the effective rule text (DefaultRule for an empty input).
func (r *Rule) Source() string {
	return r.source
}

// Eval reports whether baseURL satisfies the rule. nil, "" and whitespace all mean "not set".
func (r *Rule) Eval(baseURL *string) bool {
	v := Normalize(baseURL)
	for _, group := range r.or {
		matched := true
		for _, c := range group {
			if !c(v) {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// Normalize trims spaces and trailing slashes; an empty result becomes nil.
func Normalize(v *string) *string {
	if v == nil {
		return nil
	}
	s := strings.TrimRight(strings.TrimSpace(*v), "/")
	if s == "" {
		return nil
	}
	return &s
}

func normalizeString(s string) *string {
	return Normalize(&s)
}

// Parse compiles a rule. Syntax error messages equal the zh.json translation of the frontend's
// i18n issue (checked by the shared case table).
func Parse(rule string) (*Rule, error) {
	src := strings.TrimSpace(rule)
	if src == "" {
		src = DefaultRule
	}
	toks, err := tokenize(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	or, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	return &Rule{source: src, or: or}, nil
}

// Validate returns nil when the rule is syntactically valid.
func Validate(rule string) error {
	_, err := Parse(rule)
	return err
}

// Check parses the rule and evaluates it against baseURL in one step.
func Check(rule string, baseURL *string) (bool, error) {
	r, err := Parse(rule)
	if err != nil {
		return false, err
	}
	return r.Eval(baseURL), nil
}

type tokKind int

const (
	tokIdent tokKind = iota
	tokString
	tokOp
	tokPunct
)

type token struct {
	kind tokKind
	v    string
}

func tokenize(src string) ([]token, error) {
	runes := []rune(src)
	out := make([]token, 0, 8)
	i := 0
	for i < len(runes) {
		c := runes[i]
		if unicode.IsSpace(c) {
			i++
			continue
		}
		if c == '"' {
			var sb strings.Builder
			j := i + 1
			for j < len(runes) && runes[j] != '"' {
				if runes[j] == '\\' && j+1 < len(runes) {
					// keep escapes verbatim (regex escapes such as \. must survive); \" becomes " below
					sb.WriteRune(runes[j])
					sb.WriteRune(runes[j+1])
					j += 2
					continue
				}
				sb.WriteRune(runes[j])
				j++
			}
			if j >= len(runes) {
				return nil, errors.New("字符串缺少结束引号")
			}
			out = append(out, token{kind: tokString, v: strings.ReplaceAll(sb.String(), `\"`, `"`)})
			i = j + 1
			continue
		}
		if i+1 < len(runes) {
			two := string(runes[i : i+2])
			if two == "==" || two == "!=" || two == "&&" || two == "||" {
				out = append(out, token{kind: tokOp, v: two})
				i += 2
				continue
			}
		}
		if c == '[' || c == ']' || c == ',' {
			out = append(out, token{kind: tokPunct, v: string(c)})
			i++
			continue
		}
		if isIdentStart(c) {
			j := i + 1
			for j < len(runes) && (isIdentStart(runes[j]) || (runes[j] >= '0' && runes[j] <= '9')) {
				j++
			}
			out = append(out, token{kind: tokIdent, v: string(runes[i:j])})
			i = j
			continue
		}
		return nil, fmt.Errorf("无法识别的字符「%c」", c)
	}
	return out, nil
}

func isIdentStart(c rune) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

type parser struct {
	toks []token
	p    int
}

func (p *parser) peek() *token {
	if p.p < len(p.toks) {
		return &p.toks[p.p]
	}
	return nil
}

func (p *parser) take() *token {
	t := p.peek()
	if t != nil {
		p.p++
	}
	return t
}

func (p *parser) peekIs(kind tokKind, v string) bool {
	t := p.peek()
	return t != nil && t.kind == kind && t.v == v
}

func (p *parser) expect(kind tokKind, v string) (*token, error) {
	t := p.take()
	if t == nil || t.kind != kind || (v != "" && t.v != v) {
		if v == "" {
			return nil, errors.New("此处应为带引号的字符串")
		}
		return nil, fmt.Errorf("此处应为 %s", v)
	}
	return t, nil
}

func (p *parser) parseOr() ([][]cond, error) {
	first, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	groups := [][]cond{first}
	for p.peekIs(tokOp, "||") {
		p.take()
		group, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	if t := p.peek(); t != nil {
		return nil, fmt.Errorf("多余的内容「%s」", t.v)
	}
	return groups, nil
}

func (p *parser) parseAnd() ([]cond, error) {
	first, err := p.parseCond()
	if err != nil {
		return nil, err
	}
	conds := []cond{first}
	for p.peekIs(tokOp, "&&") {
		p.take()
		c, err := p.parseCond()
		if err != nil {
			return nil, err
		}
		conds = append(conds, c)
	}
	return conds, nil
}

func (p *parser) parseStrList() ([]string, error) {
	if _, err := p.expect(tokPunct, "["); err != nil {
		return nil, err
	}
	list := make([]string, 0, 4)
	for {
		s, err := p.expect(tokString, "")
		if err != nil {
			return nil, err
		}
		if n := normalizeString(s.v); n != nil {
			list = append(list, *n)
		} else {
			list = append(list, "")
		}
		if !p.peekIs(tokPunct, ",") {
			break
		}
		p.take()
	}
	if _, err := p.expect(tokPunct, "]"); err != nil {
		return nil, err
	}
	return list, nil
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func (p *parser) parseCond() (cond, error) {
	k := p.take()
	if k == nil {
		return nil, errors.New("表达式不完整")
	}
	if k.kind == tokIdent && k.v == "true" {
		return func(*string) bool { return true }, nil
	}
	if k.kind != tokIdent || k.v != "base_url" {
		return nil, errors.New("条件必须以 base_url 开头")
	}
	op := p.take()
	if op == nil {
		return nil, errors.New("base_url 后面缺少运算符")
	}
	switch {
	case op.kind == tokOp && (op.v == "==" || op.v == "!="):
		r := p.take()
		if r == nil {
			return nil, errors.New("缺少比较值")
		}
		var eq cond
		switch {
		case r.kind == tokIdent && r.v == "null":
			eq = func(v *string) bool { return v == nil }
		case r.kind == tokString:
			want := normalizeString(r.v)
			eq = func(v *string) bool {
				if want == nil || v == nil {
					return want == nil && v == nil
				}
				return *v == *want
			}
		default:
			return nil, errors.New("比较值应为 null 或带引号的字符串")
		}
		if op.v == "==" {
			return eq, nil
		}
		return func(v *string) bool { return !eq(v) }, nil
	case op.kind == tokIdent && op.v == "not":
		if _, err := p.expect(tokIdent, "in"); err != nil {
			return nil, err
		}
		list, err := p.parseStrList()
		if err != nil {
			return nil, err
		}
		return func(v *string) bool { return v == nil || !contains(list, *v) }, nil
	case op.kind == tokIdent && op.v == "in":
		list, err := p.parseStrList()
		if err != nil {
			return nil, err
		}
		return func(v *string) bool { return v != nil && contains(list, *v) }, nil
	case op.kind == tokIdent && op.v == "matches":
		s, err := p.expect(tokString, "")
		if err != nil {
			return nil, err
		}
		re, err := regexp2.Compile(s.v, regexp2.ECMAScript)
		if err != nil {
			return nil, fmt.Errorf("正则表达式无效：%s", s.v)
		}
		re.MatchTimeout = regexTimeout
		return func(v *string) bool {
			if v == nil {
				return false
			}
			ok, err := re.MatchString(*v)
			return err == nil && ok
		}, nil
	}
	return nil, fmt.Errorf("不支持的运算符「%s」", op.v)
}

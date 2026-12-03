// Package scim implements the protocol-level parts of SCIM 2.0 (RFC 7643
// and RFC 7644) that do not depend on Plenum's storage: the filter
// language, PATCH attribute paths, error documents and the fixed
// discovery resources.
package scim

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Limits on filters (they come from the network).
const (
	MaxFilterLength = 2048
	maxFilterDepth  = 16
	maxFilterTerms  = 64
)

// ErrInvalidFilter is wrapped by every filter syntax error.
var ErrInvalidFilter = errors.New("invalid filter")

// Expr is a parsed filter expression.
type Expr interface {
	// Match reports whether a resource (decoded JSON object) matches.
	Match(resource map[string]any) bool
}

type token struct {
	kind byte // '(' ')' '[' ']' 's' (string) 'w' (word)
	text string
}

func tokenize(s string) ([]token, error) {
	var out []token
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '(' || c == ')' || c == '[' || c == ']':
			out = append(out, token{kind: c})
			i++
		case c == '"':
			j := i + 1
			for ; j < len(s); j++ {
				if s[j] == '\\' {
					j++
					continue
				}
				if s[j] == '"' {
					break
				}
			}
			if j >= len(s) {
				return nil, fmt.Errorf("%w: unterminated string", ErrInvalidFilter)
			}
			var v string
			if err := json.Unmarshal([]byte(s[i:j+1]), &v); err != nil {
				return nil, fmt.Errorf("%w: bad string literal", ErrInvalidFilter)
			}
			out = append(out, token{kind: 's', text: v})
			i = j + 1
		default:
			j := i
			for j < len(s) && !strings.ContainsRune(" \t\r\n()[]\"", rune(s[j])) {
				j++
			}
			out = append(out, token{kind: 'w', text: s[i:j]})
			i = j
		}
	}
	return out, nil
}

type parser struct {
	toks  []token
	pos   int
	depth int
	terms int
}

func (p *parser) peek() *token {
	if p.pos < len(p.toks) {
		return &p.toks[p.pos]
	}
	return nil
}

func (p *parser) word(w string) bool {
	t := p.peek()
	if t != nil && t.kind == 'w' && strings.EqualFold(t.text, w) {
		p.pos++
		return true
	}
	return false
}

func (p *parser) expect(kind byte) error {
	t := p.peek()
	if t == nil || t.kind != kind {
		return fmt.Errorf("%w: expected %q", ErrInvalidFilter, kind)
	}
	p.pos++
	return nil
}

// ParseFilter parses a SCIM filter expression.
func ParseFilter(s string) (Expr, error) {
	if len(s) > MaxFilterLength {
		return nil, fmt.Errorf("%w: too long", ErrInvalidFilter)
	}
	toks, err := tokenize(s)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	e, err := p.or()
	if err != nil {
		return nil, err
	}
	if p.pos != len(p.toks) {
		return nil, fmt.Errorf("%w: unexpected %q", ErrInvalidFilter, p.toks[p.pos].text)
	}
	return e, nil
}

func (p *parser) or() (Expr, error) {
	l, err := p.and()
	if err != nil {
		return nil, err
	}
	for p.word("or") {
		r, err := p.and()
		if err != nil {
			return nil, err
		}
		l = orExpr{l, r}
	}
	return l, nil
}

func (p *parser) and() (Expr, error) {
	l, err := p.unary()
	if err != nil {
		return nil, err
	}
	for p.word("and") {
		r, err := p.unary()
		if err != nil {
			return nil, err
		}
		l = andExpr{l, r}
	}
	return l, nil
}

func (p *parser) unary() (Expr, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxFilterDepth {
		return nil, fmt.Errorf("%w: nested too deeply", ErrInvalidFilter)
	}
	if p.word("not") {
		if err := p.expect('('); err != nil {
			return nil, err
		}
		e, err := p.or()
		if err != nil {
			return nil, err
		}
		if err := p.expect(')'); err != nil {
			return nil, err
		}
		return notExpr{e}, nil
	}
	if t := p.peek(); t != nil && t.kind == '(' {
		p.pos++
		e, err := p.or()
		if err != nil {
			return nil, err
		}
		return e, p.expect(')')
	}
	return p.attrExp()
}

var compareOps = map[string]bool{"eq": true, "ne": true, "co": true, "sw": true, "ew": true, "gt": true, "ge": true, "lt": true, "le": true}

func (p *parser) attrExp() (Expr, error) {
	p.terms++
	if p.terms > maxFilterTerms {
		return nil, fmt.Errorf("%w: too many terms", ErrInvalidFilter)
	}
	t := p.peek()
	if t == nil || t.kind != 'w' {
		return nil, fmt.Errorf("%w: expected an attribute", ErrInvalidFilter)
	}
	p.pos++
	path, err := splitAttr(t.text)
	if err != nil {
		return nil, err
	}
	if nt := p.peek(); nt != nil && nt.kind == '[' {
		// valuePath: attr[filter] optionally followed by .sub op value
		if len(path) != 1 {
			return nil, fmt.Errorf("%w: value filter on a sub-attribute", ErrInvalidFilter)
		}
		p.pos++
		inner, err := p.or()
		if err != nil {
			return nil, err
		}
		if err := p.expect(']'); err != nil {
			return nil, err
		}
		vp := valuePath{attr: path[0], filter: inner}
		// Entra ID sends emails[type eq "work"].value eq "x": the ".value"
		// is glued to the closing bracket.
		if nt := p.peek(); nt != nil && nt.kind == 'w' && strings.HasPrefix(nt.text, ".") {
			p.pos++
			sub := strings.ToLower(strings.TrimPrefix(nt.text, "."))
			if !validName(sub) {
				return nil, fmt.Errorf("%w: bad sub-attribute", ErrInvalidFilter)
			}
			op, val, err := p.comparison()
			if err != nil {
				return nil, err
			}
			vp.sub, vp.cmp = sub, &compare{path: []string{sub}, op: op, value: val}
		}
		return vp, nil
	}
	op, val, err := p.comparison()
	if err != nil {
		return nil, err
	}
	if op == "pr" {
		return present{path}, nil
	}
	return compare{path: path, op: op, value: val}, nil
}

func (p *parser) comparison() (string, any, error) {
	t := p.peek()
	if t == nil || t.kind != 'w' {
		return "", nil, fmt.Errorf("%w: expected an operator", ErrInvalidFilter)
	}
	op := strings.ToLower(t.text)
	p.pos++
	if op == "pr" {
		return op, nil, nil
	}
	if !compareOps[op] {
		return "", nil, fmt.Errorf("%w: unknown operator %q", ErrInvalidFilter, t.text)
	}
	v := p.peek()
	if v == nil {
		return "", nil, fmt.Errorf("%w: missing value", ErrInvalidFilter)
	}
	p.pos++
	switch {
	case v.kind == 's':
		return op, v.text, nil
	case v.kind == 'w' && v.text == "true":
		return op, true, nil
	case v.kind == 'w' && v.text == "false":
		return op, false, nil
	case v.kind == 'w' && v.text == "null":
		return op, nil, nil
	case v.kind == 'w':
		f, err := strconv.ParseFloat(v.text, 64)
		if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
			return "", nil, fmt.Errorf("%w: bad value %q", ErrInvalidFilter, v.text)
		}
		return op, f, nil
	}
	return "", nil, fmt.Errorf("%w: bad value", ErrInvalidFilter)
}

func validName(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '$') {
			return false
		}
	}
	return true
}

// Core schema URNs whose attributes live at the top level.
var coreSchemas = []string{
	"urn:ietf:params:scim:schemas:core:2.0:user",
	"urn:ietf:params:scim:schemas:core:2.0:group",
}

// splitAttr splits "name.givenName" or a URN-qualified path into
// lower-cased parts. Extension attributes keep their URN as first part.
func splitAttr(s string) ([]string, error) {
	low := strings.ToLower(s)
	var prefix []string
	if strings.HasPrefix(low, "urn:") {
		i := strings.LastIndexByte(low, ':')
		urn, rest := low[:i], low[i+1:]
		core := false
		for _, c := range coreSchemas {
			if urn == c {
				core = true
			}
		}
		if !core {
			prefix = []string{urn}
		}
		low = rest
	}
	parts := strings.Split(low, ".")
	if len(parts) > 2 {
		return nil, fmt.Errorf("%w: attribute path %q too deep", ErrInvalidFilter, s)
	}
	for _, p := range parts {
		if !validName(p) {
			return nil, fmt.Errorf("%w: bad attribute %q", ErrInvalidFilter, s)
		}
	}
	return append(prefix, parts...), nil
}

type andExpr struct{ l, r Expr }
type orExpr struct{ l, r Expr }
type notExpr struct{ e Expr }
type present struct{ path []string }
type compare struct {
	path  []string
	op    string
	value any
}
type valuePath struct {
	attr   string
	filter Expr
	sub    string
	cmp    *compare
}

func (e andExpr) Match(r map[string]any) bool { return e.l.Match(r) && e.r.Match(r) }
func (e orExpr) Match(r map[string]any) bool  { return e.l.Match(r) || e.r.Match(r) }
func (e notExpr) Match(r map[string]any) bool { return !e.e.Match(r) }

// lookup returns the values at path (flattening multi-valued attributes;
// a complex multi-valued attribute without sub-attribute yields its
// "value" sub-attributes).
func lookup(r map[string]any, path []string) []any {
	var cur []any = []any{r}
	for _, part := range path {
		var next []any
		for _, c := range cur {
			m, ok := c.(map[string]any)
			if !ok {
				continue
			}
			v, ok := getFold(m, part)
			if !ok || v == nil {
				continue
			}
			if arr, ok := v.([]any); ok {
				next = append(next, arr...)
			} else {
				next = append(next, v)
			}
		}
		cur = next
	}
	var out []any
	for _, c := range cur {
		if m, ok := c.(map[string]any); ok {
			if v, ok := getFold(m, "value"); ok && v != nil {
				out = append(out, v)
			}
			continue
		}
		out = append(out, c)
	}
	return out
}

func getFold(m map[string]any, k string) (any, bool) {
	if v, ok := m[k]; ok {
		return v, true
	}
	for mk, v := range m {
		if strings.EqualFold(mk, k) {
			return v, true
		}
	}
	return nil, false
}

func (e present) Match(r map[string]any) bool {
	for _, v := range lookup(r, e.path) {
		if s, ok := v.(string); !ok || s != "" {
			return true
		}
	}
	return false
}

// caseExact attributes compare case-sensitively (RFC 7643: id,
// externalId and meta.version).
func caseExact(path []string) bool {
	last := path[len(path)-1]
	return last == "id" || last == "externalid" || last == "version"
}

func (e compare) Match(r map[string]any) bool {
	vals := lookup(r, e.path)
	if e.value == nil {
		// "eq null" means absent; "ne null" means present.
		return (len(vals) == 0) == (e.op == "eq")
	}
	for _, v := range vals {
		if e.one(v) {
			return true
		}
	}
	return e.op == "ne" && len(vals) == 0
}

func (e compare) one(v any) bool {
	switch want := e.value.(type) {
	case bool:
		got, ok := v.(bool)
		if !ok {
			return false
		}
		switch e.op {
		case "eq":
			return got == want
		case "ne":
			return got != want
		}
		return false
	case float64:
		got, ok := v.(float64)
		if !ok {
			return false
		}
		return cmpOrdered(e.op, got, want)
	case string:
		got, ok := v.(string)
		if !ok {
			return false
		}
		if !caseExact(e.path) {
			got, want = strings.ToLower(got), strings.ToLower(want)
		}
		switch e.op {
		case "co":
			return strings.Contains(got, want)
		case "sw":
			return strings.HasPrefix(got, want)
		case "ew":
			return strings.HasSuffix(got, want)
		}
		return cmpOrdered(e.op, got, want)
	}
	return false
}

func cmpOrdered[T string | float64](op string, a, b T) bool {
	switch op {
	case "eq":
		return a == b
	case "ne":
		return a != b
	case "gt":
		return a > b
	case "ge":
		return a >= b
	case "lt":
		return a < b
	case "le":
		return a <= b
	}
	return false
}

func (e valuePath) Match(r map[string]any) bool {
	v, ok := getFold(r, e.attr)
	if !ok {
		return false
	}
	arr, ok := v.([]any)
	if !ok {
		arr = []any{v}
	}
	for _, el := range arr {
		m, ok := el.(map[string]any)
		if !ok || !e.filter.Match(m) {
			continue
		}
		if e.cmp == nil || e.cmp.Match(m) {
			return true
		}
	}
	return false
}

// MatchElement reports whether one element of a multi-valued attribute
// matches a value filter (used by PATCH paths such as members[value eq
// "x"]).
func MatchElement(e Expr, element map[string]any) bool { return e.Match(element) }

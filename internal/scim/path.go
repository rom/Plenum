package scim

import (
	"fmt"
	"strings"
)

// Path is a PATCH attribute path: attr[filter].sub (RFC 7644 3.5.2).
type Path struct {
	// URN is the lower-cased extension schema of the attribute ("" for
	// core attributes).
	URN string
	// Attr is the lower-cased top-level attribute name.
	Attr string
	// Filter selects elements of a multi-valued attribute (optional).
	Filter Expr
	// Sub is the lower-cased sub-attribute (optional).
	Sub string
}

// String renders the path for error messages.
func (p *Path) String() string {
	s := p.Attr
	if p.URN != "" {
		s = p.URN + ":" + s
	}
	if p.Filter != nil {
		s += "[…]"
	}
	if p.Sub != "" {
		s += "." + p.Sub
	}
	return s
}

// ParsePath parses a PATCH path. Errors wrap ErrInvalidPath.
func ParsePath(s string) (*Path, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > MaxFilterLength {
		return nil, fmt.Errorf("%w: empty or too long", ErrInvalidPath)
	}
	p := &Path{}
	attrPart, rest := s, ""
	if i := strings.IndexByte(s, '['); i >= 0 {
		j := strings.LastIndexByte(s, ']')
		if j < i {
			return nil, fmt.Errorf("%w: unbalanced brackets", ErrInvalidPath)
		}
		f, err := ParseFilter(s[i+1 : j])
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidPath, err)
		}
		p.Filter = f
		attrPart, rest = s[:i], s[j+1:]
		if rest != "" {
			if !strings.HasPrefix(rest, ".") || !validName(rest[1:]) {
				return nil, fmt.Errorf("%w: bad sub-attribute", ErrInvalidPath)
			}
			p.Sub = strings.ToLower(rest[1:])
		}
	}
	parts, err := splitAttr(attrPart)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPath, err)
	}
	if len(parts) > 0 && strings.HasPrefix(parts[0], "urn:") {
		p.URN, parts = parts[0], parts[1:]
	}
	switch {
	case len(parts) == 1:
		p.Attr = parts[0]
	case len(parts) == 2 && p.Filter == nil:
		p.Attr, p.Sub = parts[0], parts[1]
	default:
		return nil, fmt.Errorf("%w: unsupported path %q", ErrInvalidPath, s)
	}
	return p, nil
}

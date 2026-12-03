package scim

import (
	"errors"
	"strconv"
)

// Schema and message URNs.
const (
	SchemaUser         = "urn:ietf:params:scim:schemas:core:2.0:User"
	SchemaGroup        = "urn:ietf:params:scim:schemas:core:2.0:Group"
	SchemaListResponse = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	SchemaPatchOp      = "urn:ietf:params:scim:api:messages:2.0:PatchOp"
	SchemaError        = "urn:ietf:params:scim:api:messages:2.0:Error"
	SchemaSPConfig     = "urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"
	SchemaResourceType = "urn:ietf:params:scim:schemas:core:2.0:ResourceType"
	SchemaSchema       = "urn:ietf:params:scim:schemas:core:2.0:Schema"
	// ContentType is the SCIM media type.
	ContentType = "application/scim+json"
	// MaxResults is the largest page served.
	MaxResults = 200
)

// ErrInvalidPath is wrapped by PATCH path syntax errors.
var ErrInvalidPath = errors.New("invalid path")

// Error is a SCIM error response (RFC 7644 3.12).
type Error struct {
	Status int
	Type   string // scimType, may be empty
	Detail string
}

func (e *Error) Error() string { return e.Detail }

// NewError builds an Error.
func NewError(status int, scimType, detail string) *Error {
	return &Error{Status: status, Type: scimType, Detail: detail}
}

// Document renders the error body.
func (e *Error) Document() map[string]any {
	d := map[string]any{"schemas": []string{SchemaError}, "status": strconv.Itoa(e.Status), "detail": e.Detail}
	if e.Type != "" {
		d["scimType"] = e.Type
	}
	return d
}

// ServiceProviderConfig describes what this server supports.
func ServiceProviderConfig(base string) map[string]any {
	return map[string]any{
		"schemas":          []string{SchemaSPConfig},
		"documentationUri": "https://github.com/rom/plenum/blob/main/docs/API.md",
		"patch":            map[string]any{"supported": true},
		"bulk":             map[string]any{"supported": false, "maxOperations": 0, "maxPayloadSize": 0},
		"filter":           map[string]any{"supported": true, "maxResults": MaxResults},
		"changePassword":   map[string]any{"supported": false},
		"sort":             map[string]any{"supported": false},
		"etag":             map[string]any{"supported": false},
		"authenticationSchemes": []map[string]any{{
			"type": "oauthbearertoken", "name": "Bearer token", "primary": true,
			"description": "A static bearer token configured in scim.tokens.",
		}},
		"meta": map[string]any{"resourceType": "ServiceProviderConfig", "location": base + "/ServiceProviderConfig"},
	}
}

// ResourceTypes lists the User and Group resource types.
func ResourceTypes(base string) []map[string]any {
	return []map[string]any{
		{"schemas": []string{SchemaResourceType}, "id": "User", "name": "User", "endpoint": "/Users",
			"description": "Plenum operator account", "schema": SchemaUser,
			"meta": map[string]any{"resourceType": "ResourceType", "location": base + "/ResourceTypes/User"}},
		{"schemas": []string{SchemaResourceType}, "id": "Group", "name": "Group", "endpoint": "/Groups",
			"description": "Group of operators, mapped to Plenum roles", "schema": SchemaGroup,
			"meta": map[string]any{"resourceType": "ResourceType", "location": base + "/ResourceTypes/Group"}},
	}
}

func attrDef(name, typ string, extra map[string]any) map[string]any {
	d := map[string]any{"name": name, "type": typ, "multiValued": false, "required": false, "caseExact": false,
		"mutability": "readWrite", "returned": "default", "uniqueness": "none", "description": name}
	for k, v := range extra {
		d[k] = v
	}
	return d
}

// Schemas describes the supported attributes of User and Group.
func Schemas(base string) []map[string]any {
	sub := func(names ...string) []map[string]any {
		var out []map[string]any
		for _, n := range names {
			out = append(out, attrDef(n, "string", nil))
		}
		return out
	}
	user := map[string]any{
		"schemas": []string{SchemaSchema}, "id": SchemaUser, "name": "User", "description": "User account",
		"attributes": []map[string]any{
			attrDef("userName", "string", map[string]any{"required": true, "uniqueness": "server"}),
			attrDef("externalId", "string", map[string]any{"caseExact": true}),
			attrDef("name", "complex", map[string]any{"subAttributes": sub("formatted", "givenName", "familyName")}),
			attrDef("displayName", "string", nil),
			attrDef("active", "boolean", nil),
			attrDef("emails", "complex", map[string]any{"multiValued": true, "subAttributes": append(sub("value", "type"),
				attrDef("primary", "boolean", nil))}),
			attrDef("groups", "complex", map[string]any{"multiValued": true, "mutability": "readOnly",
				"subAttributes": sub("value", "$ref", "display")}),
			attrDef("roles", "complex", map[string]any{"multiValued": true, "mutability": "readOnly",
				"subAttributes": sub("value")}),
		},
		"meta": map[string]any{"resourceType": "Schema", "location": base + "/Schemas/" + SchemaUser},
	}
	group := map[string]any{
		"schemas": []string{SchemaSchema}, "id": SchemaGroup, "name": "Group", "description": "Group",
		"attributes": []map[string]any{
			attrDef("displayName", "string", map[string]any{"required": true, "uniqueness": "server"}),
			attrDef("externalId", "string", map[string]any{"caseExact": true}),
			attrDef("members", "complex", map[string]any{"multiValued": true, "subAttributes": sub("value", "$ref", "display")}),
		},
		"meta": map[string]any{"resourceType": "Schema", "location": base + "/Schemas/" + SchemaGroup},
	}
	return []map[string]any{user, group}
}

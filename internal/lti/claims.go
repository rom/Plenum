// Package lti implements the protocol side of LTI 1.3 and LTI Advantage
// for Plenum as a tool: the 1EdTech security framework (OIDC third-party
// initiated login, id_token validation against the platform's JWKS), deep
// linking responses, the tool's signing keys and JWKS, and the service
// clients for Assignment and Grade Services (AGS) and Names and Role
// Provisioning Services (NRPS).
//
// The package knows nothing about Plenum's database or HTTP routes; the
// server package wires it to registrations, presentations and accounts.
// JWTs are parsed and signed with go-jose; id_token validation uses
// go-oidc's verifier (issuer, audience, expiry, algorithm) with the LTI
// checks on top.
package lti

import (
	"strings"
)

// LTI versions and message types.
const (
	Version              = "1.3.0"
	MsgResourceLink      = "LtiResourceLinkRequest"
	MsgDeepLinking       = "LtiDeepLinkingRequest"
	MsgDeepLinkingResult = "LtiDeepLinkingResponse"
)

// Claim names of the LTI core, deep linking, AGS and NRPS specifications.
const (
	claimPrefix           = "https://purl.imsglobal.org/spec/lti/claim/"
	ClaimMessageType      = claimPrefix + "message_type"
	ClaimVersion          = claimPrefix + "version"
	ClaimDeploymentID     = claimPrefix + "deployment_id"
	ClaimTargetLinkURI    = claimPrefix + "target_link_uri"
	ClaimResourceLink     = claimPrefix + "resource_link"
	ClaimRoles            = claimPrefix + "roles"
	ClaimContext          = claimPrefix + "context"
	ClaimCustom           = claimPrefix + "custom"
	ClaimLaunchPresent    = claimPrefix + "launch_presentation"
	ClaimToolPlatform     = claimPrefix + "tool_platform"
	ClaimAGS              = "https://purl.imsglobal.org/spec/lti-ags/claim/endpoint"
	ClaimNRPS             = "https://purl.imsglobal.org/spec/lti-nrps/claim/namesroleservice"
	ClaimDeepLinkSettings = "https://purl.imsglobal.org/spec/lti-dl/claim/deep_linking_settings"
	ClaimDLContentItems   = "https://purl.imsglobal.org/spec/lti-dl/claim/content_items"
	ClaimDLData           = "https://purl.imsglobal.org/spec/lti-dl/claim/data"
	ClaimDLMessage        = "https://purl.imsglobal.org/spec/lti-dl/claim/msg"
)

// OAuth 2 scopes of the services.
const (
	ScopeLineItem         = "https://purl.imsglobal.org/spec/lti-ags/scope/lineitem"
	ScopeLineItemReadOnly = "https://purl.imsglobal.org/spec/lti-ags/scope/lineitem.readonly"
	ScopeResultReadOnly   = "https://purl.imsglobal.org/spec/lti-ags/scope/result.readonly"
	ScopeScore            = "https://purl.imsglobal.org/spec/lti-ags/scope/score"
	ScopeNRPS             = "https://purl.imsglobal.org/spec/lti-nrps/scope/contextmembership.readonly"
)

// Role URIs (LIS v2 context membership roles).
const (
	roleBase          = "http://purl.imsglobal.org/vocab/lis/v2/membership#"
	RoleInstructor    = roleBase + "Instructor"
	RoleLearner       = roleBase + "Learner"
	RoleContentDev    = roleBase + "ContentDeveloper"
	RoleCtxAdmin      = roleBase + "Administrator"
	RoleMentor        = roleBase + "Mentor"
	roleTAPrefix      = "http://purl.imsglobal.org/vocab/lis/v2/membership/Instructor#"
	RoleTeachingAsst  = roleTAPrefix + "TeachingAssistant"
	roleLearnerPrefix = "http://purl.imsglobal.org/vocab/lis/v2/membership/Learner#"
)

// ResourceLink is the resource_link claim.
type ResourceLink struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
}

// Context is the context (course) claim.
type Context struct {
	ID    string `json:"id"`
	Label string `json:"label,omitempty"`
	Title string `json:"title,omitempty"`
}

// AGSEndpoint is the Assignment and Grade Services claim.
type AGSEndpoint struct {
	Scope     []string `json:"scope"`
	LineItems string   `json:"lineitems,omitempty"`
	LineItem  string   `json:"lineitem,omitempty"`
}

// Can reports whether the platform granted a scope.
func (a *AGSEndpoint) Can(scope string) bool {
	if a == nil {
		return false
	}
	for _, s := range a.Scope {
		if s == scope {
			return true
		}
	}
	return false
}

// NRPSEndpoint is the Names and Role Provisioning Services claim.
type NRPSEndpoint struct {
	ContextMembershipsURL string   `json:"context_memberships_url"`
	ServiceVersions       []string `json:"service_versions,omitempty"`
}

// DeepLinkSettings is the deep_linking_settings claim.
type DeepLinkSettings struct {
	ReturnURL         string   `json:"deep_link_return_url"`
	AcceptTypes       []string `json:"accept_types"`
	AcceptTargets     []string `json:"accept_presentation_document_targets,omitempty"`
	AcceptMultiple    bool     `json:"accept_multiple,omitempty"`
	AcceptLineItem    bool     `json:"accept_lineitem,omitempty"`
	AutoCreate        bool     `json:"auto_create,omitempty"`
	Title             string   `json:"title,omitempty"`
	Text              string   `json:"text,omitempty"`
	Data              string   `json:"data,omitempty"`
	AcceptMediaTypes  string   `json:"accept_media_types,omitempty"`
	AcceptCopyAdvised bool     `json:"copy_advised,omitempty"`
}

// Accepts reports whether the platform accepts a content item type.
func (d *DeepLinkSettings) Accepts(typ string) bool {
	for _, t := range d.AcceptTypes {
		if t == typ {
			return true
		}
	}
	return false
}

// LaunchPresentation is the launch_presentation claim.
type LaunchPresentation struct {
	DocumentTarget string `json:"document_target,omitempty"`
	ReturnURL      string `json:"return_url,omitempty"`
	Locale         string `json:"locale,omitempty"`
}

// Launch is a validated LTI launch: the id_token's claims that Plenum
// uses. Name and Email are only set when the platform sent them; the
// server decides whether to keep them.
type Launch struct {
	Issuer       string
	Subject      string
	ClientID     string
	DeploymentID string
	MessageType  string
	Version      string
	Nonce        string
	TargetLink   string
	ResourceLink ResourceLink
	Context      Context
	Roles        []string
	Custom       map[string]string
	Name         string
	Email        string
	Locale       string
	Presentation LaunchPresentation
	AGS          *AGSEndpoint
	NRPS         *NRPSEndpoint
	DeepLink     *DeepLinkSettings
}

// rawClaims is the JSON shape of an LTI id_token.
type rawClaims struct {
	Iss          string              `json:"iss"`
	Sub          string              `json:"sub"`
	Azp          string              `json:"azp"`
	Nonce        string              `json:"nonce"`
	Iat          *float64            `json:"iat"`
	Name         string              `json:"name"`
	Email        string              `json:"email"`
	Locale       string              `json:"locale"`
	MessageType  string              `json:"https://purl.imsglobal.org/spec/lti/claim/message_type"`
	Version      string              `json:"https://purl.imsglobal.org/spec/lti/claim/version"`
	DeploymentID string              `json:"https://purl.imsglobal.org/spec/lti/claim/deployment_id"`
	TargetLink   string              `json:"https://purl.imsglobal.org/spec/lti/claim/target_link_uri"`
	ResourceLink *ResourceLink       `json:"https://purl.imsglobal.org/spec/lti/claim/resource_link"`
	Roles        []string            `json:"https://purl.imsglobal.org/spec/lti/claim/roles"`
	Context      *Context            `json:"https://purl.imsglobal.org/spec/lti/claim/context"`
	Custom       map[string]any      `json:"https://purl.imsglobal.org/spec/lti/claim/custom"`
	LaunchPres   *LaunchPresentation `json:"https://purl.imsglobal.org/spec/lti/claim/launch_presentation"`
	AGS          *AGSEndpoint        `json:"https://purl.imsglobal.org/spec/lti-ags/claim/endpoint"`
	NRPS         *NRPSEndpoint       `json:"https://purl.imsglobal.org/spec/lti-nrps/claim/namesroleservice"`
	DeepLink     *DeepLinkSettings   `json:"https://purl.imsglobal.org/spec/lti-dl/claim/deep_linking_settings"`
}

// IsInstructor reports whether the launch carries a course role that
// may teach: Instructor (including teaching assistants), ContentDeveloper
// or the course Administrator. Institution and system roles do not count:
// an LMS administrator is not automatically a teacher of every course.
func (l *Launch) IsInstructor() bool {
	for _, r := range l.Roles {
		switch {
		case r == RoleInstructor, r == RoleContentDev, r == RoleCtxAdmin, strings.HasPrefix(r, roleTAPrefix):
			return true
		case r == "Instructor", r == "ContentDeveloper": // short forms allowed by the spec
			return true
		}
	}
	return false
}

// IsLearner reports whether the launch carries a learner role.
func (l *Launch) IsLearner() bool {
	for _, r := range l.Roles {
		if r == RoleLearner || r == "Learner" || strings.HasPrefix(r, roleLearnerPrefix) {
			return true
		}
	}
	return false
}

func customStrings(m map[string]any) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if s, ok := v.(string); ok && len(k) <= 100 && len(s) <= 2000 {
			out[k] = s
		}
	}
	return out
}

package lti

import (
	"time"
)

// ContentItem is an ltiResourceLink content item of a deep linking
// response.
type ContentItem struct {
	Type     string            `json:"type"`
	Title    string            `json:"title,omitempty"`
	Text     string            `json:"text,omitempty"`
	URL      string            `json:"url,omitempty"`
	Custom   map[string]string `json:"custom,omitempty"`
	LineItem *ContentLineItem  `json:"lineItem,omitempty"`
	Window   *ContentWindow    `json:"window,omitempty"`
	Iframe   *ContentIframe    `json:"iframe,omitempty"`
}

// ContentLineItem asks the platform to create a gradebook column with the
// link.
type ContentLineItem struct {
	Label        string  `json:"label,omitempty"`
	ScoreMaximum float64 `json:"scoreMaximum"`
	ResourceID   string  `json:"resourceId,omitempty"`
	Tag          string  `json:"tag,omitempty"`
}

// ContentWindow asks the platform to open the link in a new window.
type ContentWindow struct {
	TargetName string `json:"targetName,omitempty"`
}

// ContentIframe sizes the link's iframe.
type ContentIframe struct {
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
}

// TypeResourceLink is the content item type Plenum returns.
const TypeResourceLink = "ltiResourceLink"

// DeepLinkResponse builds the signed LtiDeepLinkingResponse JWT. The tool
// is the issuer (its client id) and the platform the audience; data is
// echoed from the request's deep_linking_settings.
func DeepLinkResponse(k *ToolKey, platformIssuer, clientID, deploymentID, data, msg string, items []ContentItem, now time.Time) (string, error) {
	if items == nil {
		items = []ContentItem{}
	}
	claims := map[string]any{
		"iss": clientID, "aud": platformIssuer, "iat": unix(now), "exp": unix(now.Add(5 * time.Minute)),
		"nonce": jti(), "jti": jti(),
		ClaimMessageType: MsgDeepLinkingResult, ClaimVersion: Version, ClaimDeploymentID: deploymentID,
		ClaimDLContentItems: items,
	}
	if data != "" {
		claims[ClaimDLData] = data
	}
	if msg != "" {
		claims[ClaimDLMessage] = msg
	}
	return k.Sign(claims)
}

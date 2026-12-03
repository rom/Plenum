package config

import (
	"testing"
	"time"
)

func TestValidate_ParticipantTTLBoundary(t *testing.T) {
	for d, ok := range map[time.Duration]bool{
		0: true, 5 * time.Minute: true, 7 * 24 * time.Hour: true,
		5*time.Minute - time.Second: false, 7*24*time.Hour + time.Second: false, -time.Hour: false,
	} {
		c := Default()
		c.Auth.OIDC = OIDC{Enabled: true, Issuer: "https://idp.example.com", ClientID: "x", RedirectURL: "https://p/cb",
			DefaultRole: "presenter", ParticipantTTL: d}
		if err := c.finalize(); (err == nil) != ok {
			t.Errorf("participant_ttl %v: %v", d, err)
		}
	}
}

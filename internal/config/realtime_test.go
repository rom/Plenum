package config

import "testing"

func TestParse_WebSocketAndRemote(t *testing.T) {
	c, err := parse(t, "server:\n  websocket:\n    enabled: false\n    prefer: true\n    max_per_ip: 5\n    ping_interval: 1s\nauth:\n  remote_ttl: 5m\n")
	if err != nil {
		t.Fatal(err)
	}
	if c.Server.WebSocket.Enabled || !c.Server.WebSocket.Prefer || c.Server.WebSocket.MaxPerIP != 5 || c.Auth.RemoteTTL.Minutes() != 5 {
		t.Fatalf("%+v %v", c.Server.WebSocket, c.Auth.RemoteTTL)
	}
	d := Default()
	if !d.Server.WebSocket.Enabled || d.Server.WebSocket.Prefer || d.Auth.RemoteTTL.Hours() != 12 {
		t.Fatal("defaults")
	}
	for name, y := range map[string]string{
		"per ip zero":   "server:\n  websocket:\n    max_per_ip: 0\n",
		"ping short":    "server:\n  websocket:\n    ping_interval: 999ms\n",
		"ping long":     "server:\n  websocket:\n    ping_interval: 6m\n",
		"ttl short":     "auth:\n  remote_ttl: 4m\n",
		"ttl long":      "auth:\n  remote_ttl: 169h\n",
		"unknown field": "server:\n  websocket:\n    compress: true\n",
	} {
		if _, err := parse(t, y); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, err := parse(t, "server:\n  websocket:\n    ping_interval: 5m\nauth:\n  remote_ttl: 168h\n"); err != nil {
		t.Fatalf("upper bounds are valid: %v", err)
	}
}

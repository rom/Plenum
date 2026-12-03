package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const clusterBase = `
database: {driver: postgres, dsn: "postgres://x"}
auth: {secret_key: "0123456789abcdef0123456789abcdef"}
cluster:
  enabled: true
  node_id: node-1
  advertise_url: http://10.0.0.1:8080/
  bus: {kind: redis, url: "redis://:pw@redis:6379/0"}
`

func TestCluster_Valid(t *testing.T) {
	c, err := parse(t, clusterBase)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Cluster.Enabled || c.Cluster.AdvertiseURL != "http://10.0.0.1:8080" || c.Cluster.LeaseTTL != 15*time.Second {
		t.Fatalf("%+v", c.Cluster)
	}
	r := c.Redacted()
	if strings.Contains(r.Cluster.Bus.URL, "pw") {
		t.Fatalf("bus url not redacted: %s", r.Cluster.Bus.URL)
	}
	if redactURL("redis://u@h") != "redis://u@h" || redactURL("::bad") != "::bad" {
		t.Fatal("redactURL")
	}
	// Disabled cluster: nothing is checked.
	if _, err := parse(t, "cluster: {enabled: false, node_id: 'BAD ID'}"); err != nil {
		t.Fatal(err)
	}
}

func TestCluster_Invalid(t *testing.T) {
	for name, tc := range map[string]struct{ yaml, want string }{
		"sqlite":    {strings.Replace(clusterBase, "driver: postgres", "driver: sqlite", 1), "database.driver must be postgres or mysql"},
		"secret":    {strings.Replace(clusterBase, `auth: {secret_key: "0123456789abcdef0123456789abcdef"}`, "", 1), "auth.secret_key"},
		"node":      {strings.Replace(clusterBase, "node-1", "Node_1", 1), "cluster.node_id"},
		"advertise": {strings.Replace(clusterBase, "http://10.0.0.1:8080/", "http://10.0.0.1:8080/x?y", 1), "cluster.advertise_url"},
		"scheme":    {strings.Replace(clusterBase, "http://10.0.0.1:8080/", "10.0.0.1:8080", 1), "cluster.advertise_url"},
		"kind":      {strings.Replace(clusterBase, "kind: redis", "kind: kafka", 1), "cluster.bus.kind"},
		"mismatch":  {strings.Replace(clusterBase, "kind: redis", "kind: nats", 1), "nats://"},
		"natsurl":   {strings.Replace(strings.Replace(clusterBase, "kind: redis", "kind: nats", 1), `"redis://:pw@redis:6379/0"`, `"nats://"`, 1), "with a host"},
		"redisurl":  {strings.Replace(clusterBase, `"redis://:pw@redis:6379/0"`, `"http://x"`, 1), "redis://"},
		"ttl":       {clusterBase + "  lease_ttl: 1s\n", "cluster.lease_ttl"},
		"pwfile":    {strings.Replace(clusterBase, `url: "redis://:pw@redis:6379/0"`, `url: "redis://r", password_file: /nonexistent`, 1), "cluster.bus.password_file"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parse(t, tc.yaml)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestCluster_DefaultsAndSecrets(t *testing.T) {
	old := hostname
	defer func() { hostname = old }()
	hostname = func() (string, error) { return "Plenum_Pod.Example-" + strings.Repeat("x", 80), nil }
	pw := filepath.Join(t.TempDir(), "pw")
	if err := os.WriteFile(pw, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	y := strings.Replace(clusterBase, "  node_id: node-1\n", "", 1)
	y = strings.Replace(y, `bus: {kind: redis, url: "redis://:pw@redis:6379/0"}`, "bus: {kind: nats, url: 'tls://nats:4222', password_file: "+pw+"}", 1)
	c, err := parse(t, y)
	if err != nil {
		t.Fatal(err)
	}
	if !ValidNodeID(c.Cluster.NodeID) || !strings.HasPrefix(c.Cluster.NodeID, "plenum-pod-example-") {
		t.Fatalf("node id %q", c.Cluster.NodeID)
	}
	if c.Cluster.Bus.Password != "s3cret" || c.Redacted().Cluster.Bus.Password != "REDACTED" {
		t.Fatal("password file")
	}
	hostname = func() (string, error) { return "", errors.New("no host") }
	if _, err := parse(t, strings.Replace(clusterBase, "  node_id: node-1\n", "", 1)); err == nil {
		t.Fatal("empty node id accepted")
	}
}

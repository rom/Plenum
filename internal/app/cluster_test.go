package app

import (
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/redis/redistest"
)

// clusterConfig returns a cluster-mode configuration on SQLite (configuration
// checks reject SQLite in cluster mode; Build does not re-check, which keeps
// this test free of external services).
func clusterConfig(t *testing.T, busURL string) *config.Config {
	t.Helper()
	path, _ := writeConfig(t, "")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Auth.SecretKey = "0123456789abcdef0123456789abcdef"
	cfg.Cluster = config.Cluster{Enabled: true, NodeID: "n1", AdvertiseURL: "http://127.0.0.1:1", LeaseTTL: 3 * time.Second,
		Bus: config.ClusterBus{Kind: "redis", URL: busURL}}
	return cfg
}

func TestBuildAndServe_Cluster(t *testing.T) {
	rs, err := redistest.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	cfg := clusterConfig(t, rs.URL())
	ctx, cancel := context.WithCancel(context.Background())
	rt, err := Build(ctx, cfg, "test", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if rt.Bus == nil || !rt.Live.Clustered() {
		t.Fatal("cluster mode not wired")
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, rt, ln) }()
	url := "http://" + ln.Addr().String()
	waitHealthy(t, url)
	res, err := http.Get(url + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(body), `"node":"n1"`) || !strings.Contains(string(body), `"bus":"up"`) {
		t.Fatalf("readyz: %d %s", res.StatusCode, body)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("shutdown hung")
	}
	if !rt.Live.Draining() {
		t.Fatal("shutdown did not drain")
	}
	rt.Close()
}

func TestBuild_ClusterErrors(t *testing.T) {
	cfg := clusterConfig(t, "redis://127.0.0.1:1")
	cfg.Cluster.Bus.Kind = "carrier-pigeon"
	if _, err := Build(context.Background(), cfg, "x", io.Discard); err == nil || !strings.Contains(err.Error(), "cluster.bus") {
		t.Fatalf("unknown bus kind: %v", err)
	}
	// A bad CA file for node-to-node TLS stops startup.
	rs, err := redistest.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	cfg = clusterConfig(t, rs.URL())
	cfg.Cluster.CAFile = filepath.Join(t.TempDir(), "missing.pem")
	if _, err := Build(context.Background(), cfg, "x", io.Discard); err == nil || !strings.Contains(err.Error(), "cluster.ca_file") {
		t.Fatalf("missing CA file: %v", err)
	}
}

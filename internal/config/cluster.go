package config

import (
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// Cluster configures scale-out (several Plenum nodes sharing one database).
// See docs/ARCHITECTURE.md "Scale-out".
type Cluster struct {
	Enabled bool `yaml:"enabled"`
	// NodeID names this node (default: the host name). [a-z0-9-], max 63.
	NodeID string `yaml:"node_id"`
	// AdvertiseURL is how other nodes reach this node over HTTP(S), e.g.
	// http://10.0.3.7:8080. Required when enabled.
	AdvertiseURL string `yaml:"advertise_url"`
	// CAFile is an optional CA bundle for https advertise URLs.
	CAFile string `yaml:"ca_file"`
	// LeaseTTL is the session ownership lease, renewed every LeaseTTL/3.
	LeaseTTL time.Duration `yaml:"lease_ttl"`
	Bus      ClusterBus    `yaml:"bus"`
}

// ClusterBus selects the pub/sub transport between nodes.
type ClusterBus struct {
	Kind         string `yaml:"kind"` // redis | nats
	URL          string `yaml:"url"`
	Username     string `yaml:"username"`
	Password     string `yaml:"password"`
	PasswordFile string `yaml:"password_file"`
	CAFile       string `yaml:"ca_file"`
}

func defaultCluster() Cluster {
	return Cluster{LeaseTTL: 15 * time.Second}
}

var nodeIDRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// ValidNodeID reports whether id is a usable node id.
func ValidNodeID(id string) bool { return nodeIDRe.MatchString(id) }

// sanitizeNodeID turns a host name into a node id.
func sanitizeNodeID(h string) string {
	h = strings.ToLower(h)
	h = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			return r
		}
		return '-'
	}, h)
	if len(h) > 63 {
		h = h[:63]
	}
	return strings.Trim(h, "-")
}

var hostname = os.Hostname

func (c *Config) finalizeCluster(add func(string, ...any), rd secretReader) {
	cl := &c.Cluster
	if cl.Bus.PasswordFile != "" {
		v, err := rd(cl.Bus.PasswordFile)
		if err != nil {
			add("cluster.bus.password_file: %v", err)
		} else {
			cl.Bus.Password = v
		}
	}
	if !cl.Enabled {
		return
	}
	if cl.NodeID == "" {
		if h, err := hostname(); err == nil {
			cl.NodeID = sanitizeNodeID(h)
		}
	}
	if !ValidNodeID(cl.NodeID) {
		add("cluster.node_id: must be 1-63 characters of a-z, 0-9 and - (got %q)", cl.NodeID)
	}
	if u, err := url.Parse(cl.AdvertiseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		add("cluster.advertise_url: must be an absolute http(s) URL without path or query, e.g. http://10.0.3.7:8080")
	} else {
		cl.AdvertiseURL = strings.TrimSuffix(cl.AdvertiseURL, "/")
	}
	if cl.LeaseTTL < 3*time.Second || cl.LeaseTTL > 5*time.Minute {
		add("cluster.lease_ttl: must be between 3s and 5m")
	}
	switch c.Database.Driver {
	case "postgres", "mysql":
	default:
		add("cluster: database.driver must be postgres or mysql (a SQLite file cannot be shared between nodes)")
	}
	if c.Auth.SecretKey == "" {
		add("cluster: auth.secret_key or auth.secret_key_file must be set (every node must use the same secret)")
	}
	b := cl.Bus
	switch b.Kind {
	case "redis":
		if !strings.HasPrefix(b.URL, "redis://") && !strings.HasPrefix(b.URL, "rediss://") {
			add("cluster.bus.url: must be redis://... or rediss://... for kind redis")
		}
	case "nats":
		if !strings.HasPrefix(b.URL, "nats://") && !strings.HasPrefix(b.URL, "tls://") {
			add("cluster.bus.url: must be nats://... or tls://... for kind nats")
		}
	default:
		add("cluster.bus.kind: must be redis or nats")
	}
	if u, err := url.Parse(b.URL); err != nil || u.Host == "" {
		add("cluster.bus.url: must be an absolute URL with a host")
	}
}

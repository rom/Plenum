package config

import "net/url"

// RateLimitRedis is the Redis server for shared rate limits. When URL is
// empty, cluster.bus is used if its kind is redis.
type RateLimitRedis struct {
	URL          string `yaml:"url"`
	Username     string `yaml:"username"`
	Password     string `yaml:"password"`
	PasswordFile string `yaml:"password_file"`
	CAFile       string `yaml:"ca_file"`
}

// SharedRateLimitRedis returns the effective Redis settings for shared rate
// limits: rate_limit.redis when its url is set, else cluster.bus when its
// kind is redis (fromBus is then true). URL is empty when there is none.
func (c *Config) SharedRateLimitRedis() (r RateLimitRedis, fromBus bool) {
	if c.RateLimit.Redis.URL != "" {
		return c.RateLimit.Redis, false
	}
	if b := c.Cluster.Bus; b.Kind == "redis" && b.URL != "" {
		return RateLimitRedis{URL: b.URL, Username: b.Username, Password: b.Password, CAFile: b.CAFile}, true
	}
	return RateLimitRedis{}, false
}

func validRedisURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "redis" || u.Scheme == "rediss") && u.Host != ""
}

func (c *Config) finalizeRateLimit(add func(string, ...any), rd secretReader) {
	r := &c.RateLimit.Redis
	if r.PasswordFile != "" {
		v, err := rd(r.PasswordFile)
		if err != nil {
			add("rate_limit.redis.password_file: %v", err)
		} else {
			r.Password = v
		}
	}
	if r.URL != "" && !validRedisURL(r.URL) {
		add("rate_limit.redis.url: must be redis://host[:port][/db] or rediss://...")
	}
	if r.URL == "" && (r.Username != "" || r.Password != "" || r.CAFile != "") {
		add("rate_limit.redis: username, password and ca_file need rate_limit.redis.url (without it the cluster.bus connection is used)")
	}
	if !c.RateLimit.Shared {
		return
	}
	eff, fromBus := c.SharedRateLimitRedis()
	switch {
	case eff.URL == "":
		add("rate_limit.shared: needs Redis: set rate_limit.redis.url, or use cluster.bus with kind redis")
	case fromBus && !validRedisURL(eff.URL):
		add("rate_limit.shared: cluster.bus.url must be redis://host[:port][/db] or rediss://...")
	}
	if c.Auth.SecretKey == "" {
		add("rate_limit.shared: auth.secret_key or auth.secret_key_file must be set (every node must hash rate-limit keys with the same secret)")
	}
}

package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// ListenOverride holds command-line overrides for where the server listens.
// Zero values mean "not given". Port is a pointer so that an explicit port
// 0 (pick any free port) can be told apart from "not given".
type ListenOverride struct {
	Listen    string // full host:port, replaces server.listen
	Address   string // host or IP only
	Port      *int   // port only
	PublicURL string // replaces server.public_url
}

// Empty reports whether no override was given.
func (o ListenOverride) Empty() bool {
	return o.Listen == "" && o.Address == "" && o.Port == nil && o.PublicURL == ""
}

// ApplyListen applies command-line overrides on top of the loaded
// configuration and validates the result.
//
// When the port changes and server.public_url still points at the local
// machine on the old port (the development default), the public URL follows
// the new port so QR codes and join links keep working. An explicit
// PublicURL always wins.
func (c *Config) ApplyListen(o ListenOverride) error {
	if o.Empty() {
		return nil
	}
	if o.Listen != "" && (o.Address != "" || o.Port != nil) {
		return errors.New("use either -listen or -address/-port, not both")
	}
	oldHost, oldPort, err := net.SplitHostPort(c.Server.Listen)
	if err != nil {
		return fmt.Errorf("server.listen: %w", err)
	}
	host, port := oldHost, oldPort
	if o.Listen != "" {
		h, p, err := net.SplitHostPort(strings.TrimSpace(o.Listen))
		if err != nil {
			return fmt.Errorf("-listen %q: %w (expected host:port, e.g. 0.0.0.0:8080 or [::]:8080)", o.Listen, err)
		}
		if err := validPort(p); err != nil {
			return fmt.Errorf("-listen %q: %w", o.Listen, err)
		}
		if err := validHost(h); err != nil {
			return fmt.Errorf("-listen %q: %w", o.Listen, err)
		}
		host, port = h, p
	}
	if o.Address != "" {
		h := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(o.Address), "["), "]")
		if err := validHost(h); err != nil {
			return fmt.Errorf("-address %q: %w", o.Address, err)
		}
		host = h
	}
	if o.Port != nil {
		p := strconv.Itoa(*o.Port)
		if err := validPort(p); err != nil {
			return fmt.Errorf("-port %d: %w", *o.Port, err)
		}
		port = p
	}
	c.Server.Listen = net.JoinHostPort(host, port)

	switch {
	case o.PublicURL != "":
		u, err := url.Parse(strings.TrimSpace(o.PublicURL))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("-public-url %q: must be an absolute http(s) URL", o.PublicURL)
		}
		c.Server.PublicURL = strings.TrimRight(u.String(), "/")
	case port != oldPort && port != "0":
		if u, err := url.Parse(c.Server.PublicURL); err == nil && isLoopbackName(u.Hostname()) && u.Port() == oldPort {
			u.Host = net.JoinHostPort(u.Hostname(), port)
			c.Server.PublicURL = u.String()
		}
	}
	return nil
}

func validPort(p string) error {
	n, err := strconv.Atoi(p)
	if err != nil || n < 0 || n > 65535 {
		return errors.New("port must be a number from 0 to 65535 (0 picks a free port)")
	}
	return nil
}

func validHost(h string) error {
	if h == "" {
		return nil // all interfaces
	}
	if net.ParseIP(h) != nil {
		return nil
	}
	if len(h) > 253 {
		return errors.New("host name too long")
	}
	for _, label := range strings.Split(h, ".") {
		if label == "" || len(label) > 63 {
			return errors.New("not a valid IP address or host name")
		}
		for i, r := range label {
			ok := r == '-' && i > 0 && i < len(label)-1 ||
				r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
			if !ok {
				return errors.New("not a valid IP address or host name")
			}
		}
	}
	return nil
}

func isLoopbackName(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

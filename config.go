package main

import (
	"flag"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------- settings

// config is everything an installer can set. Each value comes from a flag, or
// else from an environment variable, or else from its default, in that order.
// Environment variables are what a service manager (TrueNAS, Docker) sets.
//
//	flag             variable             default
//	-host            LINK_HOST            127.0.0.1
//	-port            LINK_PORT            4700
//	-db              LINK_DB              <UserConfigDir>/link/link.db
//	-allowed-hosts   LINK_ALLOWED_HOSTS   (none; localhost always works)
//	-web             LINK_WEB             (built-in copy; for editing the UI)
type config struct {
	Host         string
	Port         int
	DB           string
	AllowedHosts []string
	Web          string
	Version      bool
	Healthcheck  bool
}

// loadConfig reads settings from args (without the program name) and env.
// A bad value is an error that names the setting, so a service fails at start
// with a reason instead of running wrong.
func loadConfig(args []string, env func(string) string, configDir string, out io.Writer) (config, error) {
	get := func(key, def string) string {
		if v := strings.TrimSpace(env(key)); v != "" {
			return v
		}
		return def
	}
	c := config{}
	port := get("LINK_PORT", "4700")
	allowed := get("LINK_ALLOWED_HOSTS", "")

	fs := flag.NewFlagSet("link", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.StringVar(&c.Host, "host", get("LINK_HOST", "127.0.0.1"), "address to listen on (LINK_HOST). Use 0.0.0.0 to reach Link from other computers, and list their names with -allowed-hosts")
	fs.StringVar(&port, "port", port, "port to listen on (LINK_PORT)")
	fs.StringVar(&c.DB, "db", get("LINK_DB", filepath.Join(configDir, "link", "link.db")), "database file (LINK_DB)")
	fs.StringVar(&allowed, "allowed-hosts", allowed, "comma-separated host names or IP addresses, besides localhost, that Link answers to (LINK_ALLOWED_HOSTS), such as nas.local,192.168.1.20")
	fs.StringVar(&c.Web, "web", get("LINK_WEB", ""), "serve the web UI from this folder instead of the built-in copy (LINK_WEB, for editing it)")
	fs.BoolVar(&c.Version, "version", false, "print the version and exit")
	fs.BoolVar(&c.Healthcheck, "healthcheck", false, "ask a running Link if it is well, exit 0 if so (for Docker HEALTHCHECK); uses the same port settings")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if fs.NArg() > 0 {
		return c, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}

	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return c, fmt.Errorf("port %q: must be a number from 1 to 65535 (-port or LINK_PORT)", port)
	}
	c.Port = n
	if c.Host != "" && net.ParseIP(strings.Trim(c.Host, "[]")) == nil && !validName(c.Host) {
		return c, fmt.Errorf("host %q: must be an IP address or a host name (-host or LINK_HOST)", c.Host)
	}
	if c.DB == "" {
		return c, fmt.Errorf("database path is empty (-db or LINK_DB)")
	}
	for _, h := range strings.Split(allowed, ",") {
		if h = normHost(h); h == "" {
			continue
		}
		if net.ParseIP(h) == nil && !validName(h) {
			return c, fmt.Errorf("allowed host %q: give a name or IP address without scheme, port or path (-allowed-hosts or LINK_ALLOWED_HOSTS)", h)
		}
		c.AllowedHosts = append(c.AllowedHosts, h)
	}
	return c, nil
}

// normHost lower-cases a host and drops IPv6 brackets and a trailing dot.
func normHost(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	return strings.TrimSuffix(strings.Trim(h, "[]"), ".")
}

func validName(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	for _, r := range s {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		if !letter && r != '-' && r != '.' && r != '_' {
			return false
		}
	}
	return true
}

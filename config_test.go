package main

import (
	"errors"
	"flag"
	"io"
	"net/http"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestConfigDefaults(t *testing.T) {
	c, err := loadConfig(nil, envOf(nil), "/cfg", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	want := config{Host: "127.0.0.1", Port: 4700, DB: filepath.Join("/cfg", "link", "link.db")}
	if !reflect.DeepEqual(c, want) {
		t.Fatalf("%+v, want %+v", c, want)
	}
}

func TestConfigFromEnvironment(t *testing.T) {
	c, err := loadConfig(nil, envOf(map[string]string{
		"LINK_HOST": "0.0.0.0", "LINK_PORT": "8080", "LINK_DB": "/data/link.db",
		"LINK_ALLOWED_HOSTS": " NAS.local, 192.168.1.20 ,,[fd00::1], nas.lan. ", "LINK_WEB": "web",
	}), "/cfg", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	want := config{Host: "0.0.0.0", Port: 8080, DB: "/data/link.db", Web: "web",
		AllowedHosts: []string{"nas.local", "192.168.1.20", "fd00::1", "nas.lan"}}
	if !reflect.DeepEqual(c, want) {
		t.Fatalf("%+v, want %+v", c, want)
	}
}

func TestConfigFlagBeatsEnvironment(t *testing.T) {
	c, err := loadConfig([]string{"-port", "9000", "-db=x.db", "-allowed-hosts", "a.b"},
		envOf(map[string]string{"LINK_PORT": "8080", "LINK_DB": "/data/link.db", "LINK_ALLOWED_HOSTS": "c.d"}), "/cfg", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 9000 || c.DB != "x.db" || !reflect.DeepEqual(c.AllowedHosts, []string{"a.b"}) {
		t.Fatalf("%+v", c)
	}
}

func TestConfigEmptyEnvironmentUsesDefault(t *testing.T) {
	c, err := loadConfig(nil, envOf(map[string]string{"LINK_PORT": "  ", "LINK_HOST": ""}), "/cfg", io.Discard)
	if err != nil || c.Port != 4700 || c.Host != "127.0.0.1" {
		t.Fatalf("%+v, %v", c, err)
	}
}

func TestConfigRejectsBadValues(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{"port text", nil, map[string]string{"LINK_PORT": "abc"}, "port"},
		{"port zero", []string{"-port", "0"}, nil, "port"},
		{"port high", []string{"-port", "70000"}, nil, "port"},
		{"host", []string{"-host", "a b"}, nil, "host"},
		{"allowed with scheme", []string{"-allowed-hosts", "http://nas.local"}, nil, "allowed host"},
		{"allowed with port", nil, map[string]string{"LINK_ALLOWED_HOSTS": "nas.local:4700"}, "allowed host"},
		{"extra argument", []string{"stray"}, nil, "unexpected argument"},
		{"unknown flag", []string{"-nope"}, nil, "nope"},
	} {
		if _, err := loadConfig(tc.args, envOf(tc.env), "/cfg", io.Discard); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want an error mentioning %q", tc.name, err, tc.want)
		}
	}
	if _, err := loadConfig([]string{"-h"}, envOf(nil), "/cfg", io.Discard); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("-h: got %v", err)
	}
}

func TestConfigVersionFlag(t *testing.T) {
	if c, err := loadConfig([]string{"-version"}, envOf(nil), "/cfg", io.Discard); err != nil || !c.Version {
		t.Fatalf("%+v, %v", c, err)
	}
}

func TestVersionIsSet(t *testing.T) {
	if !regexpSemver.MatchString(version) {
		t.Fatalf("VERSION %q is not major.minor.patch", version)
	}
}

// With -allowed-hosts, the NAS name works and everything else is still refused.
func TestAllowedHosts(t *testing.T) {
	app, err := open(filepath.Join(t.TempDir(), "link.db"))
	if err != nil {
		t.Fatal(err)
	}
	app.allowed = []string{"nas.local", "192.168.1.20", "fd00::1"}
	e := newEnv(t, app)
	for host, want := range map[string]int{
		"nas.local": 200, "NAS.local:4700": 200, "192.168.1.20:4700": 200, "[fd00::1]:4700": 200,
		"localhost": 200, "127.0.0.1:4700": 200,
		"evil.example": 403, "nas.local.evil.example": 403, "192.168.1.21": 403,
	} {
		r, _ := http.NewRequest("GET", e.srv.URL+"/api/state", nil)
		r.Host = host
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("Host %q: got %d, want %d", host, res.StatusCode, want)
		}
		// A page served from an allowed name may talk to Link; another site may not.
		if want == 200 {
			r.Header.Set("Origin", "http://"+host)
			if res, _ := http.DefaultClient.Do(r); res.StatusCode != 200 {
				t.Errorf("Host %q with its own origin: %d", host, res.StatusCode)
			}
			r.Header.Set("Origin", "http://evil.example")
			if res, _ := http.DefaultClient.Do(r); res.StatusCode != 403 {
				t.Errorf("Host %q with foreign origin: %d", host, res.StatusCode)
			}
		}
	}
}

var regexpSemver = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

func TestHealthcheck(t *testing.T) {
	e := setup(t)
	host, portText, _ := strings.Cut(strings.TrimPrefix(e.srv.URL, "http://"), ":")
	port, _ := strconv.Atoi(portText)
	res := e.api("GET", "/api/health", nil, 200)
	if res["ok"] != true || res["version"] != version {
		t.Fatalf("%v", res)
	}
	if err := healthcheck(host, port); err != nil {
		t.Fatal(err)
	}
	if err := healthcheck("0.0.0.0", port); err != nil { // listening on all addresses: ask loopback
		t.Fatal(err)
	}
	e.app.db.Close() // database gone: unhealthy
	e.api("GET", "/api/health", nil, 503)
	if err := healthcheck(host, port); err == nil {
		t.Fatal("healthy with a closed database")
	}
	e.srv.Close()
	if err := healthcheck(host, port); err == nil {
		t.Fatal("healthy with no server")
	}
}

func TestHealthcheckFlag(t *testing.T) {
	if c, err := loadConfig([]string{"-healthcheck"}, envOf(map[string]string{"LINK_PORT": "8080"}), "/cfg", io.Discard); err != nil || !c.Healthcheck || c.Port != 8080 {
		t.Fatalf("%+v, %v", c, err)
	}
}

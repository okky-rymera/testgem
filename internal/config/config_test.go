package config

import (
	"strings"
	"testing"
)

var keys = []string{"TESTGEM_ADDR", "TESTGEM_DATABASE_URL", "TESTGEM_PUBLIC_URL", "TESTGEM_DEV", "TESTGEM_GITHUB_CLIENT_ID",
	"TESTGEM_GITHUB_CLIENT_SECRET", "TESTGEM_ANTHROPIC_BASE_URL", "TESTGEM_VOYAGE_BASE_URL", "TESTGEM_GEMINI_BASE_URL", "TESTGEM_GITHUB_API", "TESTGEM_SECRET_KEY", "TESTGEM_DATA_DIR"}

// clear makes the test independent of the variables of the person who runs it.
func clear(t *testing.T) {
	t.Helper()
	for _, k := range keys {
		t.Setenv(k, "")
	}
}

func TestDefaults(t *testing.T) {
	clear(t)
	c := Load()
	want := Config{
		Addr:        "127.0.0.1:8787",
		DatabaseURL: "sqlite:data/testgem.db", // a SQLite file in the data folder
		// The start checks the PostgreSQL that this default replaced.
		DatabaseDefault: true,
		PublicURL:       "http://localhost:8787",
		DataDir:         "data",
	}
	if c != want {
		t.Fatalf("defaults:\n got %+v\nwant %+v", c, want)
	}
	if c.GitHubEnabled() {
		t.Fatal("\"Continue with GitHub\" must be off with no client ID")
	}
}

func TestLoadFromEnvironment(t *testing.T) {
	clear(t)
	t.Setenv("TESTGEM_ADDR", "0.0.0.0:9000")
	t.Setenv("TESTGEM_DATABASE_URL", "postgres://u:p@db/x")
	t.Setenv("TESTGEM_PUBLIC_URL", "https://tests.acme.dev///")
	t.Setenv("TESTGEM_DEV", "1")
	t.Setenv("TESTGEM_GITHUB_CLIENT_ID", "id")
	t.Setenv("TESTGEM_GITHUB_CLIENT_SECRET", "secret")
	t.Setenv("TESTGEM_ANTHROPIC_BASE_URL", "https://gateway.acme.dev")
	t.Setenv("TESTGEM_VOYAGE_BASE_URL", "https://voyage.acme.dev")
	t.Setenv("TESTGEM_GEMINI_BASE_URL", "https://gemini.acme.dev")
	t.Setenv("TESTGEM_GITHUB_API", "https://github.acme.dev/api/v3")
	t.Setenv("TESTGEM_SECRET_KEY", "a passphrase")
	t.Setenv("TESTGEM_DATA_DIR", "/var/lib/testgem")
	c := Load()
	want := Config{
		Addr: "0.0.0.0:9000", DatabaseURL: "postgres://u:p@db/x",
		PublicURL: "https://tests.acme.dev", // no slash at the end: the code adds paths to it
		Dev:       true, GitHubClientID: "id", GitHubClientSecret: "secret",
		AnthropicBaseURL: "https://gateway.acme.dev", VoyageBaseURL: "https://voyage.acme.dev", GeminiBaseURL: "https://gemini.acme.dev", GitHubAPI: "https://github.acme.dev/api/v3",
		SecretKey: "a passphrase", DataDir: "/var/lib/testgem",
	}
	if c != want {
		t.Fatalf("from the environment:\n got %+v\nwant %+v", c, want)
	}
	if !c.GitHubEnabled() {
		t.Fatal("\"Continue with GitHub\" must be on with a client ID and a client secret")
	}
}

func TestDevNeedsExactlyOne(t *testing.T) {
	clear(t)
	for _, v := range []string{"true", "yes", "0", "on"} {
		t.Setenv("TESTGEM_DEV", v)
		if Load().Dev {
			t.Errorf("TESTGEM_DEV=%q must not turn on the development mode (only \"1\" does)", v)
		}
	}
}

func TestGitHubSignInNeedsBothValues(t *testing.T) {
	for _, c := range []Config{{GitHubClientID: "id"}, {GitHubClientSecret: "secret"}, {}} {
		if c.GitHubEnabled() {
			t.Errorf("%+v: \"Continue with GitHub\" must be off", c)
		}
	}
}

// With no database address, the SQLite file is in the data folder, also in
// a data folder that the person chose.
func TestDefaultDatabaseFollowsTheDataFolder(t *testing.T) {
	clear(t)
	t.Setenv("TESTGEM_DATA_DIR", "/var/lib/testgem")
	if got := Load().DatabaseURL; got != "sqlite:/var/lib/testgem/testgem.db" {
		t.Fatalf("database address: %q", got)
	}
}

// The log warns when other machines can reach testgem with no encryption.
// An install that only this machine reaches gets no warning.
func TestPlainHTTP(t *testing.T) {
	for _, tt := range []struct {
		addr, public string
		local        bool   // only this machine can connect
		warn         string // a part of the warning, or "" for no warning
	}{
		{"127.0.0.1:8787", "http://localhost:8787", true, ""}, // the defaults
		{"localhost:8787", "http://127.0.0.1:8787", true, ""},
		{"[::1]:8787", "http://[::1]:8787", true, ""},
		{"127.0.0.1:8787", "http://testgem.localhost:8787", true, ""},
		// Behind a web server with HTTPS.
		{"127.0.0.1:8787", "https://tests.acme.dev", true, ""},
		{"0.0.0.0:8787", "https://tests.acme.dev", false, ""},
		// A public address with no encryption.
		{"127.0.0.1:8787", "http://tests.acme.dev", true, "TESTGEM_PUBLIC_URL (http://tests.acme.dev) is a plain HTTP address"},
		{"127.0.0.1:8787", "http://10.0.0.12:8787", true, "is a plain HTTP address"},
		{"127.0.0.1:8787", "http://localhost.acme.dev", true, "is a plain HTTP address"},
		// Open to the network, and the public address was not set.
		{"0.0.0.0:8787", "http://localhost:8787", false, "TESTGEM_ADDR is 0.0.0.0:8787"},
		{":8787", "http://localhost:8787", false, "TESTGEM_ADDR is :8787"},
		{"[::]:8787", "http://localhost:8787", false, "takes connections from other machines"},
		{"10.0.0.12:8787", "http://localhost:8787", false, "takes connections from other machines"},
		{"8787", "http://localhost:8787", false, "takes connections from other machines"}, // not host:port: not known to be local
		{"127.0.0.1:8787", "tests.acme.dev", true, "is not an address"},
	} {
		c := Config{Addr: tt.addr, PublicURL: tt.public}
		if got := c.ListensLocal(); got != tt.local {
			t.Errorf("ListensLocal with the address %q: %v, want %v", tt.addr, got, tt.local)
		}
		got := c.PlainHTTP()
		if (tt.warn == "") != (got == "") || !strings.Contains(got, tt.warn) {
			t.Errorf("PlainHTTP with %q and %q:\n got %q\nwant a text with %q", tt.addr, tt.public, got, tt.warn)
		}
		if got != "" && !strings.Contains(got, "https://") {
			t.Errorf("the warning must say what to do: %q", got)
		}
	}
}

// Package config reads the server settings from environment variables.
package config

import (
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Addr string // listen address
	// DatabaseURL is "postgres://…" for PostgreSQL, or "sqlite:path" for a
	// SQLite file. Empty: the SQLite file testgem.db in DataDir.
	DatabaseURL string
	// DatabaseDefault: TESTGEM_DATABASE_URL is empty, and DatabaseURL is the
	// SQLite file in the data folder.
	DatabaseDefault bool
	PublicURL       string // address people type in the browser, without a trailing slash
	Dev             bool   // true: the screens are served by the Vite dev server, not by this program

	// "Continue with GitHub" is off when these are empty.
	GitHubClientID     string
	GitHubClientSecret string

	// AnthropicBaseURL is the address of the Claude API. Empty: the real API.
	// Set it when the calls must go through a gateway of your company.
	AnthropicBaseURL string
	// VoyageBaseURL and GeminiBaseURL are the addresses of the embedding
	// providers. Empty: the real API. Set them for a gateway of your company.
	VoyageBaseURL string
	GeminiBaseURL string
	// GitHubAPI is the API address for issues and code. Empty: github.com.
	GitHubAPI string
	// SecretKey protects the AI key and the GitHub token in the database.
	// Empty: testgem keeps a key file in DataDir.
	SecretKey string
	DataDir   string
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func Load() Config {
	c := Config{
		Addr:               env("TESTGEM_ADDR", "127.0.0.1:8787"),
		DatabaseURL:        os.Getenv("TESTGEM_DATABASE_URL"),
		PublicURL:          strings.TrimRight(env("TESTGEM_PUBLIC_URL", "http://localhost:8787"), "/"),
		Dev:                os.Getenv("TESTGEM_DEV") == "1",
		GitHubClientID:     os.Getenv("TESTGEM_GITHUB_CLIENT_ID"),
		GitHubClientSecret: os.Getenv("TESTGEM_GITHUB_CLIENT_SECRET"),
		AnthropicBaseURL:   os.Getenv("TESTGEM_ANTHROPIC_BASE_URL"),
		VoyageBaseURL:      os.Getenv("TESTGEM_VOYAGE_BASE_URL"),
		GeminiBaseURL:      os.Getenv("TESTGEM_GEMINI_BASE_URL"),
		GitHubAPI:          os.Getenv("TESTGEM_GITHUB_API"),
		SecretKey:          os.Getenv("TESTGEM_SECRET_KEY"),
		DataDir:            env("TESTGEM_DATA_DIR", "data"),
	}
	if c.DatabaseURL == "" {
		c.DatabaseURL = "sqlite:" + filepath.Join(c.DataDir, "testgem.db")
		c.DatabaseDefault = true
	}
	return c
}

func (c Config) GitHubEnabled() bool {
	return c.GitHubClientID != "" && c.GitHubClientSecret != ""
}

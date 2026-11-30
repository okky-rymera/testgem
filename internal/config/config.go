// Package config reads the server settings from environment variables.
package config

import (
	"os"
	"strings"
)

type Config struct {
	Addr        string // listen address
	DatabaseURL string
	PublicURL   string // address people type in the browser, without a trailing slash
	Dev         bool   // true: the screens are served by the Vite dev server, not by this program

	// "Continue with GitHub" is off when these are empty.
	GitHubClientID     string
	GitHubClientSecret string

	// AnthropicBaseURL is the address of the Claude API. Empty: the real API.
	// Set it when the calls must go through a gateway of your company.
	AnthropicBaseURL string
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
		DatabaseURL:        env("TESTGEM_DATABASE_URL", "postgres://testgem:testgem@127.0.0.1:5433/testgem?sslmode=disable"),
		PublicURL:          strings.TrimRight(env("TESTGEM_PUBLIC_URL", "http://localhost:8787"), "/"),
		Dev:                os.Getenv("TESTGEM_DEV") == "1",
		GitHubClientID:     os.Getenv("TESTGEM_GITHUB_CLIENT_ID"),
		GitHubClientSecret: os.Getenv("TESTGEM_GITHUB_CLIENT_SECRET"),
		AnthropicBaseURL:   os.Getenv("TESTGEM_ANTHROPIC_BASE_URL"),
		GitHubAPI:          os.Getenv("TESTGEM_GITHUB_API"),
		SecretKey:          os.Getenv("TESTGEM_SECRET_KEY"),
		DataDir:            env("TESTGEM_DATA_DIR", "data"),
	}
	return c
}

func (c Config) GitHubEnabled() bool {
	return c.GitHubClientID != "" && c.GitHubClientSecret != ""
}

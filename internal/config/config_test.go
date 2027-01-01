package config

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// exampleConfigPaths returns the committed example files relative to this
// package directory, so every run keeps the examples valid.
func exampleConfigPaths() (gatewayPath, providersPath string) {
	return filepath.Join("..", "..", "config", "gateway.example.yaml"),
		filepath.Join("..", "..", "config", "providers.example.yaml")
}

// noEnv returns an empty environment so ambient variables cannot affect tests.
func noEnv() []string { return nil }

func findProvider(t *testing.T, cfg *Config, name string) Provider {
	t.Helper()
	for _, p := range cfg.Providers {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("provider %q not found", name)
	return Provider{}
}

func wantDuration(t *testing.T, label string, got *time.Duration, want time.Duration) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s = nil, want %s", label, want)
	}
	if *got != want {
		t.Errorf("%s = %s, want %s", label, *got, want)
	}
}

func TestLoad_ExampleFiles_Decodes(t *testing.T) {
	t.Parallel()

	gatewayPath, providersPath := exampleConfigPaths()
	cfg, err := Load(Options{
		GatewayPath:   gatewayPath,
		ProvidersPath: providersPath,
		Environ:       noEnv,
	})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Gateway.Listen != ":8080" {
		t.Errorf("gateway.listen = %q, want %q", cfg.Gateway.Listen, ":8080")
	}
	if len(cfg.Providers) != 4 {
		t.Fatalf("len(providers) = %d, want 4", len(cfg.Providers))
	}

	groq := findProvider(t, cfg, "groq")
	if groq.Type != ProviderTypeOpenAICompat {
		t.Errorf("groq.type = %q, want %q", groq.Type, ProviderTypeOpenAICompat)
	}
	if groq.BaseURL != "https://api.groq.com/openai/v1" {
		t.Errorf("groq.base_url = %q", groq.BaseURL)
	}
	if groq.APIKeyEnv != "GROQ_API_KEY" {
		t.Errorf("groq.api_key_env = %q, want %q", groq.APIKeyEnv, "GROQ_API_KEY")
	}
	wantDuration(t, "groq.timeout.connect", groq.Timeout.Connect, 2*time.Second)
	wantDuration(t, "groq.timeout.first_byte", groq.Timeout.FirstByte, 15*time.Second)
	wantDuration(t, "groq.timeout.idle", groq.Timeout.Idle, 30*time.Second)

	if len(groq.Models) != 2 {
		t.Fatalf("len(groq.models) = %d, want 2", len(groq.Models))
	}
	fast := groq.Models[0]
	if fast.ID != "openai/gpt-oss-20b" { // model IDs contain slashes
		t.Errorf("groq.models[0].id = %q, want %q", fast.ID, "openai/gpt-oss-20b")
	}
	if fast.Class != ModelClassFast {
		t.Errorf("groq.models[0].class = %q, want %q", fast.Class, ModelClassFast)
	}
	if fast.Price == nil || fast.Price.InPerMTok != 0 || fast.Price.OutPerMTok != 0 {
		t.Errorf("groq.models[0].price = %+v, want {0 0}", fast.Price)
	}
	if fast.ShadowPrice == nil || fast.ShadowPrice.InPerMTok != 0.10 || fast.ShadowPrice.OutPerMTok != 0.50 {
		t.Errorf("groq.models[0].shadow_price = %+v, want {0.10 0.50}", fast.ShadowPrice)
	}
	if fast.Quota == nil || fast.Quota.RPM != 30 || fast.Quota.RPD != 1000 || fast.Quota.TPD != 200000 {
		t.Errorf("groq.models[0].quota = %+v, want {30 1000 200000}", fast.Quota)
	}

	gemini := findProvider(t, cfg, "gemini")
	if gemini.BaseURL != "https://generativelanguage.googleapis.com/v1beta/openai" {
		t.Errorf("gemini.base_url = %q", gemini.BaseURL)
	}
	if gemini.APIKeyEnv != "GEMINI_API_KEY" {
		t.Errorf("gemini.api_key_env = %q, want %q", gemini.APIKeyEnv, "GEMINI_API_KEY")
	}

	ollama := findProvider(t, cfg, "ollama")
	if len(ollama.Models) != 1 || ollama.Models[0].ID != "qwen3:1.7b" {
		t.Errorf("ollama.models = %+v, want one model qwen3:1.7b", ollama.Models)
	}
	if ollama.Models[0].Class != ModelClassLocal {
		t.Errorf("ollama.models[0].class = %q, want %q", ollama.Models[0].Class, ModelClassLocal)
	}
	if ollama.Timeout.Connect != nil {
		t.Errorf("ollama.timeout.connect = %v, want nil (not configured)", *ollama.Timeout.Connect)
	}

	mock := findProvider(t, cfg, "mock")
	if mock.Type != ProviderTypeMock {
		t.Errorf("mock.type = %q, want %q", mock.Type, ProviderTypeMock)
	}
	if mock.BaseURL != "" || len(mock.Models) != 0 {
		t.Errorf("mock = %+v, want no base_url and no models", mock)
	}

	wantAliases := map[string][]string{
		"warden/fast":  {"groq/openai/gpt-oss-20b", "gemini/gemini-flash-lite", "ollama/qwen3:1.7b"},
		"warden/smart": {"groq/openai/gpt-oss-120b", "gemini/gemini-flash", "ollama/qwen3:1.7b"},
		"warden/local": {"ollama/qwen3:1.7b"},
	}
	if len(cfg.Aliases) != len(wantAliases) {
		t.Errorf("len(aliases) = %d, want %d", len(cfg.Aliases), len(wantAliases))
	}
	for name, want := range wantAliases {
		if got := cfg.Aliases[name]; !slices.Equal(got, want) {
			t.Errorf("aliases[%q] = %v, want %v", name, got, want)
		}
	}
}

func TestLoad_NoFiles_UsesDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := Load(Options{Environ: noEnv})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Gateway.Listen != ":8080" {
		t.Errorf("gateway.listen = %q, want %q", cfg.Gateway.Listen, ":8080")
	}
	if len(cfg.Providers) != 0 {
		t.Errorf("len(providers) = %d, want 0", len(cfg.Providers))
	}
	if len(cfg.Aliases) != 0 {
		t.Errorf("len(aliases) = %d, want 0", len(cfg.Aliases))
	}
}

func TestLoad_MissingFiles_Skipped(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfg, err := Load(Options{
		GatewayPath:   filepath.Join(dir, "gateway.yaml"),
		ProvidersPath: filepath.Join(dir, "providers.yaml"),
		Environ:       noEnv,
	})
	if err != nil {
		t.Fatalf("Load() error = %v, want nil for missing files", err)
	}
	if cfg.Gateway.Listen != ":8080" {
		t.Errorf("gateway.listen = %q, want %q", cfg.Gateway.Listen, ":8080")
	}
}

func TestLoad_EnvOverride_Applies(t *testing.T) {
	t.Parallel()

	gatewayPath, _ := exampleConfigPaths()

	customGateway := filepath.Join(t.TempDir(), "gateway.yaml")
	if err := os.WriteFile(customGateway, []byte("gateway:\n  listen: \":8081\"\n"), 0o600); err != nil {
		t.Fatalf("write temp gateway config: %v", err)
	}

	tests := []struct {
		name        string
		gatewayPath string
		environ     []string
		wantListen  string
	}{
		{
			name:       "defaults only",
			wantListen: ":8080",
		},
		{
			name:        "example yaml only",
			gatewayPath: gatewayPath,
			wantListen:  ":8080",
		},
		{
			name:        "yaml file overrides default",
			gatewayPath: customGateway,
			wantListen:  ":8081",
		},
		{
			name:        "env overrides yaml",
			gatewayPath: customGateway,
			environ:     []string{"WARDEN_GATEWAY__LISTEN=:9000"},
			wantListen:  ":9000",
		},
		{
			name:       "env without yaml",
			environ:    []string{"WARDEN_GATEWAY__LISTEN=:9001"},
			wantListen: ":9001",
		},
		{
			name:        "unrelated env is ignored",
			gatewayPath: gatewayPath,
			environ: []string{
				"GROQ_API_KEY=sk-test-not-a-real-key",
				"DATABASE_URL=postgres://user:pass@localhost:5432/warden",
			},
			wantListen: ":8080",
		},
		{
			name:        "single underscore is not nesting",
			gatewayPath: gatewayPath,
			environ:     []string{"WARDEN_GATEWAY_LISTEN=:9000"},
			wantListen:  ":8080",
		},
		{
			name:        "prefix WARDENISH is not WARDEN_",
			gatewayPath: gatewayPath,
			environ:     []string{"WARDENISH_GATEWAY__LISTEN=:9999"},
			wantListen:  ":8080",
		},
		{
			name:        "prefix XWARDEN is not WARDEN_",
			gatewayPath: gatewayPath,
			environ:     []string{"XWARDEN_GATEWAY__LISTEN=:9999"},
			wantListen:  ":8080",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			environ := tt.environ
			cfg, err := Load(Options{
				GatewayPath: tt.gatewayPath,
				Environ:     func() []string { return environ },
			})
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if cfg.Gateway.Listen != tt.wantListen {
				t.Errorf("gateway.listen = %q, want %q", cfg.Gateway.Listen, tt.wantListen)
			}
		})
	}
}

func TestLoad_UnknownWardenVar_Ignored(t *testing.T) {
	t.Parallel()

	gatewayPath, _ := exampleConfigPaths()
	cfg, err := Load(Options{
		GatewayPath: gatewayPath,
		Environ: func() []string {
			return []string{"WARDEN_API_KEY=secret-x", "WARDEN_LOG_PROMPTS=true"}
		},
	})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Gateway.Listen != ":8080" {
		t.Errorf("gateway.listen = %q, want %q", cfg.Gateway.Listen, ":8080")
	}
	if strings.Contains(fmt.Sprintf("%+v", cfg), "secret-x") {
		t.Errorf("config contains unknown WARDEN_ env value: %+v", cfg)
	}
}

// TestLoad_ProcessEnv_Overrides checks the default wiring to os.Environ.
func TestLoad_ProcessEnv_Overrides(t *testing.T) {
	// Ambient WARDEN_* variables would otherwise influence the result; remove
	// them for the duration of the test and restore them afterwards.
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(name, EnvPrefix) {
			continue
		}
		value, _ := os.LookupEnv(name)
		if err := os.Unsetenv(name); err != nil {
			t.Fatalf("unset %s: %v", name, err)
		}
		t.Cleanup(func() { _ = os.Setenv(name, value) })
	}

	gatewayPath, _ := exampleConfigPaths()
	t.Setenv("WARDEN_GATEWAY__LISTEN", ":9100")

	cfg, err := Load(Options{GatewayPath: gatewayPath})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Gateway.Listen != ":9100" {
		t.Errorf("gateway.listen = %q, want %q", cfg.Gateway.Listen, ":9100")
	}
}

func TestLoad_SecretsNotLeaked(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	gatewayPath := filepath.Join(dir, "gateway.yaml")
	if err := os.WriteFile(gatewayPath, []byte("gateway:\n  listen: \"not-an-addr\"\n"), 0o600); err != nil {
		t.Fatalf("write temp gateway config: %v", err)
	}

	environ := func() []string {
		return []string{"GROQ_API_KEY=sk-test-secret", "ADMIN_TOKEN=adm-test-secret"}
	}
	secrets := []string{"sk-test-secret", "adm-test-secret"}

	cfg, err := Load(Options{GatewayPath: gatewayPath, Environ: environ})
	if err == nil {
		t.Fatal("Load() = nil, want validation error")
	}
	for _, secret := range secrets {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error leaks secret %q: %v", secret, err)
		}
		if strings.Contains(fmt.Sprintf("%+v", cfg), secret) {
			t.Errorf("config leaks secret %q: %+v", secret, cfg)
		}
	}

	// A valid load must not promote provider secrets into config values either.
	if err := os.WriteFile(gatewayPath, []byte("gateway:\n  listen: \":8080\"\n"), 0o600); err != nil {
		t.Fatalf("write temp gateway config: %v", err)
	}
	cfg, err = Load(Options{GatewayPath: gatewayPath, Environ: environ})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Gateway.Listen != ":8080" {
		t.Errorf("gateway.listen = %q, want %q", cfg.Gateway.Listen, ":8080")
	}
	for _, secret := range secrets {
		if strings.Contains(fmt.Sprintf("%+v", cfg), secret) {
			t.Errorf("config leaks secret %q: %+v", secret, cfg)
		}
	}
}

func TestValidate_InvalidConfig_ReportsFieldPath(t *testing.T) {
	t.Parallel()

	validConfig := func() *Config {
		return &Config{
			Gateway: GatewayConfig{Listen: ":8080"},
			Providers: []Provider{
				{
					Name:    "groq",
					Type:    ProviderTypeOpenAICompat,
					BaseURL: "https://api.groq.com/openai/v1",
					Models:  []Model{{ID: "openai/gpt-oss-20b", Class: ModelClassFast}},
				},
				{Name: "mock", Type: ProviderTypeMock},
			},
			Aliases: map[string][]string{
				"warden/fast": {"groq/openai/gpt-oss-20b"},
			},
		}
	}

	tests := []struct {
		name            string
		mutate          func(c *Config)
		wantContains    []string
		wantNotContains []string
	}{
		{
			name:         "missing base_url on openai_compat provider",
			mutate:       func(c *Config) { c.Providers[0].BaseURL = "" },
			wantContains: []string{"providers[0].base_url", "required for type openai_compat"},
		},
		{
			name:         "base_url with unsupported scheme",
			mutate:       func(c *Config) { c.Providers[0].BaseURL = "ftp://api.groq.com" },
			wantContains: []string{"providers[0].base_url", "http"},
		},
		{
			name:            "invalid base_url value is not echoed",
			mutate:          func(c *Config) { c.Providers[0].BaseURL = "ftp://user:AIzaSECRET@example.com" },
			wantContains:    []string{"providers[0].base_url", "http"},
			wantNotContains: []string{"AIzaSECRET", "example.com", "user:"},
		},
		{
			name:            "base_url with credentials is rejected and not echoed",
			mutate:          func(c *Config) { c.Providers[0].BaseURL = "https://user:pass@example.com/v1?key=AIzaSECRET" },
			wantContains:    []string{"providers[0].base_url", "credentials"},
			wantNotContains: []string{"pass", "AIzaSECRET", "example.com"},
		},
		{
			name:         "base_url not absolute",
			mutate:       func(c *Config) { c.Providers[0].BaseURL = "/openai/v1" },
			wantContains: []string{"providers[0].base_url"},
		},
		{
			name:         "alias to unknown model",
			mutate:       func(c *Config) { c.Aliases["warden/fast"] = []string{"groq/missing-model"} },
			wantContains: []string{`aliases["warden/fast"][0]`, `unknown model`, "groq/missing-model"},
		},
		{
			name:         "alias to unknown provider",
			mutate:       func(c *Config) { c.Aliases["warden/fast"] = []string{"nope/model-x"} },
			wantContains: []string{`aliases["warden/fast"][0]`, `unknown provider "nope"`, "nope/model-x"},
		},
		{
			name:         "alias candidate without slash",
			mutate:       func(c *Config) { c.Aliases["warden/fast"] = []string{"gpt-oss-20b"} },
			wantContains: []string{`aliases["warden/fast"][0]`, "provider/model"},
		},
		{
			name:         "alias with empty candidate list",
			mutate:       func(c *Config) { c.Aliases["warden/empty"] = []string{} },
			wantContains: []string{`aliases["warden/empty"]`, "at least one candidate"},
		},
		{
			name:         "duplicate provider names",
			mutate:       func(c *Config) { c.Providers = append(c.Providers, Provider{Name: "mock", Type: ProviderTypeMock}) },
			wantContains: []string{"providers[2].name", "duplicate provider name"},
		},
		{
			name:         "provider missing name",
			mutate:       func(c *Config) { c.Providers[1].Name = "" },
			wantContains: []string{"providers[1].name", "required"},
		},
		{
			name:         "provider name with slash",
			mutate:       func(c *Config) { c.Providers[0].Name = "my/provider" },
			wantContains: []string{"providers[0].name", "lowercase"},
		},
		{
			name:         "provider name uppercase",
			mutate:       func(c *Config) { c.Providers[0].Name = "Groq" },
			wantContains: []string{"providers[0].name", "lowercase"},
		},
		{
			name:         "empty provider type",
			mutate:       func(c *Config) { c.Providers[0].Type = "" },
			wantContains: []string{"providers[0].type", "required"},
		},
		{
			name:         "unknown provider type",
			mutate:       func(c *Config) { c.Providers[0].Type = "grpc" },
			wantContains: []string{"providers[0].type", "openai_compat", "mock"},
		},
		{
			name:         "openai_compat provider without models",
			mutate:       func(c *Config) { c.Providers[0].Models = nil; c.Aliases = nil },
			wantContains: []string{"providers[0].models", "at least one model"},
		},
		{
			name:         "model missing id",
			mutate:       func(c *Config) { c.Providers[0].Models = append(c.Providers[0].Models, Model{Class: ModelClassFast}) },
			wantContains: []string{"providers[0].models[1].id", "required"},
		},
		{
			name: "duplicate model id within provider",
			mutate: func(c *Config) {
				c.Providers[0].Models = append(c.Providers[0].Models, Model{ID: "openai/gpt-oss-20b"})
			},
			wantContains: []string{"providers[0].models[1].id", "duplicate model id"},
		},
		{
			name:         "unknown model class",
			mutate:       func(c *Config) { c.Providers[0].Models[0].Class = "turbo" },
			wantContains: []string{"providers[0].models[0].class", "fast", "smart", "local"},
		},
		{
			name:         "negative price",
			mutate:       func(c *Config) { c.Providers[0].Models[0].Price = &Price{InPerMTok: -0.5} },
			wantContains: []string{"providers[0].models[0].price.in_per_mtok", ">= 0"},
		},
		{
			name:         "negative shadow price",
			mutate:       func(c *Config) { c.Providers[0].Models[0].ShadowPrice = &Price{OutPerMTok: -1} },
			wantContains: []string{"providers[0].models[0].shadow_price.out_per_mtok"},
		},
		{
			name:         "negative quota",
			mutate:       func(c *Config) { c.Providers[0].Models[0].Quota = &Quota{RPM: -1} },
			wantContains: []string{"providers[0].models[0].quota.rpm", ">= 0"},
		},
		{
			name:         "invalid gateway listen without port",
			mutate:       func(c *Config) { c.Gateway.Listen = "8080" },
			wantContains: []string{"gateway.listen"},
		},
		{
			name:         "gateway listen port out of range",
			mutate:       func(c *Config) { c.Gateway.Listen = ":70000" },
			wantContains: []string{"gateway.listen", "65535"},
		},
		{
			name:            "gateway listen non-numeric port",
			mutate:          func(c *Config) { c.Gateway.Listen = "localhost:http" },
			wantContains:    []string{"gateway.listen", "port"},
			wantNotContains: []string{"http"},
		},
		{
			name:            "invalid gateway listen value is not echoed",
			mutate:          func(c *Config) { c.Gateway.Listen = "s3cr3t-no-colon" },
			wantContains:    []string{"gateway.listen", "host:port"},
			wantNotContains: []string{"s3cr3t"},
		},
		{
			name:         "empty gateway listen reports only required",
			mutate:       func(c *Config) { c.Gateway.Listen = "" },
			wantContains: []string{"gateway.listen: is required"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := validConfig()
			tt.mutate(cfg)

			err := cfg.Validate()
			if err == nil {
				t.Fatal("Validate() = nil, want error")
			}
			for _, want := range tt.wantContains {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("Validate() error = %q, want it to contain %q", err, want)
				}
			}
			for _, unwanted := range tt.wantNotContains {
				if strings.Contains(err.Error(), unwanted) {
					t.Errorf("Validate() error = %q, want it not to contain %q", err, unwanted)
				}
			}
		})
	}
}

func TestValidate_APIKeyEnv(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		value        string
		wantContains []string // empty means valid
	}{
		{name: "valid env var name", value: "GROQ_API_KEY"},
		{name: "empty is allowed", value: ""},
		{name: "key-like value rejected", value: "gsk_live_abc", wantContains: []string{"providers[0].api_key_env", "environment variable name"}},
		{name: "uppercase key prefix rejected", value: "GSK_LIVE_ABC", wantContains: []string{"providers[0].api_key_env", "environment variable name"}},
		{name: "spaces rejected", value: "not a var", wantContains: []string{"providers[0].api_key_env", "environment variable name"}},
		{name: "lowercase name rejected", value: "groq_api_key", wantContains: []string{"providers[0].api_key_env", "environment variable name"}},
		{name: "leading digit rejected", value: "1GROQ_KEY", wantContains: []string{"providers[0].api_key_env", "environment variable name"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := &Config{
				Gateway: GatewayConfig{Listen: ":8080"},
				Providers: []Provider{{
					Name:      "groq",
					Type:      ProviderTypeOpenAICompat,
					BaseURL:   "https://api.groq.com/openai/v1",
					APIKeyEnv: tt.value,
					Models:    []Model{{ID: "openai/gpt-oss-20b", Class: ModelClassFast}},
				}},
			}

			err := cfg.Validate()
			if len(tt.wantContains) == 0 {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatal("Validate() = nil, want error")
			}
			for _, want := range tt.wantContains {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("Validate() error = %q, want it to contain %q", err, want)
				}
			}
			if strings.Contains(err.Error(), tt.value) && tt.value != "" {
				t.Errorf("Validate() error = %q, leaks api_key_env value %q", err, tt.value)
			}
		})
	}
}

func TestValidate_Timeout(t *testing.T) {
	t.Parallel()

	ptr := func(d time.Duration) *time.Duration { return &d }

	tests := []struct {
		name         string
		timeout      Timeout
		wantContains []string // empty means valid
	}{
		{
			name:    "omitted timeouts are allowed",
			timeout: Timeout{},
		},
		{
			name: "positive durations are allowed",
			timeout: Timeout{
				Connect:   ptr(2 * time.Second),
				FirstByte: ptr(15 * time.Second),
				Idle:      ptr(30 * time.Second),
			},
		},
		{
			name:         "explicit zero is rejected",
			timeout:      Timeout{Connect: ptr(0)},
			wantContains: []string{"providers[0].timeout.connect", "1ms", "2s"},
		},
		{
			name:         "negative is rejected",
			timeout:      Timeout{Idle: ptr(-time.Second)},
			wantContains: []string{"providers[0].timeout.idle", "1ms", "2s"},
		},
		{
			name:         "bare integer nanoseconds are rejected",
			timeout:      Timeout{FirstByte: ptr(2 * time.Nanosecond)},
			wantContains: []string{"providers[0].timeout.first_byte", "1ms", "2s"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := &Config{
				Gateway: GatewayConfig{Listen: ":8080"},
				Providers: []Provider{{
					Name:    "groq",
					Type:    ProviderTypeOpenAICompat,
					BaseURL: "https://api.groq.com/openai/v1",
					Timeout: tt.timeout,
					Models:  []Model{{ID: "openai/gpt-oss-20b", Class: ModelClassFast}},
				}},
			}

			err := cfg.Validate()
			if len(tt.wantContains) == 0 {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatal("Validate() = nil, want error")
			}
			for _, want := range tt.wantContains {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("Validate() error = %q, want it to contain %q", err, want)
				}
			}
		})
	}
}

func TestValidate_DuplicateProvider_KeepsFirstModels(t *testing.T) {
	t.Parallel()

	cfg := &Config{
		Gateway: GatewayConfig{Listen: ":8080"},
		Providers: []Provider{
			{
				Name:    "groq",
				Type:    ProviderTypeOpenAICompat,
				BaseURL: "https://api.groq.com/openai/v1",
				Models:  []Model{{ID: "model-a"}},
			},
			{
				Name:    "groq",
				Type:    ProviderTypeOpenAICompat,
				BaseURL: "https://api.groq.com/openai/v1",
				Models:  []Model{{ID: "model-b"}},
			},
		},
		Aliases: map[string][]string{"warden/fast": {"groq/model-a"}},
	}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() = nil, want duplicate-provider error")
	}
	msg := err.Error()
	if got := strings.Count(msg, "duplicate provider name"); got != 1 {
		t.Errorf("duplicate reported %d times, want 1: %s", got, msg)
	}
	if !strings.Contains(msg, "providers[1].name: duplicate provider name") {
		t.Errorf("Validate() error = %q, want duplicate error on providers[1].name", msg)
	}
	if strings.Contains(msg, "unknown model") {
		t.Errorf("Validate() error = %q, has spurious unknown model error for alias valid against the first provider", msg)
	}
}

func TestValidate_ValidConfig_NoError(t *testing.T) {
	t.Parallel()

	cfg := &Config{
		Gateway: GatewayConfig{Listen: ":8080"},
		Providers: []Provider{
			{
				Name:      "groq",
				Type:      ProviderTypeOpenAICompat,
				BaseURL:   "https://api.groq.com/openai/v1",
				APIKeyEnv: "GROQ_API_KEY",
				Models:    []Model{{ID: "openai/gpt-oss-20b", Class: ModelClassFast}},
			},
			{Name: "mock", Type: ProviderTypeMock},
		},
		Aliases: map[string][]string{"warden/fast": {"groq/openai/gpt-oss-20b"}},
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
}

func TestValidate_MockProviderWithoutBaseURLOrModels_Valid(t *testing.T) {
	t.Parallel()

	cfg := &Config{
		Gateway:   GatewayConfig{Listen: "127.0.0.1:8080"},
		Providers: []Provider{{Name: "mock", Type: ProviderTypeMock}},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
}

func TestValidate_MultipleProblems_AllReported(t *testing.T) {
	t.Parallel()

	cfg := &Config{
		Gateway: GatewayConfig{Listen: "not-an-addr"},
		Providers: []Provider{
			{Name: "groq", Type: ProviderTypeOpenAICompat, Models: []Model{{ID: "m"}}},
		},
		Aliases: map[string][]string{"warden/fast": {"groq/other"}},
	}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() = nil, want error")
	}
	for _, want := range []string{
		"gateway.listen",
		"providers[0].base_url",
		`aliases["warden/fast"][0]`,
		"groq/other",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Validate() error = %q, want it to contain %q", err, want)
		}
	}
}

func TestLoad_InvalidFile_ReturnsError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		file         string // "gateway" or "providers"
		content      string
		wantContains []string
	}{
		{
			name:         "malformed gateway yaml",
			file:         "gateway",
			content:      "gateway: [unclosed\n",
			wantContains: []string{"gateway.yaml"},
		},
		{
			name:         "malformed providers yaml",
			file:         "providers",
			content:      "providers:\n  - name: [unclosed\n",
			wantContains: []string{"providers.yaml"},
		},
		{
			name:         "invalid duration",
			file:         "providers",
			content:      "providers:\n  - name: groq\n    type: openai_compat\n    base_url: https://api.groq.com/openai/v1\n    timeout: {connect: soon}\n    models:\n      - id: m\n",
			wantContains: []string{"connect"},
		},
		{
			name:         "explicit zero timeout is rejected",
			file:         "providers",
			content:      "providers:\n  - name: groq\n    type: openai_compat\n    base_url: https://api.groq.com/openai/v1\n    timeout: {connect: 0s}\n    models:\n      - id: m\n",
			wantContains: []string{"providers[0].timeout.connect", "1ms", "2s"},
		},
		{
			name:         "bare integer duration is rejected",
			file:         "providers",
			content:      "providers:\n  - name: groq\n    type: openai_compat\n    base_url: https://api.groq.com/openai/v1\n    timeout: {connect: 2}\n    models:\n      - id: m\n",
			wantContains: []string{"providers[0].timeout.connect", "1ms", "2s"},
		},
		{
			name:         "wrong type for providers",
			file:         "providers",
			content:      "providers: not-a-list\n",
			wantContains: []string{"providers"},
		},
		{
			name:         "missing base_url is reported with field path",
			file:         "providers",
			content:      "providers:\n  - name: groq\n    type: openai_compat\n    models:\n      - id: m\n",
			wantContains: []string{"providers[0].base_url", "required for type openai_compat"},
		},
		{
			name:         "alias to unknown model is reported with field path",
			file:         "providers",
			content:      "providers:\n  - name: groq\n    type: openai_compat\n    base_url: https://api.groq.com/openai/v1\n    models:\n      - id: m\naliases:\n  warden/fast: [groq/missing]\n",
			wantContains: []string{`aliases["warden/fast"][0]`, "groq/missing"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			gatewayPath := filepath.Join(dir, "gateway.yaml")
			providersPath := filepath.Join(dir, "providers.yaml")

			target := providersPath
			if tt.file == "gateway" {
				target = gatewayPath
			}
			if err := os.WriteFile(target, []byte(tt.content), 0o600); err != nil {
				t.Fatalf("write temp config: %v", err)
			}

			_, err := Load(Options{
				GatewayPath:   gatewayPath,
				ProvidersPath: providersPath,
				Environ:       noEnv,
			})
			if err == nil {
				t.Fatal("Load() = nil, want error")
			}
			for _, want := range tt.wantContains {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("Load() error = %q, want it to contain %q", err, want)
				}
			}
		})
	}
}

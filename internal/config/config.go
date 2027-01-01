package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// EnvPrefix marks the environment variables that Warden treats as config
// overrides. A double underscore in the name marks nesting, e.g.
// WARDEN_GATEWAY__LISTEN=:9000 sets gateway.listen. Variables without the
// prefix (provider secrets such as GROQ_API_KEY) are never config keys.
const EnvPrefix = "WARDEN_"

// Provider types accepted in providers.yaml.
const (
	ProviderTypeOpenAICompat = "openai_compat"
	ProviderTypeMock         = "mock"
)

// Model classes accepted in providers.yaml.
const (
	ModelClassFast  = "fast"
	ModelClassSmart = "smart"
	ModelClassLocal = "local"
)

// Config is the gateway's startup configuration, assembled from defaults,
// config/gateway.yaml, config/providers.yaml and WARDEN_* environment
// variables.
type Config struct {
	Gateway   GatewayConfig       `koanf:"gateway"`
	Providers []Provider          `koanf:"providers" validate:"dive"`
	Aliases   map[string][]string `koanf:"aliases"`
}

// GatewayConfig holds settings for the public gateway listener.
type GatewayConfig struct {
	// Listen is the host:port the public HTTP server binds to.
	Listen string `koanf:"listen" validate:"required"`
}

// Provider is one upstream configured in providers.yaml.
type Provider struct {
	Name      string  `koanf:"name" validate:"required"`
	Type      string  `koanf:"type" validate:"required,oneof=openai_compat mock"`
	BaseURL   string  `koanf:"base_url"`
	APIKeyEnv string  `koanf:"api_key_env"`
	Timeout   Timeout `koanf:"timeout"`
	Models    []Model `koanf:"models" validate:"dive"`
}

// Timeout bounds the stages of a provider call. Each field is optional; nil
// means "not configured" and the adapter's default applies.
type Timeout struct {
	Connect   *time.Duration `koanf:"connect"`
	FirstByte *time.Duration `koanf:"first_byte"`
	Idle      *time.Duration `koanf:"idle"`
}

// Model is one model served by a provider.
type Model struct {
	ID          string `koanf:"id" validate:"required"`
	Class       string `koanf:"class" validate:"omitempty,oneof=fast smart local"`
	Price       *Price `koanf:"price"`
	ShadowPrice *Price `koanf:"shadow_price"`
	Quota       *Quota `koanf:"quota"`
}

// Price is a per-million-token price in US dollars.
type Price struct {
	InPerMTok  float64 `koanf:"in_per_mtok" validate:"gte=0"`
	OutPerMTok float64 `koanf:"out_per_mtok" validate:"gte=0"`
}

// Quota is a provider-side rate limit for one model.
type Quota struct {
	RPM int `koanf:"rpm" validate:"gte=0"`
	RPD int `koanf:"rpd" validate:"gte=0"`
	TPD int `koanf:"tpd" validate:"gte=0"`
}

// Options controls Load.
type Options struct {
	// GatewayPath and ProvidersPath are the YAML files to read. An empty path
	// or a path that does not exist is skipped, so the gateway can start
	// without local copies of the example files.
	GatewayPath   string
	ProvidersPath string
	// Environ returns environment entries in "KEY=VALUE" form, like
	// os.Environ. Nil uses the process environment.
	Environ func() []string
}

// Load assembles the configuration from, in order of increasing precedence:
// built-in defaults, the gateway YAML file, the providers YAML file, and
// WARDEN_* environment variables. The result is validated before it is
// returned; an error lists every problem found.
func Load(opts Options) (*Config, error) {
	k := koanf.New(".")
	if err := k.Load(confmap.Provider(defaults(), "."), nil); err != nil {
		return nil, fmt.Errorf("load config defaults: %w", err)
	}
	for _, path := range []string{opts.GatewayPath, opts.ProvidersPath} {
		if err := loadFile(k, path); err != nil {
			return nil, err
		}
	}
	if err := k.Load(envProvider(opts.Environ), nil); err != nil {
		return nil, fmt.Errorf("load config from env: %w", err)
	}

	var cfg Config
	if err := k.UnmarshalWithConf("", &cfg, koanf.UnmarshalConf{Tag: "koanf"}); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// defaults returns a fresh map so no mutable global state is shared.
func defaults() map[string]any {
	return map[string]any{
		"gateway": map[string]any{"listen": ":8080"},
	}
}

func loadFile(k *koanf.Koanf, path string) error {
	if path == "" {
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil // optional file: missing config uses defaults and env
		}
		return fmt.Errorf("stat config file %q: %w", path, err)
	}
	if err := k.Load(file.Provider(path), yaml.Parser()); err != nil {
		return fmt.Errorf("load config file %q: %w", path, err)
	}
	return nil
}

func envProvider(environ func() []string) *env.Env {
	return env.Provider(".", env.Opt{
		Prefix:      EnvPrefix,
		EnvironFunc: environ,
		TransformFunc: func(key, value string) (string, any) {
			// WARDEN_GATEWAY__LISTEN=:9000 -> gateway.listen
			key = strings.TrimPrefix(key, EnvPrefix)
			key = strings.ToLower(key)
			key = strings.ReplaceAll(key, "__", ".")
			return key, value
		},
	})
}

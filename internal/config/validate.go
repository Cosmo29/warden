package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
)

// Validate checks the configuration for tag and semantic errors and reports
// every problem it finds in one error. Each message starts with the offending
// field path, for example "providers[0].base_url: ...". Values that may carry
// secrets (URLs, listen addresses, api_key_env) are never echoed back.
func (c *Config) Validate() error {
	var problems []error

	v := validator.New()
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name, _, _ := strings.Cut(fld.Tag.Get("koanf"), ",")
		if name == "" || name == "-" {
			return fld.Name
		}
		return name
	})
	if err := v.Struct(c); err != nil {
		var fieldErrs validator.ValidationErrors
		if !errors.As(err, &fieldErrs) {
			return fmt.Errorf("validate config: %w", err)
		}
		for _, fe := range fieldErrs {
			path := strings.TrimPrefix(fe.Namespace(), "Config.")
			problems = append(problems, fmt.Errorf("%s: %s", path, fieldMessage(fe)))
		}
	}

	problems = append(problems, c.validateGateway()...)
	problems = append(problems, c.validateProviders()...)
	problems = append(problems, c.validateAliases()...)

	return errors.Join(problems...)
}

func fieldMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "oneof":
		allowed := strings.ReplaceAll(fe.Param(), " ", ", ")
		return fmt.Sprintf("must be one of %s (got %q)", allowed, fe.Value())
	case "gte":
		return fmt.Sprintf("must be >= %s (got %v)", fe.Param(), fe.Value())
	default:
		return fe.Error()
	}
}

func (c *Config) validateGateway() []error {
	if c.Gateway.Listen == "" {
		return nil // reported once as required by tag validation
	}
	if err := validateListenAddr(c.Gateway.Listen); err != nil {
		return []error{fmt.Errorf("gateway.listen: %w", err)}
	}
	return nil
}

// validateListenAddr checks that addr is a "host:port" pair with a numeric
// port in 1..65535. The host may be empty (":8080" listens on all interfaces).
// The raw address is not echoed in errors in case it contains a credential.
func validateListenAddr(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return errors.New("must be host:port such as \":8080\" or \"127.0.0.1:8080\"")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return errors.New("port must be a number between 1 and 65535")
	}
	return nil
}

func (c *Config) validateProviders() []error {
	var problems []error
	indexByName := make(map[string]int, len(c.Providers))

	for i, p := range c.Providers {
		path := fmt.Sprintf("providers[%d]", i)

		if p.Name != "" {
			if !isProviderName(p.Name) {
				problems = append(problems, fmt.Errorf(
					"%s.name: must be lowercase letters, digits, \"_\" or \"-\", starting with a letter or digit", path))
			}
			if prev, ok := indexByName[p.Name]; ok {
				problems = append(problems, fmt.Errorf(
					"%s.name: duplicate provider name %q (first defined at providers[%d])", path, p.Name, prev))
			} else {
				indexByName[p.Name] = i
			}
		}

		if p.APIKeyEnv != "" && (!isEnvVarName(p.APIKeyEnv) || hasKeyPrefix(p.APIKeyEnv)) {
			problems = append(problems, fmt.Errorf("%s.api_key_env: must be an environment variable name, not a key", path))
		}

		switch p.Type {
		case ProviderTypeOpenAICompat:
			if p.BaseURL == "" {
				problems = append(problems, fmt.Errorf("%s.base_url: required for type %s", path, ProviderTypeOpenAICompat))
			} else if err := validateBaseURL(p.BaseURL); err != nil {
				problems = append(problems, fmt.Errorf("%s.base_url: %w", path, err))
			}
			if len(p.Models) == 0 {
				problems = append(problems, fmt.Errorf("%s.models: at least one model is required for type %s", path, ProviderTypeOpenAICompat))
			}
		case ProviderTypeMock:
			// The mock provider needs neither base_url nor models.
		default:
			// Unknown types are already reported by the struct tag validation.
		}

		problems = append(problems, validateTimeout(path+".timeout", p.Timeout)...)
		problems = append(problems, validateModelIDs(path+".models", p.Models)...)
	}

	return problems
}

// isProviderName reports whether s matches ^[a-z0-9][a-z0-9_-]*$.
func isProviderName(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range []byte(s) {
		isLower := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		switch {
		case i == 0 && (isLower || isDigit):
		case i > 0 && (isLower || isDigit || c == '_' || c == '-'):
		default:
			return false
		}
	}
	return true
}

// isEnvVarName reports whether s matches ^[A-Z][A-Z0-9_]*$.
func isEnvVarName(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range []byte(s) {
		isUpper := c >= 'A' && c <= 'Z'
		isDigit := c >= '0' && c <= '9'
		switch {
		case isUpper:
		case i > 0 && (isDigit || c == '_'):
		default:
			return false
		}
	}
	return true
}

// hasKeyPrefix reports whether s looks like an API key rather than an
// environment variable name (sk-..., gsk_..., AIza...).
func hasKeyPrefix(s string) bool {
	lower := strings.ToLower(s)
	for _, prefix := range []string{"sk-", "gsk_", "aiza"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// validateBaseURL checks that raw is an absolute http(s) URL without embedded
// credentials. The raw value is never echoed in the error because it may
// contain a user:pass@ pair or a ?key= query parameter.
func validateBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("must be an absolute http or https URL")
	}
	if u.User != nil {
		return errors.New("must not include credentials (userinfo); put the API key in the environment and name it with api_key_env")
	}
	return nil
}

// validateTimeout requires each configured timeout to be at least 1ms. A bare
// YAML integer decodes as nanoseconds, so values below 1ms almost certainly
// mean a missing unit.
func validateTimeout(path string, t Timeout) []error {
	var problems []error
	fields := []struct {
		name  string
		value *time.Duration
	}{
		{name: "connect", value: t.Connect},
		{name: "first_byte", value: t.FirstByte},
		{name: "idle", value: t.Idle},
	}
	for _, f := range fields {
		if f.value != nil && *f.value < time.Millisecond {
			problems = append(problems, fmt.Errorf(
				"%s.%s: must be at least 1ms; use a duration string such as \"2s\" (got %s)", path, f.name, *f.value))
		}
	}
	return problems
}

func validateModelIDs(path string, models []Model) []error {
	var problems []error
	seen := make(map[string]bool, len(models))
	for i, m := range models {
		if m.ID == "" {
			continue // already reported as required by tag validation
		}
		if seen[m.ID] {
			problems = append(problems, fmt.Errorf("%s[%d].id: duplicate model id %q", path, i, m.ID))
		}
		seen[m.ID] = true
	}
	return problems
}

func (c *Config) validateAliases() []error {
	// Keep the first provider's model set when names are duplicated, so a later
	// duplicate cannot make aliases valid against the first provider look
	// broken. The duplicate itself is reported once by validateProviders.
	known := make(map[string]map[string]bool, len(c.Providers))
	for _, p := range c.Providers {
		if p.Name == "" {
			continue
		}
		if _, exists := known[p.Name]; exists {
			continue
		}
		models := make(map[string]bool, len(p.Models))
		for _, m := range p.Models {
			models[m.ID] = true
		}
		known[p.Name] = models
	}

	names := make([]string, 0, len(c.Aliases))
	for name := range c.Aliases {
		names = append(names, name)
	}
	sort.Strings(names) // deterministic error order

	var problems []error
	for _, name := range names {
		aliasPath := fmt.Sprintf("aliases[%q]", name)
		if name == "" {
			problems = append(problems, fmt.Errorf("aliases: alias name must not be empty"))
		}
		candidates := c.Aliases[name]
		if len(candidates) == 0 {
			problems = append(problems, fmt.Errorf("%s: must have at least one candidate", aliasPath))
			continue
		}
		for i, candidate := range candidates {
			path := fmt.Sprintf("%s[%d]", aliasPath, i)
			// Model IDs may contain slashes (openai/gpt-oss-20b), so only the
			// first slash separates the provider from the model.
			providerName, modelID, ok := strings.Cut(candidate, "/")
			if !ok || providerName == "" || modelID == "" {
				problems = append(problems, fmt.Errorf("%s: %q must be in \"provider/model\" form", path, candidate))
				continue
			}
			models, ok := known[providerName]
			if !ok {
				problems = append(problems, fmt.Errorf("%s: unknown provider %q in %q", path, providerName, candidate))
				continue
			}
			if !models[modelID] {
				problems = append(problems, fmt.Errorf("%s: unknown model %q", path, candidate))
			}
		}
	}

	return problems
}

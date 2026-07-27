package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	BindAddr             string
	MetricsBindAddr      string
	Namespace            string
	MinTTLSeconds        int
	DefaultTTLSeconds    int
	MaxTTLSeconds        int
	MetricsEnabled       bool
	AuditLogEnabled      bool
	BootstrapAPIServer   string
	BootstrapClusterName string
	BootstrapCAFile      string
}

func Load() (Config, error) {
	minTTL, err := envIntOrDefault("ISSUER_MIN_TTL_SECONDS", defaultMinTTLSeconds)
	if err != nil {
		return Config{}, err
	}
	defaultTTL, err := envIntOrDefault("ISSUER_DEFAULT_TTL_SECONDS", defaultTTLSeconds)
	if err != nil {
		return Config{}, err
	}
	maxTTL, err := envIntOrDefault("ISSUER_MAX_TTL_SECONDS", defaultMaxTTLSeconds)
	if err != nil {
		return Config{}, err
	}
	metricsEnabled, err := envBoolOrDefault("ISSUER_METRICS_ENABLED", true)
	if err != nil {
		return Config{}, err
	}
	auditEnabled, err := envBoolOrDefault("ISSUER_AUDIT_LOG", true)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		BindAddr:             envOrDefault("ISSUER_BIND_ADDR", defaultBindAddr),
		MetricsBindAddr:      envOrDefault("ISSUER_METRICS_BIND_ADDR", defaultMetricsBindAddr),
		Namespace:            envOrDefault("ISSUER_NAMESPACE", defaultNamespace),
		MinTTLSeconds:        minTTL,
		DefaultTTLSeconds:    defaultTTL,
		MaxTTLSeconds:        maxTTL,
		MetricsEnabled:       metricsEnabled,
		AuditLogEnabled:      auditEnabled,
		BootstrapAPIServer:   strings.TrimSpace(os.Getenv("ISSUER_BOOTSTRAP_API_SERVER")),
		BootstrapClusterName: envOrDefault("ISSUER_BOOTSTRAP_CLUSTER_NAME", defaultClusterName),
		BootstrapCAFile:      envOrDefault("ISSUER_BOOTSTRAP_CA_FILE", defaultBootstrapCAFile),
	}

	return cfg, cfg.Validate()
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.BindAddr) == "" {
		return errors.New("bind address is required")
	}
	if c.MetricsEnabled {
		if strings.TrimSpace(c.MetricsBindAddr) == "" {
			return errors.New("metrics bind address is required when metrics are enabled")
		}
		if bindAddressesOverlap(c.BindAddr, c.MetricsBindAddr) {
			return errors.New("api and metrics bind addresses must be distinct")
		}
	}
	if c.Namespace != defaultNamespace {
		return fmt.Errorf("unsupported namespace %q", c.Namespace)
	}
	if c.MinTTLSeconds <= 0 || c.DefaultTTLSeconds <= 0 || c.MaxTTLSeconds <= 0 {
		return errors.New("ttl values must be positive")
	}
	if c.MinTTLSeconds > c.DefaultTTLSeconds || c.DefaultTTLSeconds > c.MaxTTLSeconds {
		return errors.New("ttl values must satisfy min <= default <= max")
	}
	if strings.TrimSpace(c.BootstrapAPIServer) == "" {
		return errors.New("ISSUER_BOOTSTRAP_API_SERVER is required")
	}
	if err := validateBootstrapAPIServer(c.BootstrapAPIServer); err != nil {
		return err
	}
	if strings.TrimSpace(c.BootstrapClusterName) == "" {
		return errors.New("bootstrap cluster name is required")
	}
	if strings.TrimSpace(c.BootstrapCAFile) == "" {
		return errors.New("bootstrap ca file is required")
	}
	return nil
}

func bindAddressesOverlap(first, second string) bool {
	firstHost, firstPort, firstErr := net.SplitHostPort(strings.TrimSpace(first))
	secondHost, secondPort, secondErr := net.SplitHostPort(strings.TrimSpace(second))
	if firstErr != nil || secondErr != nil {
		return strings.EqualFold(strings.TrimSpace(first), strings.TrimSpace(second))
	}
	firstPortNumber, firstPortErr := strconv.Atoi(firstPort)
	secondPortNumber, secondPortErr := strconv.Atoi(secondPort)
	if firstPortErr != nil || secondPortErr != nil || firstPortNumber != secondPortNumber {
		return false
	}

	firstHost = strings.ToLower(firstHost)
	secondHost = strings.ToLower(secondHost)
	if firstHost == secondHost || isWildcardHost(firstHost) || isWildcardHost(secondHost) {
		return true
	}
	firstIP := net.ParseIP(firstHost)
	secondIP := net.ParseIP(secondHost)
	return firstIP != nil && secondIP != nil && firstIP.Equal(secondIP)
}

func isWildcardHost(host string) bool {
	return host == "" || host == "0.0.0.0" || host == "::"
}

func validateBootstrapAPIServer(value string) error {
	parsed, err := url.Parse(value)
	if err != nil {
		return fmt.Errorf("ISSUER_BOOTSTRAP_API_SERVER must be a valid URL: %w", err)
	}
	if parsed.Scheme != "https" {
		return errors.New("ISSUER_BOOTSTRAP_API_SERVER must use https")
	}
	if parsed.Hostname() == "" {
		return errors.New("ISSUER_BOOTSTRAP_API_SERVER must include a host")
	}
	if err := validateBootstrapAPIServerPort(parsed); err != nil {
		return err
	}
	if parsed.User != nil {
		return errors.New("ISSUER_BOOTSTRAP_API_SERVER must not include user info")
	}
	if parsed.RawQuery != "" {
		return errors.New("ISSUER_BOOTSTRAP_API_SERVER must not include a query string")
	}
	if parsed.Fragment != "" {
		return errors.New("ISSUER_BOOTSTRAP_API_SERVER must not include a fragment")
	}
	if parsed.Path != "" {
		return errors.New("ISSUER_BOOTSTRAP_API_SERVER must not include a path")
	}
	return nil
}

func validateBootstrapAPIServerPort(parsed *url.URL) error {
	port := parsed.Port()
	if port == "" {
		host := parsed.Host
		hostname := parsed.Hostname()
		if host != hostname && host != "["+hostname+"]" {
			return errors.New("ISSUER_BOOTSTRAP_API_SERVER port must be numeric and between 1 and 65535")
		}
		return nil
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return errors.New("ISSUER_BOOTSTRAP_API_SERVER port must be numeric and between 1 and 65535")
	}
	return nil
}

func envOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envIntOrDefault(key string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	return parsed, nil
}

func envBoolOrDefault(key string, fallback bool) (bool, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", key, err)
	}
	return parsed, nil
}

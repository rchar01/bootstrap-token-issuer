package config

import (
	"strings"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("ISSUER_BOOTSTRAP_API_SERVER", "https://10.0.0.1:6443")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.BindAddr != defaultBindAddr {
		t.Fatalf("BindAddr = %q, want %q", cfg.BindAddr, defaultBindAddr)
	}
	if cfg.MetricsBindAddr != defaultMetricsBindAddr {
		t.Fatalf("MetricsBindAddr = %q, want %q", cfg.MetricsBindAddr, defaultMetricsBindAddr)
	}
	if cfg.BootstrapClusterName != defaultClusterName {
		t.Fatalf("BootstrapClusterName = %q, want %q", cfg.BootstrapClusterName, defaultClusterName)
	}
	if cfg.BootstrapCAFile != defaultBootstrapCAFile {
		t.Fatalf("BootstrapCAFile = %q, want %q", cfg.BootstrapCAFile, defaultBootstrapCAFile)
	}
	if cfg.DefaultTTLSeconds != defaultTTLSeconds {
		t.Fatalf("DefaultTTLSeconds = %d, want %d", cfg.DefaultTTLSeconds, defaultTTLSeconds)
	}
	if cfg.BootstrapAPIServer != "https://10.0.0.1:6443" {
		t.Fatalf("BootstrapAPIServer = %q", cfg.BootstrapAPIServer)
	}
}

func TestLoadRejectsInvalidInteger(t *testing.T) {
	t.Setenv("ISSUER_BOOTSTRAP_API_SERVER", "https://10.0.0.1:6443")
	t.Setenv("ISSUER_MAX_TTL_SECONDS", "abc")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "ISSUER_MAX_TTL_SECONDS") {
		t.Fatalf("Load() error = %v, want ISSUER_MAX_TTL_SECONDS parse error", err)
	}
}

func TestValidateRejectsMissingBootstrapAPIServer(t *testing.T) {
	cfg := Config{
		BindAddr:             defaultBindAddr,
		MetricsBindAddr:      defaultMetricsBindAddr,
		Namespace:            defaultNamespace,
		MinTTLSeconds:        defaultMinTTLSeconds,
		DefaultTTLSeconds:    defaultTTLSeconds,
		MaxTTLSeconds:        defaultMaxTTLSeconds,
		MetricsEnabled:       true,
		AuditLogEnabled:      true,
		BootstrapClusterName: defaultClusterName,
		BootstrapCAFile:      defaultBootstrapCAFile,
	}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "ISSUER_BOOTSTRAP_API_SERVER") {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestValidateRejectsUnsafeBootstrapAPIServer(t *testing.T) {
	tests := []struct {
		name      string
		apiServer string
		want      string
	}{
		{name: "http", apiServer: "http://10.0.0.1:6443", want: "https"},
		{name: "missing host", apiServer: "https://", want: "host"},
		{name: "port without host", apiServer: "https://:6443", want: "host"},
		{name: "non numeric port", apiServer: "https://10.0.0.1:abc", want: "port"},
		{name: "zero port", apiServer: "https://10.0.0.1:0", want: "port"},
		{name: "out of range port", apiServer: "https://10.0.0.1:65536", want: "port"},
		{name: "userinfo", apiServer: "https://user:pass@10.0.0.1:6443", want: "user info"},
		{name: "query", apiServer: "https://10.0.0.1:6443?token=abc", want: "query"},
		{name: "fragment", apiServer: "https://10.0.0.1:6443#cluster", want: "fragment"},
		{name: "trailing slash path", apiServer: "https://10.0.0.1:6443/", want: "path"},
		{name: "path", apiServer: "https://10.0.0.1:6443/api", want: "path"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Config{
				BindAddr:             defaultBindAddr,
				MetricsBindAddr:      defaultMetricsBindAddr,
				Namespace:            defaultNamespace,
				MinTTLSeconds:        defaultMinTTLSeconds,
				DefaultTTLSeconds:    defaultTTLSeconds,
				MaxTTLSeconds:        defaultMaxTTLSeconds,
				MetricsEnabled:       true,
				AuditLogEnabled:      true,
				BootstrapAPIServer:   tt.apiServer,
				BootstrapClusterName: defaultClusterName,
				BootstrapCAFile:      defaultBootstrapCAFile,
			}

			err := cfg.Validate()
			if err == nil {
				t.Fatal("Validate() error = nil, want error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Validate() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestValidateRejectsInvalidTTLOrdering(t *testing.T) {
	cfg := Config{
		BindAddr:             defaultBindAddr,
		MetricsBindAddr:      defaultMetricsBindAddr,
		Namespace:            defaultNamespace,
		MinTTLSeconds:        600,
		DefaultTTLSeconds:    60,
		MaxTTLSeconds:        3600,
		MetricsEnabled:       true,
		AuditLogEnabled:      true,
		BootstrapAPIServer:   "https://10.0.0.1:6443",
		BootstrapClusterName: defaultClusterName,
		BootstrapCAFile:      defaultBootstrapCAFile,
	}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want error")
	}
}

func TestValidateRejectsOverlappingListenerAddresses(t *testing.T) {
	tests := []struct {
		name        string
		apiAddress  string
		metricsAddr string
	}{
		{name: "identical", apiAddress: ":8080", metricsAddr: ":8080"},
		{name: "wildcard aliases", apiAddress: "0.0.0.0:8080", metricsAddr: ":8080"},
		{name: "ipv6 wildcard", apiAddress: "[::]:8080", metricsAddr: "127.0.0.1:8080"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			cfg.BindAddr = tt.apiAddress
			cfg.MetricsBindAddr = tt.metricsAddr
			if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "distinct") {
				t.Fatalf("Validate() error = %v, want distinct listener error", err)
			}
		})
	}
}

func TestValidateAllowsSameAddressWhenMetricsDisabled(t *testing.T) {
	cfg := validConfig()
	cfg.MetricsEnabled = false
	cfg.MetricsBindAddr = cfg.BindAddr
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func validConfig() Config {
	return Config{
		BindAddr:             defaultBindAddr,
		MetricsBindAddr:      defaultMetricsBindAddr,
		Namespace:            defaultNamespace,
		MinTTLSeconds:        defaultMinTTLSeconds,
		DefaultTTLSeconds:    defaultTTLSeconds,
		MaxTTLSeconds:        defaultMaxTTLSeconds,
		MetricsEnabled:       true,
		AuditLogEnabled:      true,
		BootstrapAPIServer:   "https://10.0.0.1:6443",
		BootstrapClusterName: defaultClusterName,
		BootstrapCAFile:      defaultBootstrapCAFile,
	}
}

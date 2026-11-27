package config

import (
	"reflect"
	"testing"
)

func TestLoadUsesDefaults(t *testing.T) {
	t.Setenv("POLICY_HUB_ADDR", "")
	t.Setenv("POLICY_HUB_DATA_DIR", "")
	t.Setenv("POLICY_HUB_ALLOWED_ORIGINS", "")
	t.Setenv("POLICY_HUB_TLS_CERT_FILE", "")
	t.Setenv("POLICY_HUB_TLS_KEY_FILE", "")

	got := Load()
	if got.Addr != ":8080" {
		t.Errorf("Addr = %q, want :8080", got.Addr)
	}
	if got.DataDir != "./policies" {
		t.Errorf("DataDir = %q, want ./policies", got.DataDir)
	}
	if len(got.AllowedOrigins) != 0 {
		t.Errorf("AllowedOrigins = %#v, want empty", got.AllowedOrigins)
	}
}

func TestLoadReadsEnvironment(t *testing.T) {
	t.Setenv("POLICY_HUB_ADDR", ":9090")
	t.Setenv("POLICY_HUB_DATA_DIR", "/etc/policy-hub")
	t.Setenv("POLICY_HUB_ALLOWED_ORIGINS", "https://publisher.example.com, https://admin.example.com ")
	t.Setenv("POLICY_HUB_TLS_CERT_FILE", "/certs/tls.crt")
	t.Setenv("POLICY_HUB_TLS_KEY_FILE", "/certs/tls.key")

	got := Load()
	if got.Addr != ":9090" || got.DataDir != "/etc/policy-hub" {
		t.Errorf("unexpected config values: %#v", got)
	}
	wantOrigins := []string{"https://publisher.example.com", "https://admin.example.com"}
	if !reflect.DeepEqual(got.AllowedOrigins, wantOrigins) {
		t.Errorf("AllowedOrigins = %#v, want %#v", got.AllowedOrigins, wantOrigins)
	}
	if got.TLSCertFile != "/certs/tls.crt" || got.TLSKeyFile != "/certs/tls.key" {
		t.Errorf("unexpected TLS paths: %#v", got)
	}
}

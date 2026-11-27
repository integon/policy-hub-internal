package config

import (
	"os"
	"strings"
)

type Config struct {
	Addr           string
	DataDir        string
	AllowedOrigins []string
	TLSCertFile    string
	TLSKeyFile     string
}

func Load() Config {
	return Config{
		Addr:           envOrDefault("POLICY_HUB_ADDR", ":8080"),
		DataDir:        envOrDefault("POLICY_HUB_DATA_DIR", "/policies"),
		AllowedOrigins: splitCSV(os.Getenv("POLICY_HUB_ALLOWED_ORIGINS")),
		TLSCertFile:    os.Getenv("POLICY_HUB_TLS_CERT_FILE"),
		TLSKeyFile:     os.Getenv("POLICY_HUB_TLS_KEY_FILE"),
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func splitCSV(value string) []string {
	var values []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			values = append(values, item)
		}
	}
	return values
}

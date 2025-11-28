package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

// Config holds all configuration for the application
type Config struct {
	// Server
	Port string

	// OpenAI
	OpenAIAPIKey string
	OpenAIModel  string

	// SigNoz (OpenTelemetry)
	SignozEndpoint     string
	SignozIngestionKey string
	OtelServiceName    string

	// Langfuse
	LangfusePublicKey string
	LangfuseSecretKey string
	LangfuseBaseURL   string

	// Braintrust
	BraintrustAPIKey string

	// Datadog
	DatadogAPIKey        string
	DatadogSite          string
	DatadogLLMObsEnabled string
	DatadogLLMObsApp     string
}

// Load loads configuration from environment variables
func Load() (*Config, error) {
	// Load .env file if it exists (ignore error if it doesn't)
	_ = godotenv.Load()

	cfg := &Config{
		Port:                 getEnv("PORT", "9090"),
		OpenAIAPIKey:         getEnv("OPENAI_API_KEY", ""),
		OpenAIModel:          getEnv("OPENAI_MODEL", "gpt-3.5-turbo"),
		SignozEndpoint:       getEnv("SIGNOZ_ENDPOINT", ""),
		SignozIngestionKey:   getEnv("SIGNOZ_INGESTION_KEY", ""),
		OtelServiceName:      getEnv("OTEL_SERVICE_NAME", "go-llm-olly"),
		LangfusePublicKey:    getEnv("LANGFUSE_PUBLIC_KEY", ""),
		LangfuseSecretKey:    getEnv("LANGFUSE_SECRET_KEY", ""),
		LangfuseBaseURL:      getEnv("LANGFUSE_BASE_URL", "https://cloud.langfuse.com"),
		BraintrustAPIKey:     getEnv("BRAINTRUST_API_KEY", ""),
		DatadogAPIKey:        getEnv("DD_API_KEY", getEnv("DATADOG_API_KEY", "")),
		DatadogSite:          getEnv("DD_SITE", getEnv("DATADOG_SITE", "datadoghq.com")),
		DatadogLLMObsEnabled: getEnv("DD_LLMOBS_ENABLED", "1"),
		DatadogLLMObsApp:     getEnv("DD_LLMOBS_ML_APP", "go-llm-olly"),
	}

	// Validate required configs
	if cfg.OpenAIAPIKey == "" {
		return nil, fmt.Errorf("OPENAI_API_KEY is required")
	}

	return cfg, nil
}

// getEnv gets an environment variable or returns a default value
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// IsSignozEnabled returns true if SigNoz is configured
func (c *Config) IsSignozEnabled() bool {
	return c.SignozEndpoint != ""
}

// IsLangfuseEnabled returns true if Langfuse is configured
func (c *Config) IsLangfuseEnabled() bool {
	return c.LangfusePublicKey != "" && c.LangfuseSecretKey != ""
}

// IsBraintrustEnabled returns true if Braintrust is configured
func (c *Config) IsBraintrustEnabled() bool {
	return c.BraintrustAPIKey != ""
}

// IsDatadogEnabled returns true if Datadog is configured
func (c *Config) IsDatadogEnabled() bool {
	return c.DatadogAPIKey != ""
}


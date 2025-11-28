package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pradeepitm12/go-llm-olly/internal/api"
	"github.com/pradeepitm12/go-llm-olly/internal/config"
	"github.com/pradeepitm12/go-llm-olly/internal/llm"
	"github.com/pradeepitm12/go-llm-olly/internal/observability"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Initialize observability backends
	ctx := context.Background()

	// 1. Initialize OpenTelemetry (SigNoz + Langfuse + Datadog via OTLP)
	// All backends receive traces via OpenTelemetry OTLP
	// Reference: https://langfuse.com/integrations/native/opentelemetry
	// Reference: https://docs.datadoghq.com/llm_observability/instrumentation/otel_instrumentation/
	shutdownOTel, err := observability.InitOpenTelemetry(
		ctx,
		cfg.SignozEndpoint,
		cfg.SignozIngestionKey,
		cfg.OtelServiceName,
		cfg.LangfusePublicKey,
		cfg.LangfuseSecretKey,
		cfg.LangfuseBaseURL,
		cfg.DatadogAPIKey,
		cfg.DatadogSite,
	)
	if err != nil {
		log.Printf("Warning: Failed to initialize OpenTelemetry: %v", err)
	}
	defer shutdownOTel()

	// 2. Initialize Langfuse HTTP API (complements OTLP for comprehensive data)
	// OTLP provides automatic mapping, HTTP API provides explicit control
	// Both methods ensure complete observability
	if cfg.IsLangfuseEnabled() {
		if err := observability.InitLangfuse(
			cfg.LangfusePublicKey,
			cfg.LangfuseSecretKey,
			cfg.LangfuseBaseURL,
		); err != nil {
			log.Printf("Warning: Failed to initialize Langfuse HTTP API: %v", err)
		}
	}

	// 4. Initialize Braintrust (requires OpenTelemetry to be initialized first)
	// Note: Braintrust uses OpenTelemetry for tracing, so it must be initialized after OpenTelemetry
	if cfg.IsBraintrustEnabled() {
		// Get project name from config or use default
		projectName := os.Getenv("BRAINTRUST_PROJECT")
		if err := observability.InitBraintrust(cfg.BraintrustAPIKey, projectName); err != nil {
			log.Printf("Warning: Failed to initialize Braintrust: %v", err)
		}
	}

	// 5. Initialize Datadog HTTP API (complements OTLP for comprehensive data)
	// OTLP provides automatic mapping, HTTP API provides explicit control with input/output
	// Both methods ensure complete observability
	// Reference: https://docs.datadoghq.com/llm_observability/instrumentation/api/
	if err := observability.InitDatadog(
		cfg.DatadogAPIKey,
		cfg.DatadogSite,
		cfg.OtelServiceName,
		cfg.DatadogLLMObsEnabled == "1",
	); err != nil {
		log.Printf("Warning: Failed to initialize Datadog HTTP API: %v", err)
	}
	defer observability.ShutdownDatadog()

	// Create observability manager
	obsMgr := observability.NewObservabilityManager(cfg)

	// Create LLM client
	llmClient := llm.NewClient(cfg.OpenAIAPIKey, obsMgr)

	// Create API handler
	handler := api.NewHandler(llmClient, cfg)

	// Setup Gin router
	router := gin.Default()

	// Add middleware for observability
	router.Use(gin.Logger())
	router.Use(gin.Recovery())

	// Routes
	router.GET("/health", handler.Health)
	router.POST("/chat", handler.Chat)

	// Create HTTP server
	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: router,
	}

	// Print startup info
	fmt.Println("🚀 go-llm-olly server starting...")
	fmt.Printf("📡 Port: %s\n", cfg.Port)
	fmt.Printf("🤖 Model: %s\n", cfg.OpenAIModel)
	fmt.Println("\n📊 Observability Backends:")
	if cfg.IsSignozEnabled() {
		fmt.Println("  ✅ SigNoz (OpenTelemetry)")
	}
	if cfg.IsLangfuseEnabled() {
		fmt.Println("  ✅ Langfuse (OpenTelemetry OTLP + HTTP API)")
	}
	if cfg.IsBraintrustEnabled() {
		fmt.Println("  ✅ Braintrust")
	}
	if cfg.IsDatadogEnabled() {
		fmt.Println("  ✅ Datadog (OpenTelemetry OTLP + HTTP API)")
	}
	if !cfg.IsSignozEnabled() && !cfg.IsLangfuseEnabled() && !cfg.IsBraintrustEnabled() && !cfg.IsDatadogEnabled() {
		fmt.Println("  ⚠️  No observability backends configured")
	}
	fmt.Println("\n✨ Server ready! Make requests to http://localhost:" + cfg.Port)

	// Start server in goroutine
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	fmt.Println("\n🛑 Shutting down server...")

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	fmt.Println("✅ Server stopped")
}


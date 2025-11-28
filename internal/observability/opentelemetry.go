package observability

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.21.0"
	"go.opentelemetry.io/otel/trace"
)

var (
	otelTracer     trace.Tracer
	tracerProvider *sdktrace.TracerProvider
)

// InitOpenTelemetry initializes OpenTelemetry for SigNoz and optionally Langfuse
// According to https://github.com/orgs/langfuse/discussions/7436, Langfuse supports OpenTelemetry via OTLP
func InitOpenTelemetry(ctx context.Context, endpoint, ingestionKey, serviceName string, langfusePublicKey, langfuseSecretKey, langfuseBaseURL string) (func(), error) {
	// Create resource with service name
	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(serviceName),
			semconv.ServiceVersion("1.0.0"),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// 1. Configure SigNoz exporter if configured
	var signozExporter sdktrace.SpanExporter
	if endpoint != "" {
		headers := make(map[string]string)
		if ingestionKey != "" {
			headers["signoz-ingestion-key"] = ingestionKey
		}

		endpointURL := endpoint
		if decoded, err := url.QueryUnescape(endpointURL); err == nil {
			endpointURL = decoded
		}

		parsedURL, err := url.Parse(endpointURL)
		if err != nil {
			endpointURL = strings.TrimPrefix(endpointURL, "https://")
			endpointURL = strings.TrimPrefix(endpointURL, "http://")
			endpointURL = strings.TrimSuffix(endpointURL, "/v1/traces")
			endpointURL = strings.TrimSuffix(endpointURL, "/")
		} else {
			if parsedURL.Port() != "" {
				endpointURL = parsedURL.Hostname() + ":" + parsedURL.Port()
			} else {
				endpointURL = parsedURL.Hostname()
				if parsedURL.Scheme == "https" {
					endpointURL += ":443"
				} else if parsedURL.Scheme == "http" {
					endpointURL += ":80"
				}
			}
		}

		fmt.Printf("[OpenTelemetry] Parsed SigNoz endpoint: %s -> %s\n", endpoint, endpointURL)

		signozExporter, err = otlptracehttp.New(ctx,
			otlptracehttp.WithEndpoint(endpointURL),
			otlptracehttp.WithHeaders(headers),
		)
		if err != nil {
			return nil, fmt.Errorf("failed to create SigNoz OTLP exporter: %w", err)
		}
		fmt.Println("[OpenTelemetry] SigNoz exporter configured")
	}

	// 2. Configure Langfuse exporter (OTLP only - automatic mapping of gen_ai.* attributes)
	// Langfuse automatically maps gen_ai.* attributes from OpenTelemetry spans to its data model
	// This provides automatic structure creation, timing, and metadata mapping
	// Reference: https://langfuse.com/integrations/native/opentelemetry
	var langfuseExporter sdktrace.SpanExporter
	if langfusePublicKey != "" && langfuseSecretKey != "" {
		langfuseHost := langfuseBaseURL
		if langfuseHost == "" {
			langfuseHost = "https://cloud.langfuse.com"
		}

		// Parse the base URL to extract host and port
		parsedURL, err := url.Parse(langfuseHost)
		if err != nil {
			fmt.Printf("[INFO] Langfuse OTLP disabled - using HTTP API instead\n")
		} else {
			// Extract hostname and port
			langfuseEndpoint := parsedURL.Hostname()
			if parsedURL.Port() != "" {
				langfuseEndpoint += ":" + parsedURL.Port()
			} else {
				// Default to 443 for HTTPS
				if parsedURL.Scheme == "https" || parsedURL.Scheme == "" {
					langfuseEndpoint += ":443"
				} else if parsedURL.Scheme == "http" {
					langfuseEndpoint += ":80"
				}
			}

			// Langfuse uses Basic Auth - encode public key and secret key
			auth := base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", langfusePublicKey, langfuseSecretKey)))
			langfuseHeaders := map[string]string{
				"Authorization": fmt.Sprintf("Basic %s", auth),
			}

			// Configure OTLP endpoint - Langfuse automatically maps gen_ai.* attributes
			// Endpoint format: /api/public/otel/v1/traces
			fmt.Printf("[OpenTelemetry] Configuring Langfuse OTLP: https://%s/api/public/otel/v1/traces\n", langfuseEndpoint)

			langfuseExporter, err = otlptracehttp.New(ctx,
				otlptracehttp.WithEndpoint(langfuseEndpoint),
				otlptracehttp.WithURLPath("/api/public/otel/v1/traces"),
				otlptracehttp.WithHeaders(langfuseHeaders),
			)
			if err != nil {
				fmt.Printf("[WARNING] Langfuse OTLP exporter creation failed: %v\n", err)
				fmt.Printf("[WARNING] Langfuse will not receive traces - check endpoint and credentials\n")
			} else {
				fmt.Println("[OpenTelemetry] Langfuse OTLP exporter configured - automatic gen_ai.* mapping enabled")
			}
		}
	}

	// Collect all configured exporters
	var exporters []sdktrace.SpanExporter
	if signozExporter != nil {
		exporters = append(exporters, signozExporter)
	}
	if langfuseExporter != nil {
		exporters = append(exporters, langfuseExporter)
	}

	if len(exporters) == 0 {
		return func() {}, nil // No exporters configured
	}

	// Create multi-exporter if we have multiple, otherwise use single
	var finalExporter sdktrace.SpanExporter
	if len(exporters) > 1 {
		finalExporter = newMultiExporter(exporters...)
		fmt.Printf("[OpenTelemetry] Using multi-exporter for %d exporters (SigNoz + Langfuse)\n", len(exporters))
	} else {
		finalExporter = exporters[0]
		if signozExporter != nil {
			fmt.Println("[OpenTelemetry] Using single exporter (SigNoz)")
		} else if langfuseExporter != nil {
			fmt.Println("[OpenTelemetry] Using single exporter (Langfuse)")
		} else {
			fmt.Println("[OpenTelemetry] Using single exporter")
		}
	}

	// Create trace provider with exporter(s)
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(finalExporter),
		sdktrace.WithResource(res),
	)

	// Set global tracer provider
	otel.SetTracerProvider(tp)

	// Set global propagator
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	// Store tracer provider for Braintrust
	tracerProvider = tp

	// Create tracer
	otelTracer = otel.Tracer("go-llm-olly")

	// Return shutdown function
	shutdown := func() {
		if err := tp.Shutdown(ctx); err != nil {
			fmt.Printf("Error shutting down OpenTelemetry: %v\n", err)
		}
	}

	fmt.Println("[OpenTelemetry] Initialized")
	return shutdown, nil
}

// GetTracer returns the OpenTelemetry tracer
func GetTracer() trace.Tracer {
	if otelTracer == nil {
		otelTracer = otel.Tracer("go-llm-olly")
	}
	return otelTracer
}

// GetTracerProvider returns the OpenTelemetry SDK tracer provider
func GetTracerProvider() *sdktrace.TracerProvider {
	return tracerProvider
}

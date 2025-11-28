package observability

import (
	"context"
	"fmt"
	"time"

	"github.com/braintrustdata/braintrust-sdk-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

var (
	braintrustClient  *braintrust.Client
	braintrustEnabled bool
)

// InitBraintrust initializes Braintrust client with OpenTelemetry integration
func InitBraintrust(apiKey, projectName string) error {
	if apiKey == "" {
		return nil // Not configured, skip
	}

	// Get the OpenTelemetry SDK tracer provider
	tp := GetTracerProvider()
	if tp == nil {
		return fmt.Errorf("OpenTelemetry tracer provider not initialized - Braintrust requires OpenTelemetry")
	}

	// Initialize Braintrust with the tracer provider
	// Braintrust will automatically capture OpenTelemetry spans
	opts := []braintrust.Option{}
	if projectName != "" {
		opts = append(opts, braintrust.WithProject(projectName))
	}

	client, err := braintrust.New(tp, opts...)
	if err != nil {
		return fmt.Errorf("failed to initialize Braintrust: %w", err)
	}

	braintrustClient = client
	braintrustEnabled = true
	fmt.Println("[Braintrust] Initialized with OpenTelemetry integration")
	return nil
}

// IsBraintrustEnabled returns whether Braintrust is enabled
func IsBraintrustEnabled() bool {
	return braintrustEnabled && braintrustClient != nil
}

// LogLLMCallToBraintrust logs an LLM call to Braintrust using OpenTelemetry spans
// Braintrust automatically captures OpenTelemetry spans, so we create spans with LLM attributes
func LogLLMCallToBraintrust(ctx context.Context, input, output interface{}, metadata map[string]interface{}, metrics map[string]float64) error {
	if !IsBraintrustEnabled() {
		return nil // Not configured
	}

	// Get tracer and create a span for the LLM call
	tracer := otel.Tracer("braintrust.llm")
	ctx, span := tracer.Start(ctx, "llm.chat.completion",
		trace.WithSpanKind(trace.SpanKindClient),
	)

	// Add input/output as attributes
	if input != nil {
		span.SetAttributes(attribute.String("llm.input", fmt.Sprintf("%v", input)))
	}
	if output != nil {
		span.SetAttributes(attribute.String("llm.output", fmt.Sprintf("%v", output)))
	}

	// Add metadata as attributes
	if metadata != nil {
		for k, v := range metadata {
			span.SetAttributes(attribute.String(fmt.Sprintf("llm.metadata.%s", k), fmt.Sprintf("%v", v)))
		}
	}

	// Add metrics as attributes
	if metrics != nil {
		for k, v := range metrics {
			span.SetAttributes(attribute.Float64(fmt.Sprintf("llm.metrics.%s", k), v))
		}
	}

	span.End()
	return nil
}

// LogLLMCallWithDetails logs an LLM call with detailed information using OpenTelemetry spans
func LogLLMCallWithDetails(ctx context.Context, name string, input, output interface{}, model string, usage map[string]interface{}, duration time.Duration) error {
	if !IsBraintrustEnabled() {
		return nil // Not configured
	}

	// Get tracer and create a span for the LLM call
	tracer := otel.Tracer("braintrust.llm")
	ctx, span := tracer.Start(ctx, name,
		trace.WithSpanKind(trace.SpanKindClient),
	)

	// Add standard LLM attributes
	span.SetAttributes(
		attribute.String("llm.model", model),
		attribute.String("llm.provider", "openai"),
		attribute.Int64("llm.duration_ms", duration.Milliseconds()),
	)

	// Add input/output
	if input != nil {
		span.SetAttributes(attribute.String("llm.input", fmt.Sprintf("%v", input)))
	}
	if output != nil {
		span.SetAttributes(attribute.String("llm.output", fmt.Sprintf("%v", output)))
	}

	// Add usage information
	if usage != nil {
		if promptTokens, ok := usage["prompt_tokens"].(float64); ok {
			span.SetAttributes(attribute.Int64("llm.usage.prompt_tokens", int64(promptTokens)))
		}
		if completionTokens, ok := usage["completion_tokens"].(float64); ok {
			span.SetAttributes(attribute.Int64("llm.usage.completion_tokens", int64(completionTokens)))
		}
		if totalTokens, ok := usage["total_tokens"].(float64); ok {
			span.SetAttributes(attribute.Int64("llm.usage.total_tokens", int64(totalTokens)))
		}
		// Add other usage fields as metadata
		for k, v := range usage {
			if k != "prompt_tokens" && k != "completion_tokens" && k != "total_tokens" {
				span.SetAttributes(attribute.String(fmt.Sprintf("llm.usage.%s", k), fmt.Sprintf("%v", v)))
			}
		}
	}

	span.End()
	return nil
}

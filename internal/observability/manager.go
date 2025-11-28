package observability

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/pradeepitm12/go-llm-olly/internal/config"
	openai "github.com/sashabaranov/go-openai"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// LLMCallData holds data for an LLM call
type LLMCallData struct {
	Model            string
	Input            interface{}
	Output           interface{}
	Usage            map[string]interface{}
	Duration         time.Duration
	Error            error
	TraceID          string
	SpanID           string
	OpenTelemetryCtx context.Context
}

// ObservabilityManager manages all observability backends
type ObservabilityManager struct {
	cfg *config.Config
}

// NewObservabilityManager creates a new observability manager
func NewObservabilityManager(cfg *config.Config) *ObservabilityManager {
	return &ObservabilityManager{cfg: cfg}
}

// LogLLMCall sends LLM call data to all configured observability backends
func (om *ObservabilityManager) LogLLMCall(ctx context.Context, data LLMCallData) error {
	errors := []error{}

	// 1. OpenTelemetry (SigNoz, Langfuse, and Datadog OTLP)
	// All backends receive traces automatically through OpenTelemetry spans
	// gen_ai.* attributes for Langfuse, llm.* attributes for Datadog
	if om.cfg.IsSignozEnabled() || om.cfg.IsLangfuseEnabled() || om.cfg.IsDatadogEnabled() {
		if err := om.logToOpenTelemetry(ctx, data); err != nil {
			fmt.Printf("[ERROR] OpenTelemetry logging failed: %v\n", err)
			errors = append(errors, fmt.Errorf("OpenTelemetry: %w", err))
		}
	}

	// 2. Langfuse HTTP API (complements OTLP for comprehensive data)
	// OTLP provides automatic gen_ai.* mapping, HTTP API provides explicit control
	// Both methods send data to ensure complete observability
	if om.cfg.IsLangfuseEnabled() {
		if err := om.logToLangfuse(ctx, data); err != nil {
			fmt.Printf("[ERROR] Langfuse logging failed: %v\n", err)
			errors = append(errors, fmt.Errorf("Langfuse: %w", err))
		}
	}

	// 3. Braintrust
	if om.cfg.IsBraintrustEnabled() {
		if err := om.logToBraintrust(ctx, data); err != nil {
			fmt.Printf("[ERROR] Braintrust logging failed: %v\n", err)
			errors = append(errors, fmt.Errorf("Braintrust: %w", err))
		}
	}

	// 4. Datadog (OpenTelemetry OTLP + HTTP API for comprehensive data)
	// OTLP provides automatic mapping, HTTP API provides explicit control with input/output
	// Both methods send data to ensure complete observability
	// Reference: https://docs.datadoghq.com/llm_observability/instrumentation/api/
	if om.cfg.IsDatadogEnabled() {
		if err := om.logToDatadog(ctx, data); err != nil {
			fmt.Printf("[ERROR] Datadog logging failed: %v\n", err)
			errors = append(errors, fmt.Errorf("Datadog: %w", err))
		}
	}

	// Return combined errors if any
	if len(errors) > 0 {
		return fmt.Errorf("observability errors: %v", errors)
	}

	return nil
}

// logToOpenTelemetry logs to OpenTelemetry (SigNoz, Langfuse, and Datadog)
// All three backends receive traces via OTLP with appropriate attributes
func (om *ObservabilityManager) logToOpenTelemetry(ctx context.Context, data LLMCallData) error {
	// Use the OpenTelemetry context if provided, otherwise use the passed context
	otelCtx := ctx
	if data.OpenTelemetryCtx != nil {
		otelCtx = data.OpenTelemetryCtx
	}

	otelTracer := GetTracer()
	_, span := otelTracer.Start(otelCtx, "llm.chat.completion",
		trace.WithSpanKind(trace.SpanKindClient),
	)

	// Add standard LLM attributes
	span.SetAttributes(
		attribute.String("llm.model", data.Model),
		attribute.String("llm.provider", "openai"),
		attribute.Int64("llm.duration_ms", data.Duration.Milliseconds()),
	)

	// Add gen_ai.* attributes for Langfuse OpenTelemetry integration
	// Reference: https://github.com/orgs/langfuse/discussions/7436
	// Langfuse maps gen_ai.* attributes from OpenTelemetry spans
	// Expected format: gen_ai.request.model, gen_ai.prompt.0.content, gen_ai.completion.0.content, gen_ai.usage.*
	span.SetAttributes(
		attribute.String("gen_ai.system", "openai"),
		attribute.String("gen_ai.request.model", data.Model),
	)

	// Add input/output - properly serialize for Langfuse mapping
	// Langfuse expects gen_ai.prompt.0.content and gen_ai.completion.0.content
	// For messages array, also set gen_ai.request.messages
	if data.Input != nil {
		// Serialize input as JSON to preserve structure (messages array)
		inputJSON, err := json.Marshal(data.Input)
		if err != nil {
			// Fallback to string if JSON marshaling fails
			inputStr := fmt.Sprintf("%v", data.Input)
			span.SetAttributes(
				attribute.String("llm.input", inputStr),
				attribute.String("gen_ai.prompt.0.content", inputStr),
			)
		} else {
			inputStr := string(inputJSON)
			// Extract user message text for better display (if it's a messages array)
			// Try to extract the last user message content
			userMessageText := extractUserMessageText(data.Input)

			// Set multiple formats for Langfuse compatibility
			span.SetAttributes(
				attribute.String("llm.input", inputStr),
				attribute.String("gen_ai.request.messages", inputStr),        // Full messages array
				attribute.String("gen_ai.prompt.0.content", userMessageText), // User message text for display
				attribute.String("gen_ai.request.prompt", userMessageText),   // Alternative format
			)
		}
	}
	if data.Output != nil {
		// Output is typically a string message
		var outputStr string
		if outputJSON, err := json.Marshal(data.Output); err == nil {
			// If it's JSON-serializable, use JSON (handles quoted strings)
			outputStr = string(outputJSON)
			// Remove quotes if it's a simple string
			if len(outputStr) > 2 && outputStr[0] == '"' && outputStr[len(outputStr)-1] == '"' {
				outputStr = outputStr[1 : len(outputStr)-1]
			}
		} else {
			// Otherwise use string representation
			outputStr = fmt.Sprintf("%v", data.Output)
		}
		// Set multiple formats for Langfuse compatibility
		span.SetAttributes(
			attribute.String("llm.output", outputStr),
			attribute.String("gen_ai.completion.0.content", outputStr),
		)
	}

	// Add usage metrics
	if data.Usage != nil {
		var promptTokens, completionTokens, totalTokens int64
		if pt, ok := data.Usage["prompt_tokens"].(float64); ok {
			promptTokens = int64(pt)
		}
		if ct, ok := data.Usage["completion_tokens"].(float64); ok {
			completionTokens = int64(ct)
		}
		if tt, ok := data.Usage["total_tokens"].(float64); ok {
			totalTokens = int64(tt)
		}

		span.SetAttributes(
			attribute.Int64("llm.usage.prompt_tokens", promptTokens),
			attribute.Int64("llm.usage.completion_tokens", completionTokens),
			attribute.Int64("llm.usage.total_tokens", totalTokens),
			// Langfuse expects gen_ai.usage.* attributes
			attribute.Int64("gen_ai.usage.prompt_tokens", promptTokens),
			attribute.Int64("gen_ai.usage.completion_tokens", completionTokens),
			attribute.Int64("gen_ai.usage.total_tokens", totalTokens),
		)
	}

	// Add finish reason
	if data.Error != nil {
		span.SetAttributes(attribute.String("gen_ai.completion.0.finish_reason", "error"))
	} else {
		span.SetAttributes(attribute.String("gen_ai.completion.0.finish_reason", "stop"))
	}

	// Add input/output as events or attributes (be careful with large data)
	if data.Error != nil {
		span.RecordError(data.Error)
		span.SetAttributes(attribute.Bool("llm.error", true))
	}

	span.End()
	return nil
}

// logToBraintrust logs to Braintrust
func (om *ObservabilityManager) logToBraintrust(ctx context.Context, data LLMCallData) error {
	metadata := map[string]interface{}{
		"model":     data.Model,
		"provider":  "openai",
		"timestamp": time.Now().Format(time.RFC3339),
	}

	// Add usage to metadata
	if data.Usage != nil {
		for k, v := range data.Usage {
			metadata[k] = v
		}
	}

	metrics := map[string]float64{
		"duration_ms": float64(data.Duration.Milliseconds()),
	}

	// Extract token usage as metrics
	if data.Usage != nil {
		if promptTokens, ok := data.Usage["prompt_tokens"].(float64); ok {
			metrics["prompt_tokens"] = promptTokens
		}
		if completionTokens, ok := data.Usage["completion_tokens"].(float64); ok {
			metrics["completion_tokens"] = completionTokens
		}
		if totalTokens, ok := data.Usage["total_tokens"].(float64); ok {
			metrics["total_tokens"] = totalTokens
		}
	}

	return LogLLMCallWithDetails(ctx, "chat-completion", data.Input, data.Output, data.Model, data.Usage, data.Duration)
}

// logToDatadog logs to Datadog using HTTP API
func (om *ObservabilityManager) logToDatadog(ctx context.Context, data LLMCallData) error {
	if !IsDatadogEnabled() {
		return nil
	}

	// Prepare tags/metadata
	tags := map[string]interface{}{
		"llm.model":       data.Model,
		"llm.provider":    "openai",
		"llm.duration_ms": data.Duration.Milliseconds(),
	}

	// Add input/output - format according to Datadog API documentation
	// Reference: https://docs.datadoghq.com/llm_observability/instrumentation/api/
	// IMPORTANT: For LLM spans (kind="llm"), Datadog ONLY accepts "messages" format, not "value" format
	// Error: "llm spans can only have IO Messages, not value"
	// Format: "input": { "messages": [...] } and "output": { "messages": [...] }
	if data.Input != nil {
		// Check if input is a messages array (OpenAI format)
		if messages, ok := data.Input.([]openai.ChatCompletionMessage); ok {
			// Format as messages array for Datadog
			// Convert to Datadog format: [{ "role": "...", "content": "..." }]
			datadogMessages := make([]map[string]interface{}, len(messages))
			for i, msg := range messages {
				datadogMessages[i] = map[string]interface{}{
					"role":    msg.Role,
					"content": msg.Content,
				}
			}
			tags["input"] = map[string]interface{}{
				"messages": datadogMessages,
			}
		} else {
			// For non-messages input, convert to messages format
			// Extract text content and wrap in user message
			inputStr := fmt.Sprintf("%v", data.Input)
			tags["input"] = map[string]interface{}{
				"messages": []map[string]interface{}{
					{
						"role":    "user",
						"content": inputStr,
					},
				},
			}
		}
	}
	if data.Output != nil {
		// For LLM spans, output must also be in messages format
		// Format: "output": { "messages": [{ "role": "assistant", "content": "..." }] }
		outputStr := fmt.Sprintf("%v", data.Output)
		// Remove quotes if it's a JSON string
		if outputJSON, err := json.Marshal(data.Output); err == nil {
			outputStr = string(outputJSON)
			if len(outputStr) > 2 && outputStr[0] == '"' && outputStr[len(outputStr)-1] == '"' {
				outputStr = outputStr[1 : len(outputStr)-1]
			}
		}
		tags["output"] = map[string]interface{}{
			"messages": []map[string]interface{}{
				{
					"role":    "assistant",
					"content": outputStr,
				},
			},
		}
	}

	// Add usage tags
	if data.Usage != nil {
		if promptTokens, ok := data.Usage["prompt_tokens"].(float64); ok {
			tags["llm.usage.prompt_tokens"] = int64(promptTokens)
		}
		if completionTokens, ok := data.Usage["completion_tokens"].(float64); ok {
			tags["llm.usage.completion_tokens"] = int64(completionTokens)
		}
		if totalTokens, ok := data.Usage["total_tokens"].(float64); ok {
			tags["llm.usage.total_tokens"] = int64(totalTokens)
		}
	}

	if data.Error != nil {
		tags["error"] = true
		tags["error.message"] = data.Error.Error()
	}

	// Calculate start time (duration ago from now)
	startTime := time.Now().Add(-data.Duration)

	// Get ml_app from config (DD_LLMOBS_ML_APP) or use service name
	mlApp := om.cfg.DatadogLLMObsApp
	if mlApp == "" {
		mlApp = om.cfg.OtelServiceName
	}

	// Log to Datadog using HTTP API
	return LogLLMCallToDatadog(
		ctx,
		data.TraceID,
		data.SpanID,
		om.cfg.OtelServiceName,
		"llm.chat.completion",
		startTime,
		data.Duration,
		tags,
		mlApp,
	)
}

// logToLangfuse logs to Langfuse using HTTP API (complements OTLP)
func (om *ObservabilityManager) logToLangfuse(ctx context.Context, data LLMCallData) error {
	if !IsLangfuseEnabled() {
		return nil
	}

	// Convert usage map format
	usage := data.Usage
	if usage == nil {
		usage = make(map[string]interface{})
	}

	return LogGeneration(ctx, data.TraceID, data.SpanID, data.Model, data.Input, data.Output, usage, data.Duration)
}

// IsLangfuseEnabled returns true if Langfuse is initialized
func IsLangfuseEnabled() bool {
	return langfusePublicKey != "" && langfuseSecretKey != ""
}

// extractUserMessageText extracts the user message text from input
// Input can be a messages array or other format
func extractUserMessageText(input interface{}) string {
	// Try to unmarshal as messages array
	if inputJSON, err := json.Marshal(input); err == nil {
		var messages []map[string]interface{}
		if err := json.Unmarshal(inputJSON, &messages); err == nil {
			// Find the last user message
			for i := len(messages) - 1; i >= 0; i-- {
				if role, ok := messages[i]["role"].(string); ok && role == "user" {
					if content, ok := messages[i]["content"].(string); ok {
						return content
					}
				}
			}
		}
		// If not a messages array, return the JSON string
		return string(inputJSON)
	}
	// Fallback to string representation
	return fmt.Sprintf("%v", input)
}


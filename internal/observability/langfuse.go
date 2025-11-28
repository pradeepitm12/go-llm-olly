package observability

// Langfuse HTTP API - primary method for sending traces to Langfuse
// OTLP endpoint returns 404 on cloud.langfuse.com, so HTTP API is used
// Reference: https://langfuse.com/docs/api-and-data-platform/features/public-api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

var (
	langfusePublicKey string
	langfuseSecretKey string
	langfuseBaseURL   string
	httpClient        *http.Client
)

// InitLangfuse initializes Langfuse client using HTTP API
// This is the primary method for sending traces to Langfuse
func InitLangfuse(publicKey, secretKey, baseURL string) error {
	if publicKey == "" || secretKey == "" {
		return nil // Not configured, skip
	}

	langfusePublicKey = publicKey
	langfuseSecretKey = secretKey
	
	// Set default base URL if not provided
	if baseURL == "" {
		langfuseBaseURL = "https://cloud.langfuse.com"
	} else {
		langfuseBaseURL = baseURL
	}

	// Initialize HTTP client with timeout
	httpClient = &http.Client{
		Timeout: 10 * time.Second,
	}

	fmt.Println("[Langfuse] Initialized with HTTP API")
	return nil
}

// LangfuseTrace represents a trace in Langfuse
type LangfuseTrace struct {
	ID       string                 `json:"id,omitempty"`
	Name     string                 `json:"name,omitempty"`
	UserID   string                 `json:"userId,omitempty"`
	Metadata map[string]interface{} `json:"metadata,omitempty"`
	Tags     []string               `json:"tags,omitempty"`
}

// LangfuseGeneration represents a generation (LLM call) in Langfuse
type LangfuseGeneration struct {
	ID             string                 `json:"id,omitempty"`
	TraceID        string                 `json:"traceId"`
	Name           string                 `json:"name,omitempty"`
	Model          string                 `json:"model,omitempty"`
	Input          interface{}            `json:"input,omitempty"`
	Output         interface{}            `json:"output,omitempty"`
	Usage          map[string]interface{} `json:"usage,omitempty"`
	Metadata       map[string]interface{} `json:"metadata,omitempty"`
	StartTime      *time.Time             `json:"startTime,omitempty"`
	EndTime        *time.Time             `json:"endTime,omitempty"`
	CompletionTokens *int                 `json:"completionTokens,omitempty"`
	PromptTokens     *int                 `json:"promptTokens,omitempty"`
	TotalTokens      *int                 `json:"totalTokens,omitempty"`
}

// sendTraceToLangfuse sends a trace to Langfuse API using /api/public/traces endpoint
// Reference: https://github.com/orgs/langfuse/discussions/7436
// The recommended endpoint is /api/public/traces (not /api/public/ingestion)
func sendTraceToLangfuse(ctx context.Context, tracePayload map[string]interface{}) error {
	if langfusePublicKey == "" || langfuseSecretKey == "" {
		return nil // Not configured
	}

	// Use the recommended endpoint: /api/public/traces
	url := fmt.Sprintf("%s/api/public/traces", langfuseBaseURL)

	jsonData, err := json.Marshal(tracePayload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	// Langfuse uses HTTP Basic Auth with public key and secret key
	req.SetBasicAuth(langfusePublicKey, langfuseSecretKey)

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("[ERROR] Langfuse API request failed:\n")
		fmt.Printf("  URL: %s\n", url)
		fmt.Printf("  Status: %d\n", resp.StatusCode)
		fmt.Printf("  Response: %s\n", string(body))
		payloadPreview := string(jsonData)
		if len(payloadPreview) > 500 {
			payloadPreview = payloadPreview[:500] + "..."
		}
		fmt.Printf("  Payload: %s\n", payloadPreview)
		return fmt.Errorf("langfuse API error: status %d, body: %s", resp.StatusCode, string(body))
	}
	
	// Log success for debugging
	body, _ := io.ReadAll(resp.Body)
	if len(body) > 0 {
		fmt.Printf("[INFO] Langfuse API response: %s\n", string(body))
	}

	return nil
}

// min returns the minimum of two integers
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// LogLLMCall logs an LLM call to Langfuse (deprecated, use LogGeneration)
func LogLLMCall(ctx context.Context, traceID, spanID string, input, output interface{}, metadata map[string]interface{}) error {
	return LogGeneration(ctx, traceID, spanID, "", input, output, nil, 0)
}

// LogGeneration logs a generation (LLM call) to Langfuse using HTTP API
// Uses the recommended /api/public/traces endpoint
// Reference: https://github.com/orgs/langfuse/discussions/7436
// Format: { "id", "timestamp", "name", "input", "output", "tags", "metadata", etc. }
func LogGeneration(ctx context.Context, traceID, spanID string, model string, input, output interface{}, usage map[string]interface{}, duration time.Duration) error {
	if langfusePublicKey == "" || langfuseSecretKey == "" {
		return nil // Not configured
	}

	now := time.Now()
	nowStr := now.Format(time.RFC3339)
	startTime := now.Add(-duration) // Calculate start time from duration

	// Use traceID as the trace ID, or generate one if not provided
	if traceID == "" {
		traceID = fmt.Sprintf("trace-%d", now.UnixNano())
	}

	// Build trace payload according to /api/public/traces format
	// Include all LLM-related fields for proper observability
	tracePayload := map[string]interface{}{
		"id":        traceID,
		"timestamp": nowStr,
		"name":      "OpenAI ChatCompletion",
	}

	// Add timing information
	if duration > 0 {
		tracePayload["startTime"] = startTime.Format(time.RFC3339)
		tracePayload["endTime"] = nowStr
		tracePayload["duration"] = duration.Milliseconds() // Duration in milliseconds
	}

	// Add input
	if input != nil {
		tracePayload["input"] = input
	}

	// Add output
	if output != nil {
		tracePayload["output"] = output
	}

	// Add model information at root level
	if model != "" {
		tracePayload["model"] = model
	}

	// Add usage tokens at root level (Langfuse expects these for LLM observability)
	if usage != nil {
		if promptTokens, ok := usage["prompt_tokens"].(float64); ok {
			tracePayload["promptTokens"] = int(promptTokens)
		} else if promptTokens, ok := usage["prompt_tokens"].(int64); ok {
			tracePayload["promptTokens"] = int(promptTokens)
		}
		if completionTokens, ok := usage["completion_tokens"].(float64); ok {
			tracePayload["completionTokens"] = int(completionTokens)
		} else if completionTokens, ok := usage["completion_tokens"].(int64); ok {
			tracePayload["completionTokens"] = int(completionTokens)
		}
		if totalTokens, ok := usage["total_tokens"].(float64); ok {
			tracePayload["totalTokens"] = int(totalTokens)
		} else if totalTokens, ok := usage["total_tokens"].(int64); ok {
			tracePayload["totalTokens"] = int(totalTokens)
		}
	}

	// Add metadata with additional LLM information
	metadata := make(map[string]interface{})
	if model != "" {
		metadata["model"] = model
		metadata["provider"] = "openai"
		metadata["model_name"] = model
	}
	if usage != nil {
		// Keep usage in metadata as well for compatibility
		if promptTokens, ok := usage["prompt_tokens"].(float64); ok {
			metadata["prompt_tokens"] = int64(promptTokens)
		} else if promptTokens, ok := usage["prompt_tokens"].(int64); ok {
			metadata["prompt_tokens"] = promptTokens
		}
		if completionTokens, ok := usage["completion_tokens"].(float64); ok {
			metadata["completion_tokens"] = int64(completionTokens)
		} else if completionTokens, ok := usage["completion_tokens"].(int64); ok {
			metadata["completion_tokens"] = completionTokens
		}
		if totalTokens, ok := usage["total_tokens"].(float64); ok {
			metadata["total_tokens"] = int64(totalTokens)
		} else if totalTokens, ok := usage["total_tokens"].(int64); ok {
			metadata["total_tokens"] = totalTokens
		}
	}
	if len(metadata) > 0 {
		tracePayload["metadata"] = metadata
	}

	// Add tags
	tracePayload["tags"] = []string{"go", "llm", "openai", "chat-completion"}

	// Send trace to Langfuse using /api/public/traces endpoint
	err := sendTraceToLangfuse(ctx, tracePayload)
	if err != nil {
		fmt.Printf("[ERROR] Langfuse send failed: %v\n", err)
		return fmt.Errorf("failed to send to Langfuse: %w", err)
	}
	
	fmt.Printf("[INFO] Langfuse: Successfully sent trace for traceId=%s\n", traceID)
	return nil
}

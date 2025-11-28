package llm

import (
	"context"
	"fmt"
	"time"

	"github.com/pradeepitm12/go-llm-olly/internal/observability"
	openai "github.com/sashabaranov/go-openai"
	"go.opentelemetry.io/otel/trace"
)

// Client wraps the OpenAI client with observability
type Client struct {
	client *openai.Client
	obsMgr *observability.ObservabilityManager
}

// NewClient creates a new LLM client
func NewClient(apiKey string, obsMgr *observability.ObservabilityManager) *Client {
	client := openai.NewClient(apiKey)
	return &Client{
		client: client,
		obsMgr: obsMgr,
	}
}

// ChatRequest represents a chat request
type ChatRequest struct {
	Messages []openai.ChatCompletionMessage
	Model    string
}

// ChatResponse represents a chat response
type ChatResponse struct {
	Message string
	Model   string
	Usage   map[string]interface{}
}

// ChatCompletion performs a chat completion with observability
func (c *Client) ChatCompletion(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	startTime := time.Now()

	// Create OpenAI request
	openaiReq := openai.ChatCompletionRequest{
		Model:    req.Model,
		Messages: req.Messages,
	}

	// Make the API call
	resp, err := c.client.CreateChatCompletion(ctx, openaiReq)
	if err != nil {
		duration := time.Since(startTime)

		// Log error to observability
		_ = c.obsMgr.LogLLMCall(ctx, observability.LLMCallData{
			Model:    req.Model,
			Input:    req.Messages,
			Output:   nil,
			Usage:    nil,
			Duration: duration,
			Error:    err,
			TraceID:  getTraceID(ctx),
			SpanID:   getSpanID(ctx),
			OpenTelemetryCtx: ctx,
		})

		return nil, fmt.Errorf("failed to create chat completion: %w", err)
	}

	duration := time.Since(startTime)

	// Extract response
	responseMessage := ""
	if len(resp.Choices) > 0 {
		responseMessage = resp.Choices[0].Message.Content
	}

	// Prepare usage data
	usage := map[string]interface{}{
		"prompt_tokens":     float64(resp.Usage.PromptTokens),
		"completion_tokens": float64(resp.Usage.CompletionTokens),
		"total_tokens":      float64(resp.Usage.TotalTokens),
	}

	// Log to observability
	_ = c.obsMgr.LogLLMCall(ctx, observability.LLMCallData{
		Model:    resp.Model,
		Input:    req.Messages,
		Output:   responseMessage,
		Usage:    usage,
		Duration: duration,
		Error:    nil,
		TraceID:  getTraceID(ctx),
		SpanID:   getSpanID(ctx),
		OpenTelemetryCtx: ctx,
	})

	return &ChatResponse{
		Message: responseMessage,
		Model:   resp.Model,
		Usage:   usage,
	}, nil
}

// getTraceID extracts trace ID from context (for observability correlation)
func getTraceID(ctx context.Context) string {
	// Try to get from OpenTelemetry context
	span := trace.SpanFromContext(ctx)
	if span.SpanContext().IsValid() {
		return span.SpanContext().TraceID().String()
	}
	return fmt.Sprintf("trace-%d", time.Now().UnixNano())
}

// getSpanID extracts span ID from context
func getSpanID(ctx context.Context) string {
	// Try to get from OpenTelemetry context
	span := trace.SpanFromContext(ctx)
	if span.SpanContext().IsValid() {
		return span.SpanContext().SpanID().String()
	}
	return fmt.Sprintf("span-%d", time.Now().UnixNano())
}


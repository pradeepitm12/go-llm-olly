package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pradeepitm12/go-llm-olly/internal/config"
	"github.com/pradeepitm12/go-llm-olly/internal/llm"
	openai "github.com/sashabaranov/go-openai"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// Handler handles HTTP requests
type Handler struct {
	llmClient *llm.Client
	cfg       *config.Config
	tracer    trace.Tracer
}

// NewHandler creates a new handler
func NewHandler(llmClient *llm.Client, cfg *config.Config) *Handler {
	return &Handler{
		llmClient: llmClient,
		cfg:       cfg,
		tracer:    otel.Tracer("go-llm-olly"),
	}
}

// ChatRequest represents the incoming chat request
type ChatRequest struct {
	Message      string `json:"message" binding:"required"`
	SystemPrompt string `json:"system_prompt,omitempty"`
}

// ChatResponse represents the chat response
type ChatResponse struct {
	Response string                 `json:"response"`
	Model    string                 `json:"model"`
	Usage    map[string]interface{} `json:"usage"`
}

// Health handles health check requests
func (h *Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"service": "go-llm-olly",
	})
}

// Chat handles chat completion requests
func (h *Handler) Chat(c *gin.Context) {
	ctx := c.Request.Context()
	startTime := time.Now()

	// Start OpenTelemetry span
	ctx, span := h.tracer.Start(ctx, "http.request",
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(
			attribute.String("http.method", c.Request.Method),
			attribute.String("http.path", c.Request.URL.Path),
		),
	)
	defer span.End()

	// Note: Datadog is handled via HTTP API in the observability manager
	// No need to create Datadog spans here - they're created when logging LLM calls

	// Parse request
	var req ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		span.RecordError(err)
		span.SetAttributes(attribute.Bool("http.error", true))
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Build messages
	messages := []openai.ChatCompletionMessage{}
	if req.SystemPrompt != "" {
		messages = append(messages, openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleSystem,
			Content: req.SystemPrompt,
		})
	}
	messages = append(messages, openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: req.Message,
	})

	// Make LLM call
	llmReq := llm.ChatRequest{
		Messages: messages,
		Model:    h.cfg.OpenAIModel,
	}

	resp, err := h.llmClient.ChatCompletion(ctx, llmReq)
	if err != nil {
		span.RecordError(err)
		span.SetAttributes(attribute.Bool("http.error", true))
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Set response attributes
	duration := time.Since(startTime)
	span.SetAttributes(
		attribute.Int("http.status_code", http.StatusOK),
		attribute.Int64("http.duration_ms", duration.Milliseconds()),
	)

	// Return response
	c.JSON(http.StatusOK, ChatResponse{
		Response: resp.Message,
		Model:    resp.Model,
		Usage:    resp.Usage,
	})
}


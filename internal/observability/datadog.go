package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

var (
	datadogAPIKey     string
	datadogSite       string
	datadogService    string
	datadogEnabled    bool
	datadogHTTPClient *http.Client
)

// InitDatadog initializes Datadog client using HTTP API directly (no agent required)
func InitDatadog(apiKey, site, serviceName string, llmObsEnabled bool) error {
	if apiKey == "" {
		return nil // Not configured, skip
	}

	datadogAPIKey = apiKey
	datadogSite = site
	if datadogSite == "" {
		datadogSite = "datadoghq.com"
	}
	datadogService = serviceName
	datadogEnabled = true

	// Set environment variables for compatibility
	os.Setenv("DD_API_KEY", apiKey)
	os.Setenv("DD_SITE", datadogSite)
	os.Setenv("DD_SERVICE", serviceName)
	if llmObsEnabled {
		os.Setenv("DD_LLMOBS_ENABLED", "1")
	}
	os.Setenv("DD_LLMOBS_ML_APP", serviceName)

	// Initialize HTTP client
	datadogHTTPClient = &http.Client{
		Timeout: 10 * time.Second,
	}

	fmt.Println("[Datadog] Initialized with HTTP API (no agent required)")
	return nil
}

// ShutdownDatadog stops the Datadog client
func ShutdownDatadog() {
	if datadogEnabled {
		datadogEnabled = false
		fmt.Println("[Datadog] Shutdown")
	}
}

// IsDatadogEnabled returns true if Datadog is initialized
func IsDatadogEnabled() bool {
	return datadogEnabled && datadogAPIKey != ""
}

// sendSpanToDatadog sends a span to Datadog LLM Observability API
// Reference: https://docs.datadoghq.com/llm_observability/instrumentation/api/
func sendSpanToDatadog(ctx context.Context, span map[string]interface{}, mlApp string) error {
	if !IsDatadogEnabled() {
		return nil
	}

	// Datadog LLM Observability Spans API endpoint
	url := fmt.Sprintf("https://api.%s/api/intake/llm-obs/v1/trace/spans", datadogSite)

	// Datadog expects JSON:API format with ml_app and spans array
	spanWithStringIDs := make(map[string]interface{})
	for k, v := range span {
		if k == "trace_id" || k == "span_id" || k == "parent_id" {
			// Convert to string
			if num, ok := v.(uint64); ok {
				spanWithStringIDs[k] = fmt.Sprintf("%d", num)
			} else {
				spanWithStringIDs[k] = fmt.Sprintf("%v", v)
			}
		} else {
			spanWithStringIDs[k] = v
		}
	}

	payload := map[string]interface{}{
		"data": map[string]interface{}{
			"type": "span",
			"attributes": map[string]interface{}{
				"ml_app": mlApp,
				"spans":  []map[string]interface{}{spanWithStringIDs},
			},
		},
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal span: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/vnd.api+json")
	req.Header.Set("DD-API-KEY", datadogAPIKey)

	resp, err := datadogHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send span: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("[DEBUG] Datadog API request failed:\n")
		fmt.Printf("  URL: %s\n", url)
		fmt.Printf("  Status: %d\n", resp.StatusCode)
		fmt.Printf("  Response: %s\n", string(body))
		return fmt.Errorf("datadog API error: status %d, body: %s", resp.StatusCode, string(body))
	}

	return nil
}

// LogLLMCallToDatadog logs an LLM call to Datadog using HTTP API
func LogLLMCallToDatadog(ctx context.Context, traceID, spanID, serviceName, operation string, startTime time.Time, duration time.Duration, tags map[string]interface{}, mlApp string) error {
	if !IsDatadogEnabled() {
		return nil
	}

	// Convert trace_id and span_id to uint64
	var traceIDNum uint64
	var spanIDNum uint64

	if len(traceID) > 0 {
		if parsed, err := parseHexToUint64(traceID); err == nil {
			traceIDNum = parsed
		} else {
			traceIDNum = hashStringToUint64(traceID)
		}
	} else {
		traceIDNum = uint64(time.Now().UnixNano())
	}

	if len(spanID) > 0 {
		if parsed, err := parseHexToUint64(spanID); err == nil {
			spanIDNum = parsed
		} else {
			spanIDNum = hashStringToUint64(spanID)
		}
	} else {
		spanIDNum = uint64(time.Now().UnixNano())
	}

	// Create span in Datadog LLM Observability format
	// Note: start_ns must be in nanoseconds and within last 24 hours
	startNs := startTime.UnixNano()
	nowNs := time.Now().UnixNano()

	// Ensure start time is not more than 24 hours in the past
	if nowNs-startNs > 24*time.Hour.Nanoseconds() {
		startNs = nowNs - duration.Nanoseconds()
	}

	// Prepare meta tags
	// Reference: https://docs.datadoghq.com/llm_observability/instrumentation/api/
	// Datadog expects meta.kind (not meta.span.kind) - see example in documentation
	metaTags := make(map[string]interface{})
	if tags != nil {
		for k, v := range tags {
			metaTags[k] = v
		}
	}

	// Add required kind field - Datadog expects meta["kind"] = "llm"
	// Example from docs: "meta": { "kind": "llm", "input": {...}, "output": {...} }
	metaTags["kind"] = "llm"

	span := map[string]interface{}{
		"trace_id":  traceIDNum,
		"span_id":   spanIDNum,
		"parent_id": uint64(0),
		"name":      operation,
		"service":   serviceName,
		"resource":  operation,
		"type":      "llm",
		"start_ns":  startNs, // Use start_ns (not start)
		"duration":  duration.Nanoseconds(),
		"meta":      metaTags,
		"metrics":   map[string]interface{}{},
		"error":     0,
	}

	// Use provided mlApp or fallback to serviceName
	if mlApp == "" {
		mlApp = serviceName
	}

	// Send span to Datadog LLM Observability API
	return sendSpanToDatadog(ctx, span, mlApp)
}

// parseHexToUint64 parses a hex string to uint64
func parseHexToUint64(hexStr string) (uint64, error) {
	if len(hexStr) > 2 && hexStr[:2] == "0x" {
		hexStr = hexStr[2:]
	}
	var result uint64
	_, err := fmt.Sscanf(hexStr, "%x", &result)
	return result, err
}

// hashStringToUint64 generates a uint64 from a string hash
func hashStringToUint64(s string) uint64 {
	hash := uint64(0)
	for _, c := range s {
		hash = hash*31 + uint64(c)
	}
	return hash
}


# Migration Guide: Langfuse HTTP API → OpenTelemetry OTLP

## Current State
- ✅ OpenTelemetry already configured for SigNoz
- ✅ Langfuse HTTP API currently used (`/api/public/traces`)
- ✅ `gen_ai.*` attributes already added to spans (for Langfuse mapping)
- ⚠️ OpenTelemetry only uses ONE exporter at a time (SigNoz OR Langfuse, not both)

## Changes Required

### 1. **Create Multi-Exporter Wrapper** (NEW FILE)
**File:** `internal/observability/multiexporter.go` (~50 lines)

```go
package observability

import (
	"context"
	"fmt"
	"go.opentelemetry.io/otel/sdk/trace"
)

// multiExporter forwards spans to multiple exporters
type multiExporter struct {
	exporters []sdktrace.SpanExporter
}

func newMultiExporter(exporters ...sdktrace.SpanExporter) sdktrace.SpanExporter {
	return &multiExporter{exporters: exporters}
}

func (m *multiExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadWriteSpan) error {
	var errs []error
	for _, exporter := range m.exporters {
		if err := exporter.ExportSpans(ctx, spans); err != nil {
			errs = append(errs, fmt.Errorf("exporter error: %w", err))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("multi-exporter errors: %v", errs)
	}
	return nil
}

func (m *multiExporter) Shutdown(ctx context.Context) error {
	var errs []error
	for _, exporter := range m.exporters {
		if err := exporter.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("multi-exporter shutdown errors: %v", errs)
	}
	return nil
}
```

### 2. **Update `opentelemetry.go`** (~30 lines changed)
**File:** `internal/observability/opentelemetry.go`

**Change:** Replace single exporter logic with multi-exporter

**Before (lines 119-133):**
```go
// Use primary exporter (SigNoz if available, otherwise Langfuse)
var primaryExporter sdktrace.SpanExporter
if signozExporter != nil {
	primaryExporter = signozExporter
} else if langfuseExporter != nil {
	primaryExporter = langfuseExporter
} else {
	return func() {}, nil // No exporters configured
}

// Create trace provider with primary exporter
tp := sdktrace.NewTracerProvider(
	sdktrace.WithBatcher(primaryExporter),
	sdktrace.WithResource(res),
)
```

**After:**
```go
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
} else {
	finalExporter = exporters[0]
}

// Create trace provider with exporter(s)
tp := sdktrace.NewTracerProvider(
	sdktrace.WithBatcher(finalExporter),
	sdktrace.WithResource(res),
)
```

### 3. **Remove Langfuse HTTP API Call** (~10 lines changed)
**File:** `internal/observability/manager.go`

**Change:** Remove `logToLangfuse` function call

**Before (in `LogLLMCall` method):**
```go
// 2. Langfuse
if om.cfg.IsLangfuseEnabled() {
	if err := om.logToLangfuse(ctx, data); err != nil {
		fmt.Printf("[ERROR] Langfuse logging failed: %v\n", err)
		errors = append(errors, fmt.Errorf("Langfuse: %w", err))
	}
}
```

**After:**
```go
// 2. Langfuse (now handled via OpenTelemetry OTLP)
// No separate HTTP API call needed - spans are sent via OpenTelemetry
```

### 4. **Update `main.go`** (~5 lines changed)
**File:** `cmd/server/main.go`

**Change:** Remove Langfuse HTTP API initialization

**Before (lines 46-57):**
```go
// 2. Initialize Langfuse (HTTP API fallback if OTLP not configured)
if cfg.IsLangfuseEnabled() && (cfg.SignozEndpoint == "" || cfg.LangfusePublicKey == "") {
	if err := observability.InitLangfuse(...); err != nil {
		log.Printf("Warning: Failed to initialize Langfuse: %v", err)
	}
}
```

**After:**
```go
// 2. Langfuse is now handled via OpenTelemetry OTLP (configured in InitOpenTelemetry)
// No separate initialization needed
```

### 5. **Optional: Remove HTTP API Code** (~200 lines removed)
**File:** `internal/observability/langfuse.go`

**Can be removed entirely** if you want to clean up:
- `InitLangfuse()` function
- `LogGeneration()` function  
- `sendTraceToLangfuse()` function
- All HTTP API related code

**OR keep it as fallback** if OTLP fails.

## Summary of Changes

| Component | Lines Added | Lines Changed | Lines Removed | Complexity |
|-----------|-------------|----------------|---------------|------------|
| `multiexporter.go` | ~50 | 0 | 0 | Low |
| `opentelemetry.go` | ~15 | ~15 | ~10 | Medium |
| `manager.go` | 0 | ~5 | ~5 | Low |
| `main.go` | 0 | ~5 | ~5 | Low |
| `langfuse.go` | 0 | 0 | ~200 (optional) | Low |

**Total:** ~70 lines added/changed, ~220 lines removed (if cleaning up)

## Benefits of OpenTelemetry Approach

✅ **Standardized**: Uses industry-standard OTLP protocol  
✅ **Single Code Path**: All observability via OpenTelemetry spans  
✅ **Better Performance**: One span creation, multiple exporters  
✅ **Automatic Context Propagation**: Trace IDs, span relationships handled automatically  
✅ **Less Code**: No separate HTTP API calls needed  
✅ **Concurrent Safe**: OpenTelemetry SDK handles concurrency  

## Testing Checklist

- [ ] Verify SigNoz still receives traces
- [ ] Verify Langfuse receives traces via OTLP
- [ ] Check Langfuse dashboard shows `gen_ai.*` attributes mapped correctly
- [ ] Test concurrent requests (goroutines)
- [ ] Verify no duplicate traces in Langfuse
- [ ] Check error handling if one exporter fails

## Rollback Plan

If OpenTelemetry doesn't work, you can:
1. Revert `opentelemetry.go` to single-exporter logic
2. Re-enable `logToLangfuse` in `manager.go`
3. Re-enable `InitLangfuse` in `main.go`

The HTTP API code is still available as fallback.


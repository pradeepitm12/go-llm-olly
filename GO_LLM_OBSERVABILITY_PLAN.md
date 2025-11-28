# Go LLM Chat App with Multi-Backend Observability: Implementation Plan

## Overview

This document outlines the plan to build a Go-based LLM chat application that sends observability data to **SigNoz, Langfuse, Braintrust, and Datadog** simultaneously. This is based on lessons learned from the Node.js implementation.

---

## Project Goals

1. **Build a Go-based LLM chat application** (similar to the Next.js app)
2. **Send observability data to 4 backends:**
   - SigNoz (via OpenTelemetry)
   - Langfuse (native SDK)
   - Braintrust (native SDK)
   - Datadog (native SDK)
3. **Learn from Node.js experience:**
   - Use standards-based approaches where possible
   - Avoid proprietary SDK conflicts
   - Ensure all backends work simultaneously

---

## Architecture Decisions

### 1. LLM SDK Choice

**Recommendation: Use direct OpenAI Go SDK**

```go
import "github.com/sashabaranov/go-openai"
```

**Why:**
- Direct SDK (not a wrapper) = better observability support
- All observability tools can instrument it
- Avoids the abstraction layer issues we faced with Vercel AI SDK
- Go OpenAI SDK is well-maintained and standard

**Alternative considered:** Using a wrapper library
- ❌ Would face same issues as Vercel AI SDK in Node.js
- ❌ Observability tools may not recognize wrapped calls

### 2. Observability Strategy

**Multi-backend approach:**
- **SigNoz:** OpenTelemetry (OTLP exporter)
- **Langfuse:** Native Go SDK
- **Braintrust:** Native Go SDK  
- **Datadog:** Native Go SDK (`dd-trace-go`)

**Key insight from Node.js experience:**
- OpenTelemetry (SigNoz) works with standards
- Native SDKs (Langfuse, Braintrust, Datadog) work independently
- Can run all simultaneously without conflicts (unlike Node.js where dd-trace conflicted with OpenTelemetry)

---

## Step-by-Step Implementation Plan

### Phase 1: Project Setup (Day 1)

#### 1.1 Create Go Project Structure

```
go-llm-o11y/
├── cmd/
│   └── server/
│       └── main.go          # Application entry point
├── internal/
│   ├── api/
│   │   └── handlers.go     # HTTP handlers
│   ├── llm/
│   │   └── client.go        # OpenAI client wrapper
│   ├── observability/
│   │   ├── opentelemetry.go # OpenTelemetry setup (SigNoz)
│   │   ├── langfuse.go      # Langfuse client
│   │   ├── braintrust.go    # Braintrust client
│   │   └── datadog.go       # Datadog setup
│   └── config/
│       └── config.go        # Configuration management
├── go.mod
├── go.sum
├── .env.example
└── README.md
```

#### 1.2 Initialize Go Module

```bash
mkdir go-llm-o11y
cd go-llm-o11y
go mod init github.com/yourusername/go-llm-o11y
```

#### 1.3 Install Core Dependencies

```bash
# HTTP server
go get github.com/gin-gonic/gin  # or chi, echo, fiber, etc.

# OpenAI SDK
go get github.com/sashabaranov/go-openai

# Environment variables
go get github.com/joho/godotenv
```

---

### Phase 2: Basic LLM Chat App (Day 1-2)

#### 2.1 Create Basic HTTP Server

**Goal:** Get a working chat endpoint without observability

**Tasks:**
- Set up HTTP server (Gin/Chi/Echo)
- Create `/chat` POST endpoint
- Integrate OpenAI Go SDK
- Basic request/response handling
- Test that chat works

**Success criteria:**
- Can send POST request with messages
- Receives LLM response
- No observability yet (keep it simple)

#### 2.2 Add Configuration Management

**Tasks:**
- Load environment variables
- Configuration struct for all settings
- Validate required configs
- Support for all 4 observability backends

**Environment variables needed:**
```env
# OpenAI
OPENAI_API_KEY=sk-...

# SigNoz
SIGNOZ_ENDPOINT=https://ingest.us.signoz.cloud:443/v1/traces
SIGNOZ_INGESTION_KEY=...

# Langfuse
LANGFUSE_PUBLIC_KEY=pk-...
LANGFUSE_SECRET_KEY=sk-...
LANGFUSE_BASE_URL=https://cloud.langfuse.com

# Braintrust
BRAINTRUST_API_KEY=...

# Datadog
DD_API_KEY=...
DD_SITE=datadoghq.com
DD_LLMOBS_ENABLED=1
DD_LLMOBS_ML_APP=go-llm-o11y
```

---

### Phase 3: OpenTelemetry Setup (SigNoz) - Day 2

#### 3.1 Install OpenTelemetry Dependencies

```bash
# OpenTelemetry SDK
go get go.opentelemetry.io/otel
go get go.opentelemetry.io/otel/sdk
go get go.opentelemetry.io/otel/trace
go get go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp
go get go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp
```

#### 3.2 Create OpenTelemetry Initialization

**File: `internal/observability/opentelemetry.go`**

**Tasks:**
- Initialize OpenTelemetry TracerProvider
- Configure OTLP HTTP exporter for SigNoz
- Set up resource with service name
- Create middleware for HTTP tracing
- Instrument HTTP handlers

**Key considerations:**
- Initialize before HTTP server starts
- Use context propagation for traces
- Add service name and version attributes

#### 3.3 Instrument LLM Calls

**Tasks:**
- Create spans around OpenAI API calls
- Add LLM-specific attributes:
  - Model name
  - Input messages
  - Output response
  - Token usage
  - Duration
- Link spans to HTTP request traces

**Success criteria:**
- Traces appear in SigNoz dashboard
- Can see HTTP request → LLM call span hierarchy
- LLM metadata visible in spans

---

### Phase 4: Langfuse Integration - Day 3

#### 4.1 Install Langfuse SDK

```bash
go get github.com/langfuse/langfuse-go
```

#### 4.2 Create Langfuse Client Wrapper

**File: `internal/observability/langfuse.go`**

**Tasks:**
- Initialize Langfuse client with credentials
- Create helper functions for:
  - Starting traces
  - Logging LLM calls
  - Adding metadata
  - Handling errors
- Integrate with chat handler

**Key features:**
- Log each LLM call as a trace
- Include input/output messages
- Add token usage metrics
- Set model information
- Link to user/session if available

**Success criteria:**
- Traces appear in Langfuse dashboard
- Can see full conversation history
- Token usage tracked
- Model information visible

---

### Phase 5: Braintrust Integration - Day 3

#### 5.1 Install Braintrust SDK

```bash
go get github.com/braintrust-dev/braintrust-go
```

#### 5.2 Create Braintrust Client Wrapper

**File: `internal/observability/braintrust.go`**

**Tasks:**
- Initialize Braintrust logger
- Create helper functions for:
  - Logging experiments
  - Recording LLM calls
  - Adding scores/evaluations
  - Tracking metadata
- Integrate with chat handler

**Key features:**
- Log each LLM call as an experiment run
- Include input/output
- Add custom metadata
- Support for evaluations (optional)
- Track metrics (latency, token usage)

**Success criteria:**
- Experiments appear in Braintrust dashboard
- Can see LLM call logs
- Metadata and metrics tracked

---

### Phase 6: Datadog Integration - Day 4

#### 6.1 Install Datadog SDK

```bash
go get gopkg.in/DataDog/dd-trace-go.v1/ddopt
```

#### 6.2 Initialize Datadog Tracer

**File: `internal/observability/datadog.go`**

**Tasks:**
- Initialize `dd-trace-go` tracer
- Configure service name and environment
- Set up HTTP middleware
- Enable LLM Observability

**Key considerations:**
- Initialize early (before HTTP server)
- Use Datadog's HTTP middleware
- Configure LLM Observability settings
- May need manual spans for LLM calls (if auto-instrumentation doesn't work)

#### 6.3 Instrument LLM Calls for Datadog

**Tasks:**
- Create manual spans for OpenAI calls (if needed)
- Add LLM-specific tags:
  - `llm.request.model`
  - `llm.request.messages`
  - `llm.response.messages`
  - `llm.usage.*` (tokens)
- Set span type to `llm`

**Note:** Unlike Node.js, Go's `dd-trace-go` may have better compatibility, but we should test auto-instrumentation first, then add manual spans if needed.

**Success criteria:**
- Traces appear in Datadog APM
- LLM Observability data visible
- Can see LLM calls in Datadog LLM dashboard

---

### Phase 7: Unified Observability Layer - Day 4-5

#### 7.1 Create Observability Manager

**File: `internal/observability/manager.go`**

**Goal:** Single interface to send data to all backends

**Tasks:**
- Create `ObservabilityManager` struct
- Methods for:
  - `LogLLMCall()` - sends to all backends
  - `LogHTTPRequest()` - sends to all backends
  - `LogError()` - sends to all backends
- Handle errors gracefully (one backend failure shouldn't break others)
- Support conditional enabling (only send to configured backends)

**Benefits:**
- Clean API for handlers
- Centralized error handling
- Easy to add/remove backends
- Consistent data format

#### 7.2 Integrate with Chat Handler

**Tasks:**
- Update chat handler to use observability manager
- Log HTTP request start/end
- Log LLM call with all metadata
- Handle errors and log them
- Ensure all 4 backends receive data

**Success criteria:**
- Single code path sends to all backends
- All 4 dashboards show data
- Errors in one backend don't affect others

---

### Phase 8: Testing & Validation - Day 5

#### 8.1 Test Each Backend Individually

**Tasks:**
- Disable 3 backends, test 1
- Verify data appears correctly
- Check all metadata is present
- Repeat for each backend

#### 8.2 Test All Backends Together

**Tasks:**
- Enable all 4 backends
- Make chat requests
- Verify data in all dashboards
- Check for conflicts or issues

#### 8.3 Performance Testing

**Tasks:**
- Measure overhead of observability
- Test with multiple concurrent requests
- Verify no significant latency impact
- Check memory usage

#### 8.4 Error Handling Testing

**Tasks:**
- Test with invalid API keys
- Test with network failures
- Verify graceful degradation
- Ensure app still works if observability fails

---

## Key Technical Considerations

### 1. Context Propagation

**Challenge:** All observability tools need context for trace correlation

**Solution:**
- Use Go's `context.Context` throughout
- Pass context from HTTP request → LLM call
- Each observability tool extracts trace context
- Maintains trace hierarchy

### 2. Error Handling

**Strategy:**
- Observability should never break the app
- Log errors but continue execution
- Use goroutines for async logging (optional)
- Graceful degradation if backend unavailable

### 3. Performance

**Considerations:**
- Batch exports where possible (OpenTelemetry)
- Async logging for non-critical backends
- Don't block HTTP responses on observability
- Monitor observability overhead

### 4. Data Consistency

**Goal:** Same data in all backends (as much as possible)

**Approach:**
- Extract LLM call metadata once
- Format for each backend's requirements
- Ensure timestamps, IDs, etc. are consistent
- Map fields appropriately for each tool

---

## Dependencies Summary

### Core
```go
github.com/gin-gonic/gin                    // HTTP framework
github.com/sashabaranov/go-openai           // OpenAI SDK
github.com/joho/godotenv                    // Environment variables
```

### OpenTelemetry (SigNoz)
```go
go.opentelemetry.io/otel
go.opentelemetry.io/otel/sdk
go.opentelemetry.io/otel/trace
go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp
go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp
```

### Langfuse
```go
github.com/langfuse/langfuse-go
```

### Braintrust
```go
github.com/braintrust-dev/braintrust-go
```

### Datadog
```go
gopkg.in/DataDog/dd-trace-go.v1/ddopt
```

---

## Lessons from Node.js Implementation

### ✅ What to Replicate

1. **Standards-based approach** - Use OpenTelemetry for SigNoz (works well)
2. **Native SDKs** - Use each tool's native SDK (Langfuse, Braintrust)
3. **Unified interface** - Create abstraction layer for all backends
4. **Graceful degradation** - One backend failure shouldn't break others
5. **Environment-based config** - Easy to enable/disable backends

### ❌ What to Avoid

1. **Proprietary conflicts** - In Go, `dd-trace-go` may not conflict with OpenTelemetry (test this)
2. **Abstraction layers** - Use direct OpenAI SDK, not wrappers
3. **Silent failures** - Add logging for observability initialization
4. **Complex initialization** - Keep it simple and clear

### 🔍 What to Test

1. **Datadog + OpenTelemetry** - In Go, they might coexist better than Node.js
2. **Performance impact** - Measure overhead of 4 backends
3. **Context propagation** - Ensure traces link correctly
4. **Error scenarios** - What happens when backends are down?

---

## Success Criteria

### Functional Requirements

- [ ] Chat endpoint works with OpenAI
- [ ] Traces appear in SigNoz
- [ ] Traces appear in Langfuse
- [ ] Experiments appear in Braintrust
- [ ] Traces appear in Datadog
- [ ] All backends receive same LLM call data
- [ ] HTTP requests are traced in all backends
- [ ] Errors are logged to all backends

### Non-Functional Requirements

- [ ] App works even if observability backends are down
- [ ] No significant performance impact (< 50ms overhead)
- [ ] Clean, maintainable code structure
- [ ] Good error messages and logging
- [ ] Easy to enable/disable backends
- [ ] Documentation for setup and usage

---

## Timeline Estimate

| Phase | Duration | Description |
|-------|----------|-------------|
| Phase 1 | 2-4 hours | Project setup, dependencies |
| Phase 2 | 4-6 hours | Basic chat app |
| Phase 3 | 4-6 hours | OpenTelemetry (SigNoz) |
| Phase 4 | 3-4 hours | Langfuse integration |
| Phase 5 | 3-4 hours | Braintrust integration |
| Phase 6 | 4-6 hours | Datadog integration |
| Phase 7 | 4-6 hours | Unified observability layer |
| Phase 8 | 4-6 hours | Testing and validation |
| **Total** | **28-42 hours** | **~1 week of focused work** |

---

## Next Steps

1. **Create new repository** for Go project
2. **Set up project structure** (Phase 1)
3. **Build basic chat app** (Phase 2)
4. **Add observability one backend at a time** (Phases 3-6)
5. **Unify and test** (Phases 7-8)

---

## Questions to Answer During Implementation

1. **Does `dd-trace-go` conflict with OpenTelemetry in Go?**
   - Test this early
   - May need to choose one or use manual spans

2. **What's the performance impact of 4 backends?**
   - Measure latency
   - Consider async/batched exports

3. **How to handle context propagation?**
   - Each tool may have different context format
   - Need to extract and pass correctly

4. **Should observability be synchronous or asynchronous?**
   - Sync = simpler, but blocks
   - Async = faster, but more complex

5. **What data format for each backend?**
   - Map OpenAI response to each tool's expected format
   - Ensure consistency where possible

---

## Resources

### Documentation
- [OpenTelemetry Go](https://opentelemetry.io/docs/instrumentation/go/)
- [Langfuse Go SDK](https://langfuse.com/docs/sdk/go)
- [Braintrust Go SDK](https://www.braintrust.dev/docs/sdk/go)
- [Datadog Go Tracer](https://docs.datadoghq.com/tracing/setup_overview/setup/go/)
- [OpenAI Go SDK](https://github.com/sashabaranov/go-openai)

### Example Projects
- Look for Go + OpenTelemetry examples
- Check each SDK's GitHub for examples
- Reference the Node.js implementation for patterns

---

*This plan is based on lessons learned from the Node.js implementation and should be adapted based on Go-specific considerations and testing results.*


# go-llm-olly

A Go-based LLM chat application with comprehensive observability support for SigNoz, Langfuse, Braintrust, and Datadog.

## Features

- 🤖 **LLM Chat Interface** - Interactive chat powered by OpenAI GPT models
- 📊 **Multi-Backend Observability** - Send observability data to 4 backends simultaneously:
  - **SigNoz** (via OpenTelemetry)
  - **Langfuse** (native SDK)
  - **Braintrust** (native SDK)
  - **Datadog** (native SDK)
- 🔍 **OpenTelemetry Integration** - Standardized telemetry collection
- ⚡ **Graceful Degradation** - App works even if observability backends are down

## Prerequisites

- Go 1.25 or higher
- OpenAI API key ([Get one here](https://platform.openai.com/api-keys))
- At least one observability backend configured (optional, but recommended)

## Quick Start

### 1. Clone and Install

```bash
cd go-llm-olly
go mod download
```

### 2. Configure Environment Variables

Copy the example environment file:

```bash
cp .env.example .env
```

Edit `.env` and add your credentials. At minimum, you need:

```env
OPENAI_API_KEY=sk-your-openai-key-here
```

### 3. Run the Application

```bash
go run cmd/server/main.go
```

Or build and run:

```bash
go build -o go-llm-olly cmd/server/main.go
./go-llm-olly
```

The server will start on `http://localhost:8080`

## API Endpoints

### Health Check

```bash
curl http://localhost:8080/health
```

Response:
```json
{
  "status": "ok",
  "service": "go-llm-olly"
}
```

### Chat Completion

```bash
curl -X POST http://localhost:8080/chat \
  -H "Content-Type: application/json" \
  -d '{
    "message": "What is the capital of France?",
    "system_prompt": "You are a helpful assistant."
  }'
```

Response:
```json
{
  "response": "The capital of France is Paris.",
  "model": "gpt-3.5-turbo",
  "usage": {
    "prompt_tokens": 20,
    "completion_tokens": 5,
    "total_tokens": 25
  }
}
```

## Observability Configuration

### SigNoz (OpenTelemetry)

SigNoz receives data via OpenTelemetry OTLP protocol.

```env
SIGNOZ_ENDPOINT=https://ingest.us.signoz.cloud:443/v1/traces
SIGNOZ_INGESTION_KEY=your-signoz-ingestion-key
OTEL_SERVICE_NAME=go-llm-olly
```

**View traces:**
1. Open your SigNoz dashboard
2. Navigate to **Traces** section
3. Filter by service: `go-llm-olly`

### Langfuse

Langfuse uses its native Go SDK.

```env
LANGFUSE_PUBLIC_KEY=pk-your-public-key
LANGFUSE_SECRET_KEY=sk-your-secret-key
LANGFUSE_BASE_URL=https://cloud.langfuse.com
```

**View traces:**
1. Open [Langfuse Dashboard](https://cloud.langfuse.com)
2. Navigate to **Traces** section
3. Look for traces from `go-llm-olly`

### Braintrust

Braintrust uses its native Go SDK.

```env
BRAINTRUST_API_KEY=your-braintrust-api-key
```

**View experiments:**
1. Open [Braintrust Dashboard](https://www.braintrust.dev)
2. Navigate to **Experiments** section
3. Look for `chat-completion` runs

### Datadog

Datadog uses its native Go tracer (`dd-trace-go`).

```env
DD_API_KEY=your-datadog-api-key
DD_SITE=datadoghq.com
DD_LLMOBS_ENABLED=1
DD_LLMOBS_ML_APP=go-llm-olly
```

**View traces:**
1. Open [Datadog APM](https://app.datadoghq.com/apm)
2. Navigate to **Traces** or **LLM Observability**
3. Filter by service: `go-llm-olly`

## Project Structure

```
go-llm-olly/
├── cmd/
│   └── server/
│       └── main.go              # Application entry point
├── internal/
│   ├── api/
│   │   └── handlers.go          # HTTP handlers
│   ├── config/
│   │   └── config.go            # Configuration management
│   ├── llm/
│   │   └── client.go            # OpenAI client wrapper
│   └── observability/
│       ├── opentelemetry.go     # OpenTelemetry setup (SigNoz)
│       ├── langfuse.go          # Langfuse client
│       ├── braintrust.go        # Braintrust client
│       ├── datadog.go           # Datadog setup
│       └── manager.go          # Unified observability manager
├── .env.example                 # Example environment variables
├── go.mod                       # Go module file
└── README.md                    # This file
```

## How It Works

### Observability Flow

1. **HTTP Request** → Handler receives request
2. **OpenTelemetry Span** → Creates trace span for HTTP request
3. **LLM Call** → Makes OpenAI API call
4. **Observability Manager** → Sends data to all configured backends:
   - SigNoz (via OpenTelemetry)
   - Langfuse (via native SDK)
   - Braintrust (via native SDK)
   - Datadog (via native SDK)
5. **Response** → Returns LLM response to client

### Key Features

- **Unified Interface**: Single `ObservabilityManager` sends data to all backends
- **Graceful Degradation**: If one backend fails, others continue working
- **Context Propagation**: Maintains trace context across HTTP → LLM calls
- **Error Handling**: Observability errors don't break the application

## Development

### Run Tests

```bash
go test ./...
```

### Build

```bash
go build -o go-llm-olly cmd/server/main.go
```

### Run with Debug Logging

Set environment variable for more verbose logging:

```bash
GIN_MODE=debug go run cmd/server/main.go
```

## Troubleshooting

### No Traces Appearing

1. **Check Environment Variables**: Ensure all required env vars are set
2. **Check Backend Status**: Verify observability backends are accessible
3. **Check Logs**: Look for initialization warnings in server logs
4. **Test Individually**: Disable other backends and test one at a time

### Datadog Not Working

- Ensure `DD_API_KEY` is set correctly
- Check `DD_SITE` matches your Datadog account region
- Verify `DD_LLMOBS_ENABLED=1` is set
- Check Datadog agent is running (if using local agent)

### OpenTelemetry Issues

- Verify `SIGNOZ_ENDPOINT` is correct
- Check `SIGNOZ_INGESTION_KEY` is valid
- Ensure endpoint is accessible from your network

## Dependencies

- **Gin** - HTTP web framework
- **go-openai** - OpenAI Go SDK
- **OpenTelemetry** - Observability standard (for SigNoz)
- **langfuse-go** - Langfuse Go SDK
- **braintrust-go** - Braintrust Go SDK
- **dd-trace-go** - Datadog Go tracer

## Learn More

- [OpenTelemetry Go](https://opentelemetry.io/docs/instrumentation/go/)
- [Langfuse Documentation](https://langfuse.com/docs)
- [Braintrust Documentation](https://www.braintrust.dev/docs)
- [Datadog Go Tracer](https://docs.datadoghq.com/tracing/setup_overview/setup/go/)

## License

MIT



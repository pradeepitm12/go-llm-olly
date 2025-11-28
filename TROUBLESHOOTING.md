# Troubleshooting Observability Issues

## Issues Fixed

### 1. **SigNoz (OpenTelemetry) - No Data Appearing**

**Problem:** Spans were being created but not properly associated with the HTTP request context.

**Fix Applied:**
- Now uses `data.OpenTelemetryCtx` when available to ensure proper trace context
- Added input/output attributes to spans
- Spans are properly ended and flushed

**To Verify:**
1. Check server logs for any OpenTelemetry errors
2. Ensure `SIGNOZ_ENDPOINT` and `SIGNOZ_INGESTION_KEY` are correct in `.env`
3. Wait a few seconds - OpenTelemetry batches spans before sending
4. Check SigNoz dashboard for traces under service name `llm-o11y-golang`

**Debug:**
```bash
# Check if spans are being created (look for errors in server logs)
go run cmd/server/main.go

# Make a test request
curl -X POST http://localhost:9090/chat \
  -H "Content-Type: application/json" \
  -d '{"message": "test"}'
```

### 2. **Langfuse - No Data Appearing**

**Problem:** API format or authentication might be incorrect.

**Fix Applied:**
- Improved error handling and logging
- Fixed usage token type conversion (handles both float64 and int64)
- Better error messages

**To Verify:**
1. Check server logs for `[ERROR] Langfuse logging failed:` messages
2. Verify credentials in `.env`:
   - `LANGFUSE_PUBLIC_KEY` (starts with `pk-lf-`)
   - `LANGFUSE_SECRET_KEY` (starts with `sk-lf-`)
   - `LANGFUSE_BASE_URL` (should be `https://cloud.langfuse.com`)
3. Check Langfuse dashboard - data should appear within seconds

**Debug:**
```bash
# Test Langfuse API directly
curl -X POST https://cloud.langfuse.com/api/public/ingestion \
  -u "pk-lf-...:sk-lf-..." \
  -H "Content-Type: application/json" \
  -d '{
    "batch": [{
      "type": "trace-create",
      "traceId": "test-123",
      "name": "test"
    }]
  }'
```

### 3. **Datadog - No Data Appearing**

**Problem:** Spans might not be properly associated with HTTP request context.

**Fix Applied:**
- Improved span context handling
- Added input/output tags
- Better span creation when context doesn't have a span

**To Verify:**
1. Check server logs for `[ERROR] Datadog logging failed:` messages
2. Verify `DD_API_KEY` is correct in `.env`
3. Check Datadog APM dashboard - look for service `llm-o11y-golang`
4. Ensure Datadog agent is running (if using agent) or using direct API

**Debug:**
```bash
# Check Datadog environment variables
echo $DD_API_KEY
echo $DD_SITE

# Datadog uses environment variables, so make sure they're set
```

### 4. **Braintrust - Working ✅**

Braintrust is working because it automatically captures OpenTelemetry spans. No additional fixes needed.

## Common Issues

### Issue: "No data in any dashboard"

**Check:**
1. Are the services enabled? Check `.env` file has the required keys
2. Check server startup logs - look for initialization messages:
   - `[OpenTelemetry] Initialized for SigNoz`
   - `[Langfuse] Initialized with HTTP API`
   - `[Braintrust] Initialized with OpenTelemetry integration`
   - `[Datadog] Initialized`
3. Check for error messages in server logs when making requests

### Issue: "Data appears in Braintrust but not others"

This is expected! Braintrust works differently:
- **Braintrust**: Automatically captures OpenTelemetry spans (works immediately)
- **SigNoz**: Needs proper OpenTelemetry context and batching
- **Langfuse**: Uses HTTP API (needs proper authentication)
- **Datadog**: Needs spans in context from HTTP requests

### Issue: "Authentication errors"

**For Langfuse:**
- Verify public key starts with `pk-lf-`
- Verify secret key starts with `sk-lf-`
- Check base URL is correct

**For SigNoz:**
- Verify ingestion key format
- Check endpoint URL is correct

**For Datadog:**
- Verify API key format
- Check site is correct (e.g., `datadoghq.com`)

## Testing

### Test All Services

```bash
# 1. Start server
go run cmd/server/main.go

# 2. In another terminal, make a test request
curl -X POST http://localhost:9090/chat \
  -H "Content-Type: application/json" \
  -d '{
    "message": "What is 2+2?",
    "system_prompt": "You are a helpful assistant"
  }'

# 3. Check server logs for any errors
# 4. Wait 5-10 seconds for data to appear in dashboards
```

### Check Logs

Look for these patterns in server logs:
- `[ERROR] OpenTelemetry logging failed:` - SigNoz issue
- `[ERROR] Langfuse logging failed:` - Langfuse issue
- `[ERROR] Datadog logging failed:` - Datadog issue
- `[ERROR] Braintrust logging failed:` - Braintrust issue

## Next Steps

If data still doesn't appear:

1. **Enable verbose logging** - Check if requests are being made
2. **Test API endpoints directly** - Verify credentials work
3. **Check network/firewall** - Ensure outbound connections are allowed
4. **Verify dashboard filters** - Make sure you're looking at the right time range


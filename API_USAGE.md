# API Usage Guide

## Starting the Server

```bash
go run cmd/server/main.go
```

The server will start on port 8080 by default (or the port specified in your `.env` file).

## Endpoints

### 1. Health Check

**GET** `/health`

Check if the server is running.

**Example:**
```bash
curl http://localhost:8080/health
```

**Response:**
```json
{
  "status": "ok",
  "service": "go-llm-olly"
}
```

### 2. Chat Completion

**POST** `/chat`

Send a message to the LLM and get a response.

**Request Body:**
```json
{
  "message": "Your message here",
  "system_prompt": "Optional system prompt"
}
```

**Fields:**
- `message` (required): The user's message/question
- `system_prompt` (optional): System prompt to set the AI's behavior

**Example with curl:**
```bash
curl -X POST http://localhost:8080/chat \
  -H "Content-Type: application/json" \
  -d '{
    "message": "What is the capital of France?",
    "system_prompt": "You are a helpful assistant."
  }'
```

**Simple example (without system prompt):**
```bash
curl -X POST http://localhost:8080/chat \
  -H "Content-Type: application/json" \
  -d '{
    "message": "Hello, how are you?"
  }'
```

**Response:**
```json
{
  "response": "The capital of France is Paris.",
  "model": "gpt-3.5-turbo",
  "usage": {
    "prompt_tokens": 15,
    "completion_tokens": 8,
    "total_tokens": 23
  }
}
```

## Using with Different Tools

### Using `curl` (Command Line)

```bash
curl -X POST http://localhost:8080/chat \
  -H "Content-Type: application/json" \
  -d '{"message": "Explain quantum computing in simple terms"}'
```

### Using `httpie`

```bash
http POST http://localhost:8080/chat \
  message="Explain quantum computing in simple terms" \
  system_prompt="You are a science teacher"
```

### Using JavaScript (fetch)

```javascript
fetch('http://localhost:8080/chat', {
  method: 'POST',
  headers: {
    'Content-Type': 'application/json',
  },
  body: JSON.stringify({
    message: 'What is machine learning?',
    system_prompt: 'You are a helpful AI assistant'
  })
})
.then(response => response.json())
.then(data => console.log(data));
```

### Using Python (requests)

```python
import requests

url = "http://localhost:8080/chat"
payload = {
    "message": "What is machine learning?",
    "system_prompt": "You are a helpful AI assistant"
}

response = requests.post(url, json=payload)
print(response.json())
```

### Using Postman

1. Create a new POST request
2. URL: `http://localhost:8080/chat`
3. Headers: `Content-Type: application/json`
4. Body (raw JSON):
```json
{
  "message": "Your question here",
  "system_prompt": "Optional system prompt"
}
```

## Observability

All requests are automatically logged to:
- **SigNoz** (OpenTelemetry) - if configured
- **Langfuse** - if configured
- **Braintrust** - if configured
- **Datadog** - if configured

Check your respective dashboards to see the traces and metrics!


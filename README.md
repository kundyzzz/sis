
# SIS — Text Analyzer

Individual cumulative project for the Golang Application Development course.

## Project Overview

Text Analyzer is a concurrent task-processing application that analyzes text and calculates:

- Number of words
- Number of characters, including Unicode characters
- Number of lines

The application supports both an HTTP API and a command-line interface.

## Checkpoint 1 — Core Go

- Text analysis and input validation
- Task creation and unique identifiers
- In-memory task and result storage
- Interfaces and error handling
- Task lifecycle management
- Automated unit tests

## Checkpoint 2 — Concurrent Processing

- Concurrent processing using goroutines
- Fixed-size worker pool
- Bounded task queue using a buffered channel
- Thread-safe shared state
- Duplicate submission prevention
- Queue overflow handling
- Controlled worker termination
- Concurrent behavior testing

## Checkpoint 3 — Application Integration

- HTTP API using the standard net/http package
- JSON request and response handling
- HTTP status codes and error responses
- Context cancellation
- Processing timeouts
- Application-level graceful shutdown
- HTTP and integration testing
- Preservation of previous checkpoint functionality

## Requirements

- Go 1.27
- No external dependencies

## Project Structure

| File | Responsibility |
|---|---|
| main.go | HTTP server startup and application shutdown |
| cli.go | Command-line interface |
| task.go | Task models, interfaces and text analysis |
| service.go | Task storage, synchronization and context integration |
| worker.go | Worker pool, queue and worker shutdown |
| http.go | HTTP handlers and JSON responses |
| task_test.go | Core functionality tests |
| worker_test.go | Concurrent processing tests |
| http_test.go | HTTP API tests |
| context_test.go | Context cancellation and timeout tests |
| shutdown_test.go | Graceful shutdown tests |
| integration_test.go | Integration tests |
| go.mod | Go module configuration |

## Application Architecture

HTTP Client
|
HTTP Handlers
|
Service
|
Bounded Queue (Channel)
|
Worker Pool
|
Text Analyzer
|
Task Result Storage

HTTP handlers submit tasks to the existing worker pool.
They do not perform text analysis directly.

## Worker Pool and Queue

The application uses:

- 2 worker goroutines
- A buffered channel with capacity 3
- Asynchronous task submission
- Non-blocking queue submission

Workers receive task IDs from the channel and process tasks independently.

When the queue is full, submission is rejected.
The rejected task remains in the Pending state and can be submitted again through the service layer.

The HTTP API returns 503 Service Unavailable when the queue is full.

## Task Lifecycle

Pending -> Queued -> Processing -> Completed

Processing -> Failed

- Pending: the task has been created.
- Queued: the task is waiting for a worker.
- Processing: a worker is processing the task.
- Completed: processing finished successfully.
- Failed: processing returned an error or was canceled.

The synchronous processing method from Checkpoint 1 is also preserved.

## Synchronization

The application uses:

- sync.RWMutex to protect shared tasks and results.
- sync.Mutex to synchronize service lifecycle operations.
- sync.WaitGroup to track active processing and workers.
- sync.Once to initialize shutdown waiting only once.
- Channels for communication between goroutines.

Task snapshots are returned instead of exposing mutable internal task objects.

Locks are not held during text analysis.

## Context and Timeouts

The TextAnalyzer implements context-aware processing.

Each processing operation receives a context with a timeout of 5 seconds.

The analyzer checks context cancellation during processing.

If processing is canceled or its deadline is exceeded:

- The task moves to Failed.
- The error message is stored.
- No successful result is stored.

Background processing uses a service-level context rather than the HTTP request context.

An accepted task continues processing even if the client disconnects.

A request that is already canceled before task creation is rejected.

Legacy processors without context support are preserved for backward compatibility, but cannot be interrupted during their execution.


## Building the Application

Build the executable:

```bash
go build .
```

## Running the Application

Start the HTTP server:

```bash
go run .
```

Server address:

http://127.0.0.1:8080

Start the command-line interface:

```bash
go run . cli
```

CLI commands:

- Enter text and submit it with an empty line.
- Use status followed by the task ID to retrieve its state.
- Use exit to terminate the application.

## HTTP API

### POST /tasks

Creates and asynchronously submits a text analysis task.

Example request:

```json
{
  "input": "Hello Go world"
}
```

Example response — 202 Accepted:

```json
{
  "id": 1,
  "status": "Queued"
}
```

The returned status may also be Processing or Completed because workers execute concurrently.

### GET /tasks/{id}

Retrieves the current task state and its result.

Example response — 200 OK:

```json
{
  "id": 1,
  "input": "Hello Go world",
  "status": "Completed",
  "result": {
    "words": 3,
    "characters": 14,
    "lines": 1
  }
}
```

## PowerShell Examples

Create a task:

```powershell
Invoke-RestMethod -Uri "http://127.0.0.1:8080/tasks" -Method Post -ContentType "application/json" -Body '{"input":"Hello Go world"}'
```

Retrieve a task:

```powershell
Invoke-RestMethod -Uri "http://127.0.0.1:8080/tasks/1" -Method Get | ConvertTo-Json -Depth 5
```

Retrieve a nonexistent task:

```powershell
curl.exe -i http://127.0.0.1:8080/tasks/999
```

## HTTP Status Codes

| Code | Meaning |
|---|---|
| 200 | Task retrieved successfully |
| 202 | Task accepted for processing |
| 400 | Invalid input, JSON or task ID |
| 404 | Task not found |
| 405 | Unsupported HTTP method |
| 408 | Request context canceled |
| 409 | Invalid task state |
| 503 | Queue full or service unavailable |
| 504 | Context deadline exceeded in the HTTP handler |
| 500 | Unexpected internal error |

Application-level errors are returned in JSON format.

Example:

```json
{
  "error": "task not found"
}
```

Unsupported HTTP methods are handled by the standard HTTP router.

The maximum HTTP request body size is 1 MiB.

## Graceful Shutdown

The application handles interrupt and termination signals.

Press Ctrl+C to stop the HTTP server.

During shutdown:

1. The service stops accepting new tasks.
2. The task queue is closed.
3. The HTTP server stops accepting new connections.
4. Workers finish previously accepted tasks.
5. The application waits for active processing to finish.

The application has a shutdown timeout of 10 seconds.

If the shutdown deadline is exceeded, the service cancels its processing context and reports an error.

Repeated shutdown calls are safe.

## Automated Testing

The project includes tests for:

- Input validation
- Text analysis correctness
- Task creation and retrieval
- Task lifecycle
- Concurrent task processing
- Duplicate submission prevention
- Queue overflow
- Concurrent access to shared state
- HTTP endpoints
- JSON responses
- HTTP error handling
- Context cancellation
- Processing timeouts
- Graceful shutdown
- Shutdown deadline
- Repeated shutdown
- Asynchronous HTTP submission
- Request context independence

Run all tests:

```bash
go test ./... -count=1
```

Run HTTP tests:

```bash
go test -run TestHTTP -v -count=1
```

Run context tests:

```bash
go test -run TestContext -v -count=1
```

Run shutdown tests:

```bash
go test -run TestShutdown -v -count=1
```

Run static analysis:

```bash
go vet ./...
```

Run the race detector:

```bash
go test -race ./... -count=1
```

Run repeated race detector checks:

```bash
go test -race ./... -count=10 -timeout 120s
```

## Limitations

- Tasks and results are stored in memory.
- Data is not preserved after application restart.
- The HTTP server is available locally.
- The worker pool and queue have fixed sizes.
- The HTTP API does not expose a retry endpoint for rejected tasks.

## Implementation Status

- Checkpoint 1: Core Go — Completed
- Checkpoint 2: Concurrent Processing — Completed
- Checkpoint 3: Application Integration — Completed

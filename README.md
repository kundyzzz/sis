
# SIS Project — Text Analyzer

## Overview

An in-memory Go application that analyzes text using concurrent task processing.

The project extends Checkpoint 1 with a worker pool, a bounded channel-based queue, and synchronization of shared data.

The application counts words, Unicode characters, and lines in submitted text.

## Features

- Create tasks with unique IDs
- Validate input and reject empty text
- Store tasks and results in memory
- Retrieve tasks by ID
- Count words, Unicode characters, and lines
- Process tasks asynchronously
- Use a fixed worker pool
- Use a bounded task queue
- Reject submissions when the queue is full
- Prevent duplicate task processing
- Synchronize shared task data
- Handle processing errors
- Support safe worker shutdown
- Run unit and concurrency tests

## Task Lifecycle

The asynchronous task lifecycle is:

Pending -> Queued -> Processing -> Completed

If processing fails:

Processing -> Failed

States:

- Pending: task created but not submitted
- Queued: task accepted into the queue
- Processing: a worker is processing the task
- Completed: processing finished successfully
- Failed: processing returned an error

Only Pending tasks can be submitted.

Duplicate submissions and invalid state transitions return ErrInvalidState.

Checkpoint 1 synchronous processing is preserved through ProcessTask.

## Worker Pool

The application uses:

- Worker count: 2
- Queue capacity: 3
- Queue type: buffered channel
- Processing mode: asynchronous

Workers continuously receive task IDs from the shared queue.

Each worker processes tasks independently and stores results in the corresponding task.

The number of workers remains fixed.

## Bounded Queue

The queue has a maximum capacity of 3 waiting tasks.

If the queue is full, SubmitTask returns ErrQueueFull.

The rejected task remains in the Pending state and can be submitted again later.

Submission does not wait for task processing to finish.

## Synchronization

The application uses:

- sync.RWMutex to protect task storage, task states, and results
- sync.Mutex to synchronize service lifecycle operations
- sync.WaitGroup to coordinate active processing and worker termination
- Channels to distribute tasks between workers

GetTask returns a snapshot of the task, including a copy of its result.

Workers perform text analysis outside the task-storage lock.

## Shutdown

Shutdown stops accepting new tasks and safely closes the queue.

Workers finish previously accepted tasks before terminating.

The service waits for workers and active synchronous operations to finish.

Shutdown can be called multiple times safely.

After shutdown, new task creation and processing requests are rejected with ErrServiceStopped.

## Requirements

- Go 1.27

## Run the Application

```bash
go run .
```

## Available Commands

Enter text and press Enter on an empty line to submit a task.

Check task status:

```text
status 1
```

Exit:

```text
exit
```

## Example

```text
Text Analyzer - Concurrent Processing
Commands: status <id>, exit

Enter text (empty line to submit, 'exit' to quit):
Hello Go world

Task submitted: ID=1
Use 'status 1' to check the result.

Enter text (empty line to submit, 'exit' to quit):
status 1

Task ID: 1
State: Completed
Result: {Words:3 Characters:14 Lines:1}
```

Because processing is asynchronous, a task may initially be Queued or Processing when its status is requested.

## Run Tests

```bash
go test ./...
```

## Race Detection

```bash
go test -race ./...
```

## Code Quality Checks

```bash
gofmt -l .
go vet ./...
go test ./...
go test -race ./...
```

gofmt -l . should produce no output.

## Project Structure

- main.go — command-line application
- task.go — task model, states, and text analyzer
- service.go — task storage, synchronization, and synchronous processing
- worker.go — worker pool, bounded queue, and shutdown
- task_test.go — Checkpoint 1 unit tests
- worker_test.go — Checkpoint 2 concurrency tests
- go.mod — Go module configuration
- README.md — project documentation
```
package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type integrationProcessor struct {
	started chan struct{}
	release chan struct{}
}

func (p integrationProcessor) Process(input string) (Result, error) {
	return p.ProcessContext(context.Background(), input)
}

func (p integrationProcessor) ProcessContext(
	ctx context.Context,
	input string,
) (Result, error) {
	select {
	case p.started <- struct{}{}:
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}

	select {
	case <-p.release:
		return TextAnalyzer{}.ProcessContext(ctx, input)

	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
}

func TestHTTPAsyncSubmissionAndQueueFull(t *testing.T) {
	processor := integrationProcessor{
		started: make(chan struct{}, 10),
		release: make(chan struct{}),
	}

	service := NewService(processor)
	service.processingTimeout = 10 * time.Second
	service.StartWorkers()

	defer service.Shutdown()
	defer close(processor.release)

	handler := NewHandler(service)

	var acceptedIDs []int

	submit := func() int {
		t.Helper()

		response := performRequest(
			handler,
			http.MethodPost,
			"/tasks",
			`{"input":"Hello Go world"}`,
		)

		if response.Code != http.StatusAccepted {
			t.Fatalf("expected 202, got %d: %s",
				response.Code, response.Body.String())
		}

		var created CreateTaskResponse

		if err := json.Unmarshal(
			response.Body.Bytes(), &created,
		); err != nil {
			t.Fatal(err)
		}

		return created.ID
	}

	for i := 0; i < workerCount; i++ {
		acceptedIDs = append(acceptedIDs, submit())
	}

	for i := 0; i < workerCount; i++ {
		select {
		case <-processor.started:
		case <-time.After(3 * time.Second):
			t.Fatal("worker did not start")
		}
	}

	for i := 0; i < queueCapacity; i++ {
		acceptedIDs = append(acceptedIDs, submit())
	}

	response := performRequest(
		handler,
		http.MethodPost,
		"/tasks",
		`{"input":"Extra task"}`,
	)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", response.Code)
	}

	var apiError ErrorResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &apiError,
	); err != nil {
		t.Fatal(err)
	}

	if apiError.Error != ErrQueueFull.Error() {
		t.Fatalf("unexpected error: %s", apiError.Error)
	}

	for _, id := range acceptedIDs[:workerCount] {
		response := performRequest(
			handler,
			http.MethodGet,
			"/tasks/"+strconv.Itoa(id),
			"",
		)

		if response.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", response.Code)
		}

		var task Task

		if err := json.Unmarshal(
			response.Body.Bytes(), &task,
		); err != nil {
			t.Fatal(err)
		}

		if task.State != StateProcessing {
			t.Fatalf("expected Processing, got %s", task.State)
		}
	}

	for _, id := range acceptedIDs[workerCount:] {
		task, err := service.GetTask(id)
		if err != nil {
			t.Fatal(err)
		}

		if task.State != StateQueued {
			t.Fatalf("expected Queued, got %s", task.State)
		}
	}
}

func TestHTTPRequestCancellationBeforeSubmission(t *testing.T) {
	service, handler := newHTTPTestService(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	request := httptest.NewRequest(
		http.MethodPost,
		"/tasks",
		strings.NewReader(`{"input":"Hello Go"}`),
	).WithContext(ctx)

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusRequestTimeout {
		t.Fatalf("expected 408, got %d", response.Code)
	}

	service.mu.RLock()
	count := len(service.tasks)
	service.mu.RUnlock()

	if count != 0 {
		t.Fatal("canceled request must not create a task")
	}
}

func TestHTTPAcceptedTaskSurvivesRequestCancellation(t *testing.T) {
	processor := integrationProcessor{
		started: make(chan struct{}, 1),
		release: make(chan struct{}),
	}

	service := NewService(processor)
	service.StartWorkers()
	defer service.Shutdown()

	released := false

	defer func() {
		if !released {
			close(processor.release)
		}
	}()

	handler := NewHandler(service)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	request := httptest.NewRequest(
		http.MethodPost,
		"/tasks",
		strings.NewReader(`{"input":"Hello Go world"}`),
	).WithContext(ctx)

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", response.Code)
	}

	var created CreateTaskResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &created,
	); err != nil {
		t.Fatal(err)
	}

	select {
	case <-processor.started:
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not start")
	}

	cancel()

	close(processor.release)
	released = true

	shutdownCtx, shutdownCancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer shutdownCancel()

	if err := service.ShutdownContext(shutdownCtx); err != nil {
		t.Fatal(err)
	}

	task, err := service.GetTask(created.ID)
	if err != nil {
		t.Fatal(err)
	}

	if task.State != StateCompleted {
		t.Fatalf("expected Completed, got %s", task.State)
	}

	if task.Result == nil || task.Result.Words != 3 {
		t.Fatal("unexpected task result")
	}
}

func TestHTTPConcurrentRequests(t *testing.T) {
	_, handler := newHTTPTestService(t)

	const requestCount = 30

	var wg sync.WaitGroup

	ids := make(chan int, requestCount)
	failures := make(chan string, requestCount)

	for i := 0; i < requestCount; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			response := performRequest(
				handler,
				http.MethodPost,
				"/tasks",
				`{"input":"Hello Go world"}`,
			)

			if response.Code == http.StatusServiceUnavailable {
				var apiError ErrorResponse

				if err := json.Unmarshal(
					response.Body.Bytes(), &apiError,
				); err != nil || apiError.Error != ErrQueueFull.Error() {
					failures <- "unexpected service error"
				}

				return
			}

			if response.Code != http.StatusAccepted {
				failures <- "unexpected POST status"
				return
			}

			var created CreateTaskResponse

			if err := json.Unmarshal(
				response.Body.Bytes(), &created,
			); err != nil || created.ID <= 0 {
				failures <- "invalid task response"
				return
			}

			ids <- created.ID

			retrieved := performRequest(
				handler,
				http.MethodGet,
				"/tasks/"+strconv.Itoa(created.ID),
				"",
			)

			if retrieved.Code != http.StatusOK {
				failures <- "unexpected GET status"
				return
			}

			var task Task

			if err := json.Unmarshal(
				retrieved.Body.Bytes(), &task,
			); err != nil || task.ID != created.ID {
				failures <- "invalid retrieved task"
			}
		}()
	}

	wg.Wait()

	close(ids)
	close(failures)

	for failure := range failures {
		t.Error(failure)
	}

	seen := make(map[int]bool)

	for id := range ids {
		if seen[id] {
			t.Errorf("duplicate task ID: %d", id)
		}

		seen[id] = true
	}

	if len(seen) == 0 {
		t.Fatal("no tasks were accepted")
	}
}

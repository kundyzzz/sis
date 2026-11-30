package main

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestShutdownContextDrainsQueue(t *testing.T) {
	service := NewService(TextAnalyzer{})
	service.StartWorkers()
	defer service.Shutdown()

	var ids []int

	for i := 0; i < queueCapacity; i++ {
		task, err := service.CreateTask("Hello Go world")
		if err != nil {
			t.Fatal(err)
		}

		if err := service.SubmitTask(task.ID); err != nil {
			t.Fatal(err)
		}

		ids = append(ids, task.ID)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	if err := service.ShutdownContext(ctx); err != nil {
		t.Fatal(err)
	}

	for _, id := range ids {
		task, err := service.GetTask(id)
		if err != nil {
			t.Fatal(err)
		}

		if task.State != StateCompleted {
			t.Fatalf("task %d was not completed: %s",
				id, task.State)
		}

		if task.Result == nil {
			t.Fatalf("task %d has no result", id)
		}
	}

	if _, err := service.CreateTask("New task"); !errors.Is(
		err, ErrServiceStopped,
	) {
		t.Fatalf("expected ErrServiceStopped, got %v", err)
	}
}

func TestShutdownContextDeadline(t *testing.T) {
	processor := contextBlockingProcessor{
		started: make(chan struct{}, 1),
	}

	service := NewService(processor)
	service.processingTimeout = 10 * time.Second

	service.StartWorkers()
	defer service.Shutdown()

	task, err := service.CreateTask("Hello Go")
	if err != nil {
		t.Fatal(err)
	}

	if err := service.SubmitTask(task.ID); err != nil {
		t.Fatal(err)
	}

	select {
	case <-processor.started:
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not start")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		100*time.Millisecond,
	)
	defer cancel()

	err = service.ShutdownContext(ctx)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}

	select {
	case <-service.shutdownDone:
	case <-time.After(3 * time.Second):
		t.Fatal("workers did not terminate after cancellation")
	}

	current, err := service.GetTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}

	if current.State != StateFailed {
		t.Fatalf("expected Failed, got %s", current.State)
	}

	if current.Error != context.Canceled.Error() {
		t.Fatalf("unexpected error: %s", current.Error)
	}

	if current.Result != nil {
		t.Fatal("canceled task must not have a result")
	}
}

func TestShutdownApplication(t *testing.T) {
	service := NewService(TextAnalyzer{})
	service.StartWorkers()
	defer service.Shutdown()

	server := &http.Server{
		Handler: NewHandler(service),
	}

	task, err := service.CreateTask("Hello Go")
	if err != nil {
		t.Fatal(err)
	}

	if err := service.SubmitTask(task.ID); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	if err := shutdownApplication(
		ctx, server, service,
	); err != nil {
		t.Fatal(err)
	}

	current, err := service.GetTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}

	if current.State != StateCompleted {
		t.Fatalf("expected Completed, got %s", current.State)
	}

	if err := service.SubmitTask(task.ID); !errors.Is(
		err, ErrServiceStopped,
	) {
		t.Fatalf("expected ErrServiceStopped, got %v", err)
	}
}

func TestShutdownContextRepeated(t *testing.T) {
	service := NewService(TextAnalyzer{})
	service.StartWorkers()
	defer service.Shutdown()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	for i := 0; i < 3; i++ {
		if err := service.ShutdownContext(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

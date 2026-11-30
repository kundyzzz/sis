package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

type contextBlockingProcessor struct {
	started chan struct{}
}

func (p contextBlockingProcessor) Process(input string) (Result, error) {
	return p.ProcessContext(context.Background(), input)
}

func (p contextBlockingProcessor) ProcessContext(
	ctx context.Context,
	input string,
) (Result, error) {
	p.started <- struct{}{}

	<-ctx.Done()

	return Result{}, ctx.Err()
}

func TestContextNormalProcessing(t *testing.T) {
	analyzer := TextAnalyzer{}

	result, err := analyzer.ProcessContext(
		context.Background(),
		"Hello Go world",
	)

	if err != nil {
		t.Fatal(err)
	}

	expected := Result{
		Words:      3,
		Characters: 14,
		Lines:      1,
	}

	if result != expected {
		t.Fatalf("expected %+v, got %+v", expected, result)
	}
}

func TestContextCanceledProcessing(t *testing.T) {
	analyzer := TextAnalyzer{}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := analyzer.ProcessContext(ctx, "Hello Go")

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestContextExpiredDeadline(t *testing.T) {
	analyzer := TextAnalyzer{}

	ctx, cancel := context.WithDeadline(
		context.Background(),
		time.Now().Add(-time.Second),
	)
	defer cancel()

	_, err := analyzer.ProcessContext(ctx, "Hello Go")

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}
}

func TestContextWorkerTimeout(t *testing.T) {
	processor := contextBlockingProcessor{
		started: make(chan struct{}, 1),
	}

	service := NewService(processor)
	service.processingTimeout = 100 * time.Millisecond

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

	deadline := time.Now().Add(3 * time.Second)

	for time.Now().Before(deadline) {
		current, err := service.GetTask(task.ID)
		if err != nil {
			t.Fatal(err)
		}

		if current.State == StateFailed {
			if current.Error != context.DeadlineExceeded.Error() {
				t.Fatalf("unexpected error: %s", current.Error)
			}

			if current.Result != nil {
				t.Fatal("failed task must not have a result")
			}

			return
		}

		if current.State == StateCompleted {
			t.Fatal("timed-out task must not be completed")
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatal("task did not fail before deadline")
}

func TestContextWorkerCancellation(t *testing.T) {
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

	service.cancelProcessing()

	deadline := time.Now().Add(3 * time.Second)

	for time.Now().Before(deadline) {
		current, err := service.GetTask(task.ID)
		if err != nil {
			t.Fatal(err)
		}

		if current.State == StateFailed {
			if current.Error != context.Canceled.Error() {
				t.Fatalf("unexpected error: %s", current.Error)
			}

			if current.Result != nil {
				t.Fatal("canceled task must not have a result")
			}

			return
		}

		if current.State == StateCompleted {
			t.Fatal("canceled task must not be completed")
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatal("task was not canceled before deadline")
}

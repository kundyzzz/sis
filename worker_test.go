package main

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

type blockingProcessor struct {
	started chan struct{}
	release chan struct{}
}

func (p *blockingProcessor) Process(input string) (Result, error) {
	p.started <- struct{}{}
	<-p.release

	return TextAnalyzer{}.Process(input)
}

type failingProcessor struct{}

func (p failingProcessor) Process(input string) (Result, error) {
	return Result{}, errors.New("processing failed")
}

func waitForState(
	t *testing.T,
	s *Service,
	id int,
	expected TaskState,
) *Task {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)

	for time.Now().Before(deadline) {
		task, err := s.GetTask(id)
		if err != nil {
			t.Fatal(err)
		}

		if task.State == expected {
			return task
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatalf(
		"task %d did not reach state %s",
		id,
		expected,
	)

	return nil
}

func waitForStarted(t *testing.T, started <-chan struct{}) {
	t.Helper()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not start processing")
	}
}

func TestWorkersProcessTasks(t *testing.T) {
	s := newTestService()
	s.StartWorkers()
	defer s.Shutdown()

	var ids []int

	for i := 0; i < 3; i++ {
		task, err := s.CreateTask(
			fmt.Sprintf("Hello Go %d", i),
		)
		if err != nil {
			t.Fatal(err)
		}

		if err := s.SubmitTask(task.ID); err != nil {
			t.Fatal(err)
		}

		ids = append(ids, task.ID)
	}

	for _, id := range ids {
		task := waitForState(
			t,
			s,
			id,
			StateCompleted,
		)

		if task.Result == nil {
			t.Fatalf("task %d has no result", id)
		}

		if task.Result.Words != 3 {
			t.Errorf(
				"task %d: expected 3 words, got %d",
				id,
				task.Result.Words,
			)
		}
	}
}

func TestWorkersRunConcurrently(t *testing.T) {
	p := &blockingProcessor{
		started: make(chan struct{}, workerCount),
		release: make(chan struct{}),
	}

	s := NewService(p)
	s.StartWorkers()

	defer s.Shutdown()
	defer close(p.release)

	for i := 0; i < workerCount; i++ {
		task, err := s.CreateTask(
			fmt.Sprintf("Concurrent task %d", i),
		)
		if err != nil {
			t.Fatal(err)
		}

		if err := s.SubmitTask(task.ID); err != nil {
			t.Fatal(err)
		}
	}

	for i := 0; i < workerCount; i++ {
		waitForStarted(t, p.started)
	}
}

func TestDuplicateSubmission(t *testing.T) {
	p := &blockingProcessor{
		started: make(chan struct{}, 1),
		release: make(chan struct{}),
	}

	s := NewService(p)
	s.StartWorkers()

	defer s.Shutdown()
	defer close(p.release)

	task, err := s.CreateTask("Hello")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.SubmitTask(task.ID); err != nil {
		t.Fatal(err)
	}

	err = s.SubmitTask(task.ID)

	if !errors.Is(err, ErrInvalidState) {
		t.Errorf(
			"expected ErrInvalidState, got %v",
			err,
		)
	}
}

func TestQueueFull(t *testing.T) {
	p := &blockingProcessor{
		started: make(
			chan struct{},
			workerCount+queueCapacity,
		),
		release: make(chan struct{}),
	}

	s := NewService(p)
	s.StartWorkers()

	defer s.Shutdown()
	defer close(p.release)

	for i := 0; i < workerCount; i++ {
		task, err := s.CreateTask(
			fmt.Sprintf("Worker task %d", i),
		)
		if err != nil {
			t.Fatal(err)
		}

		if err := s.SubmitTask(task.ID); err != nil {
			t.Fatal(err)
		}
	}

	for i := 0; i < workerCount; i++ {
		waitForStarted(t, p.started)
	}

	for i := 0; i < queueCapacity; i++ {
		task, err := s.CreateTask(
			fmt.Sprintf("Queued task %d", i),
		)
		if err != nil {
			t.Fatal(err)
		}

		if err := s.SubmitTask(task.ID); err != nil {
			t.Fatal(err)
		}

		queued, err := s.GetTask(task.ID)
		if err != nil {
			t.Fatal(err)
		}

		if queued.State != StateQueued {
			t.Errorf(
				"expected Queued, got %s",
				queued.State,
			)
		}
	}

	extra, err := s.CreateTask("Extra task")
	if err != nil {
		t.Fatal(err)
	}

	err = s.SubmitTask(extra.ID)

	if !errors.Is(err, ErrQueueFull) {
		t.Errorf(
			"expected ErrQueueFull, got %v",
			err,
		)
	}

	pending, err := s.GetTask(extra.ID)
	if err != nil {
		t.Fatal(err)
	}

	if pending.State != StatePending {
		t.Errorf(
			"expected Pending, got %s",
			pending.State,
		)
	}
}

func TestConcurrentTaskCreation(t *testing.T) {
	s := newTestService()

	var wg sync.WaitGroup
	var mu sync.Mutex

	ids := make(map[int]bool)

	for i := 0; i < 50; i++ {
		wg.Add(1)

		go func(i int) {
			defer wg.Done()

			task, err := s.CreateTask(
				fmt.Sprintf("Task %d", i),
			)
			if err != nil {
				t.Error(err)
				return
			}

			mu.Lock()
			ids[task.ID] = true
			mu.Unlock()
		}(i)
	}

	wg.Wait()

	if len(ids) != 50 {
		t.Errorf(
			"expected 50 unique IDs, got %d",
			len(ids),
		)
	}
}

func TestSubmitBeforeStart(t *testing.T) {
	s := newTestService()

	task, err := s.CreateTask("Hello")
	if err != nil {
		t.Fatal(err)
	}

	err = s.SubmitTask(task.ID)

	if !errors.Is(err, ErrWorkersNotStarted) {
		t.Errorf(
			"expected ErrWorkersNotStarted, got %v",
			err,
		)
	}

	s.Shutdown()
}

func TestSubmitMissingTask(t *testing.T) {
	s := newTestService()
	s.StartWorkers()
	defer s.Shutdown()

	err := s.SubmitTask(999)

	if !errors.Is(err, ErrTaskNotFound) {
		t.Errorf(
			"expected ErrTaskNotFound, got %v",
			err,
		)
	}
}

func TestShutdown(t *testing.T) {
	s := newTestService()
	s.StartWorkers()

	task, err := s.CreateTask("Hello Go")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.SubmitTask(task.ID); err != nil {
		t.Fatal(err)
	}

	s.Shutdown()
	s.Shutdown()

	result, err := s.GetTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}

	if result.State != StateCompleted {
		t.Errorf(
			"expected Completed, got %s",
			result.State,
		)
	}

	if result.Result == nil {
		t.Fatal("accepted task was not processed")
	}

	err = s.SubmitTask(task.ID)

	if !errors.Is(err, ErrServiceStopped) {
		t.Errorf(
			"expected ErrServiceStopped, got %v",
			err,
		)
	}

	_, err = s.CreateTask("New task")

	if !errors.Is(err, ErrServiceStopped) {
		t.Errorf(
			"expected ErrServiceStopped, got %v",
			err,
		)
	}

	err = s.ProcessTask(task.ID)

	if !errors.Is(err, ErrServiceStopped) {
		t.Errorf(
			"expected ErrServiceStopped, got %v",
			err,
		)
	}
}

func TestProcessingFailure(t *testing.T) {
	s := NewService(failingProcessor{})
	s.StartWorkers()
	defer s.Shutdown()

	task, err := s.CreateTask("Test failure")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.SubmitTask(task.ID); err != nil {
		t.Fatal(err)
	}

	failed := waitForState(
		t,
		s,
		task.ID,
		StateFailed,
	)

	if failed.Error == "" {
		t.Error("expected processing error")
	}

	if failed.Result != nil {
		t.Error("failed task must not have a result")
	}

	err = s.SubmitTask(task.ID)

	if !errors.Is(err, ErrInvalidState) {
		t.Errorf(
			"expected ErrInvalidState, got %v",
			err,
		)
	}
}

func TestConcurrentRetrieval(t *testing.T) {
	p := &blockingProcessor{
		started: make(chan struct{}, 1),
		release: make(chan struct{}),
	}

	s := NewService(p)
	s.StartWorkers()

	defer s.Shutdown()
	defer close(p.release)

	task, err := s.CreateTask("Hello concurrent Go")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.SubmitTask(task.ID); err != nil {
		t.Fatal(err)
	}

	waitForStarted(t, p.started)

	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			current, err := s.GetTask(task.ID)
			if err != nil {
				t.Error(err)
				return
			}

			if current.State != StateProcessing {
				t.Errorf(
					"expected Processing, got %s",
					current.State,
				)
			}
		}()
	}

	wg.Wait()
}

func TestRetryAfterQueueFull(t *testing.T) {
	p := &blockingProcessor{
		started: make(
			chan struct{},
			workerCount+queueCapacity+1,
		),
		release: make(chan struct{}),
	}

	s := NewService(p)
	s.StartWorkers()

	released := false

	defer func() {
		if !released {
			close(p.release)
		}
		s.Shutdown()
	}()

	for i := 0; i < workerCount; i++ {
		task, err := s.CreateTask(
			fmt.Sprintf("Active %d", i),
		)
		if err != nil {
			t.Fatal(err)
		}

		if err := s.SubmitTask(task.ID); err != nil {
			t.Fatal(err)
		}
	}

	for i := 0; i < workerCount; i++ {
		waitForStarted(t, p.started)
	}

	for i := 0; i < queueCapacity; i++ {
		task, err := s.CreateTask(
			fmt.Sprintf("Waiting %d", i),
		)
		if err != nil {
			t.Fatal(err)
		}

		if err := s.SubmitTask(task.ID); err != nil {
			t.Fatal(err)
		}
	}

	extra, err := s.CreateTask("Retry this task")
	if err != nil {
		t.Fatal(err)
	}

	err = s.SubmitTask(extra.ID)

	if !errors.Is(err, ErrQueueFull) {
		t.Fatalf(
			"expected ErrQueueFull, got %v",
			err,
		)
	}

	close(p.release)
	released = true

	for i := 0; i < queueCapacity; i++ {
		waitForStarted(t, p.started)
	}

	if err := s.SubmitTask(extra.ID); err != nil {
		t.Fatalf("retry failed: %v", err)
	}

	result := waitForState(
		t,
		s,
		extra.ID,
		StateCompleted,
	)

	if result.Result == nil {
		t.Fatal("retried task has no result")
	}
}

func TestConcurrentSubmitAndShutdown(t *testing.T) {
	s := newTestService()
	s.StartWorkers()

	const count = 30

	ids := make([]int, count)

	for i := 0; i < count; i++ {
		task, err := s.CreateTask(
			fmt.Sprintf("Task %d", i),
		)
		if err != nil {
			t.Fatal(err)
		}

		ids[i] = task.ID
	}

	var wg sync.WaitGroup
	var mu sync.Mutex

	accepted := make(map[int]bool)

	for _, id := range ids {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			err := s.SubmitTask(id)

			if err == nil {
				mu.Lock()
				accepted[id] = true
				mu.Unlock()
				return
			}

			if !errors.Is(err, ErrQueueFull) &&
				!errors.Is(err, ErrServiceStopped) {

				t.Errorf(
					"unexpected submission error: %v",
					err,
				)
			}
		}(id)
	}

	shutdownDone := make(chan struct{})

	go func() {
		s.Shutdown()
		close(shutdownDone)
	}()

	wg.Wait()

	select {
	case <-shutdownDone:
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown did not finish")
	}

	for id := range accepted {
		task, err := s.GetTask(id)
		if err != nil {
			t.Fatal(err)
		}

		if task.State != StateCompleted {
			t.Errorf(
				"accepted task %d: expected Completed, got %s",
				id,
				task.State,
			)
		}

		if task.Result == nil {
			t.Errorf(
				"accepted task %d has no result",
				id,
			)
		}
	}
}

func TestSnapshotIsolation(t *testing.T) {
	s := newTestService()

	task, err := s.CreateTask("Hello Go")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.ProcessTask(task.ID); err != nil {
		t.Fatal(err)
	}

	snapshot, err := s.GetTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}

	snapshot.State = StatePending
	snapshot.Result.Words = 999

	actual, err := s.GetTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}

	if actual.State != StateCompleted {
		t.Error("external snapshot changed internal state")
	}

	if actual.Result == nil || actual.Result.Words != 2 {
		t.Error("external snapshot changed internal result")
	}
}

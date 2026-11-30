package main

import (
	"context"
	"errors"
)

var (
	ErrQueueFull         = errors.New("task queue is full")
	ErrServiceStopped    = errors.New("service is stopped")
	ErrWorkersNotStarted = errors.New("workers are not started")
)

const (
	workerCount   = 2
	queueCapacity = 3
)

func (s *Service) StartWorkers() {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()

	if s.workersStarted || s.stopped {
		return
	}

	s.workersStarted = true

	for i := 0; i < workerCount; i++ {
		s.workerWG.Add(1)
		go s.worker()
	}
}

func (s *Service) worker() {
	defer s.workerWG.Done()

	for taskID := range s.queue {
		s.processQueuedTask(taskID)
	}
}

func (s *Service) processQueuedTask(id int) {
	s.mu.Lock()

	task, exists := s.tasks[id]
	if !exists || task.State != StateQueued {
		s.mu.Unlock()
		return
	}

	task.State = StateProcessing
	input := task.Input

	s.mu.Unlock()

	result, err := s.processWithContext(
		s.processingContext,
		input,
	)

	s.mu.Lock()
	defer s.mu.Unlock()

	if err != nil {
		task.State = StateFailed
		task.Error = err.Error()
		task.Result = nil
		return
	}

	task.Result = &result
	task.Error = ""
	task.State = StateCompleted
}

func (s *Service) SubmitTask(id int) error {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()

	if s.stopped {
		return ErrServiceStopped
	}

	if !s.workersStarted {
		return ErrWorkersNotStarted
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	task, exists := s.tasks[id]
	if !exists {
		return ErrTaskNotFound
	}

	if task.State != StatePending {
		return ErrInvalidState
	}

	task.State = StateQueued

	select {
	case s.queue <- id:
		return nil

	default:
		task.State = StatePending
		return ErrQueueFull
	}
}

func (s *Service) BeginShutdown() {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()

	if !s.stopped {
		s.stopped = true
		close(s.queue)
	}

	s.shutdownOnce.Do(func() {
		go func() {
			s.workerWG.Wait()
			s.activeWG.Wait()

			s.cancelProcessing()
			close(s.shutdownDone)
		}()
	})
}

func (s *Service) ShutdownContext(ctx context.Context) error {
	s.BeginShutdown()

	select {
	case <-s.shutdownDone:
		return nil

	case <-ctx.Done():
		s.cancelProcessing()
		return ctx.Err()
	}
}

func (s *Service) Shutdown() {
	_ = s.ShutdownContext(context.Background())
}

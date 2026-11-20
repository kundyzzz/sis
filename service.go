package main

import (
	"errors"
	"strings"
	"sync"
)

var (
	ErrTaskNotFound = errors.New("task not found")
	ErrInvalidState = errors.New("task is not pending")
)

type Service struct {
	tasks     map[int]*Task
	nextID    int
	processor Processor

	mu          sync.RWMutex
	lifecycleMu sync.Mutex

	queue    chan int
	workerWG sync.WaitGroup
	activeWG sync.WaitGroup

	workersStarted bool
	stopped        bool
}

func NewService(processor Processor) *Service {
	return &Service{
		tasks:     make(map[int]*Task),
		nextID:    1,
		processor: processor,
		queue:     make(chan int, queueCapacity),
	}
}

func (s *Service) CreateTask(input string) (*Task, error) {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()

	if s.stopped {
		return nil, ErrServiceStopped
	}

	if strings.TrimSpace(input) == "" {
		return nil, ErrEmptyInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	task := &Task{
		ID:    s.nextID,
		Input: input,
		State: StatePending,
	}

	s.tasks[task.ID] = task
	s.nextID++

	return cloneTask(task), nil
}

func (s *Service) GetTask(id int) (*Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	task, exists := s.tasks[id]
	if !exists {
		return nil, ErrTaskNotFound
	}

	return cloneTask(task), nil
}

func (s *Service) ProcessTask(id int) error {
	s.lifecycleMu.Lock()

	if s.stopped {
		s.lifecycleMu.Unlock()
		return ErrServiceStopped
	}

	s.mu.Lock()

	task, exists := s.tasks[id]
	if !exists {
		s.mu.Unlock()
		s.lifecycleMu.Unlock()
		return ErrTaskNotFound
	}

	if task.State != StatePending {
		s.mu.Unlock()
		s.lifecycleMu.Unlock()
		return ErrInvalidState
	}

	task.State = StateProcessing
	input := task.Input

	s.activeWG.Add(1)

	s.mu.Unlock()
	s.lifecycleMu.Unlock()

	defer s.activeWG.Done()

	result, err := s.processor.Process(input)

	s.mu.Lock()
	defer s.mu.Unlock()

	if err != nil {
		task.State = StateFailed
		task.Error = err.Error()
		task.Result = nil
		return err
	}

	task.Result = &result
	task.Error = ""
	task.State = StateCompleted

	return nil
}

func cloneTask(task *Task) *Task {
	if task == nil {
		return nil
	}

	copied := *task

	if task.Result != nil {
		resultCopy := *task.Result
		copied.Result = &resultCopy
	}

	return &copied
}

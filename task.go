package main

import (
	"context"
	"errors"
	"strings"
	"unicode"
)

var ErrEmptyInput = errors.New("text cannot be empty")

type TaskState string

const (
	StatePending    TaskState = "Pending"
	StateQueued     TaskState = "Queued"
	StateProcessing TaskState = "Processing"
	StateCompleted  TaskState = "Completed"
	StateFailed     TaskState = "Failed"
)

type Result struct {
	Words      int `json:"words"`
	Characters int `json:"characters"`
	Lines      int `json:"lines"`
}

type Task struct {
	ID     int       `json:"id"`
	Input  string    `json:"input"`
	State  TaskState `json:"status"`
	Result *Result   `json:"result,omitempty"`
	Error  string    `json:"error,omitempty"`
}

type Processor interface {
	Process(input string) (Result, error)
}

type ContextProcessor interface {
	ProcessContext(ctx context.Context, input string) (Result, error)
}

type TextAnalyzer struct{}

func (a TextAnalyzer) Process(input string) (Result, error) {
	return a.ProcessContext(context.Background(), input)
}

func (a TextAnalyzer) ProcessContext(
	ctx context.Context,
	input string,
) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	result := Result{
		Lines: 1,
	}

	inWord := false

	for _, char := range input {
		select {
		case <-ctx.Done():
			return Result{}, ctx.Err()
		default:
		}

		result.Characters++

		if char == '\n' {
			result.Lines++
		}

		if unicode.IsSpace(char) {
			inWord = false
		} else if !inWord {
			result.Words++
			inWord = true
		}
	}

	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	if result.Words == 0 {
		return Result{}, ErrEmptyInput
	}

	return result, nil
}

func validateInput(input string) error {
	if strings.TrimSpace(input) == "" {
		return ErrEmptyInput
	}

	return nil
}

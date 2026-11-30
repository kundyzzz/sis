package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
)

type API struct {
	service *Service
}

type CreateTaskRequest struct {
	Input string `json:"input"`
}

type CreateTaskResponse struct {
	ID     int       `json:"id"`
	Status TaskState `json:"status"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

func NewHandler(service *Service) http.Handler {
	api := &API{service: service}

	mux := http.NewServeMux()

	mux.HandleFunc("POST /tasks", api.createTask)
	mux.HandleFunc("GET /tasks/{id}", api.getTask)

	return mux
}

func (a *API) createTask(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var request CreateTaskRequest

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}

	if err := validateInput(request.Input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := r.Context().Err(); err != nil {
		writeServiceError(w, err)
		return
	}

	task, err := a.service.CreateTask(request.Input)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	if err := a.service.SubmitTask(task.ID); err != nil {
		writeServiceError(w, err)
		return
	}

	currentTask, err := a.service.GetTask(task.ID)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, CreateTaskResponse{
		ID:     currentTask.ID,
		Status: currentTask.State,
	})
}

func (a *API) getTask(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))

	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid task ID")
		return
	}

	task, err := a.service.GetTask(id)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, task)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, ErrorResponse{
		Error: message,
	})
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrEmptyInput):
		writeError(w, http.StatusBadRequest, err.Error())

	case errors.Is(err, ErrTaskNotFound):
		writeError(w, http.StatusNotFound, err.Error())

	case errors.Is(err, ErrInvalidState):
		writeError(w, http.StatusConflict, err.Error())

	case errors.Is(err, ErrQueueFull):
		writeError(w, http.StatusServiceUnavailable, err.Error())

	case errors.Is(err, ErrServiceStopped):
		writeError(w, http.StatusServiceUnavailable, err.Error())

	case errors.Is(err, ErrWorkersNotStarted):
		writeError(w, http.StatusServiceUnavailable, err.Error())

	case errors.Is(err, context.Canceled):
		writeError(w, http.StatusRequestTimeout, err.Error())

	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, err.Error())

	default:
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

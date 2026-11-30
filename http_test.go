package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func newHTTPTestService(t *testing.T) (*Service, http.Handler) {
	t.Helper()

	service := NewService(TextAnalyzer{})
	service.StartWorkers()

	t.Cleanup(service.Shutdown)

	return service, NewHandler(service)
}

func performRequest(
	handler http.Handler,
	method string,
	path string,
	body string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		method,
		path,
		strings.NewReader(body),
	)

	request.Header.Set("Content-Type", "application/json")

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	return response
}

func TestHTTPCreateAndGetTask(t *testing.T) {
	_, handler := newHTTPTestService(t)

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

	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	if created.ID <= 0 {
		t.Fatal("expected a valid task ID")
	}

	path := "/tasks/" + strconv.Itoa(created.ID)
	deadline := time.Now().Add(3 * time.Second)

	for time.Now().Before(deadline) {
		response = performRequest(
			handler,
			http.MethodGet,
			path,
			"",
		)

		if response.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", response.Code)
		}

		var task Task

		if err := json.Unmarshal(response.Body.Bytes(), &task); err != nil {
			t.Fatal(err)
		}

		if task.ID != created.ID {
			t.Fatal("unexpected task ID")
		}

		if task.State == StateFailed {
			t.Fatalf("task failed: %s", task.Error)
		}

		if task.State == StateCompleted {
			expected := Result{
				Words:      3,
				Characters: 14,
				Lines:      1,
			}

			if task.Result == nil || *task.Result != expected {
				t.Fatalf("unexpected result: %+v", task.Result)
			}

			return
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatal("task did not complete before deadline")
}

func TestHTTPInvalidInput(t *testing.T) {
	_, handler := newHTTPTestService(t)

	cases := []struct {
		name string
		body string
	}{
		{"Empty input", `{"input":""}`},
		{"Whitespace input", `{"input":"   "}`},
		{"Missing input", `{}`},
		{"Invalid JSON", `{"input":`},
		{"Wrong data type", `{"input":123}`},
		{"Unknown field", `{"input":"hello","extra":true}`},
		{"Multiple JSON objects", `{"input":"hello"} {}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := performRequest(
				handler,
				http.MethodPost,
				"/tasks",
				tc.body,
			)

			if response.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d", response.Code)
			}

			var result ErrorResponse

			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}

			if result.Error == "" {
				t.Fatal("expected an error message")
			}
		})
	}
}

func TestHTTPTaskNotFound(t *testing.T) {
	_, handler := newHTTPTestService(t)

	response := performRequest(
		handler,
		http.MethodGet,
		"/tasks/999",
		"",
	)

	if response.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", response.Code)
	}
}

func TestHTTPInvalidTaskID(t *testing.T) {
	_, handler := newHTTPTestService(t)

	for _, id := range []string{"abc", "0", "-1"} {
		t.Run(id, func(t *testing.T) {
			response := performRequest(
				handler,
				http.MethodGet,
				"/tasks/"+id,
				"",
			)

			if response.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d", response.Code)
			}
		})
	}
}

func TestHTTPMethodNotAllowed(t *testing.T) {
	_, handler := newHTTPTestService(t)

	response := performRequest(
		handler,
		http.MethodDelete,
		"/tasks/1",
		"",
	)

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", response.Code)
	}
}

func TestHTTPServiceStopped(t *testing.T) {
	service, handler := newHTTPTestService(t)

	service.Shutdown()

	response := performRequest(
		handler,
		http.MethodPost,
		"/tasks",
		`{"input":"Hello Go"}`,
	)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", response.Code)
	}
}

func TestHTTPWorkersNotStarted(t *testing.T) {
	service := NewService(TextAnalyzer{})
	t.Cleanup(service.Shutdown)

	handler := NewHandler(service)

	response := performRequest(
		handler,
		http.MethodPost,
		"/tasks",
		`{"input":"Hello Go"}`,
	)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", response.Code)
	}
}

func TestHTTPJSONContentType(t *testing.T) {
	_, handler := newHTTPTestService(t)

	response := performRequest(
		handler,
		http.MethodPost,
		"/tasks",
		`{"input":"Hello Go"}`,
	)

	if response.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", response.Code)
	}

	if response.Header().Get("Content-Type") != "application/json" {
		t.Fatal("expected application/json content type")
	}
}

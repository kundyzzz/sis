package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const (
	serverAddress   = "127.0.0.1:8080"
	shutdownTimeout = 10 * time.Second
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "cli" {
		runCLI()
		return
	}

	if err := runServer(); err != nil {
		log.Println("Application error:", err)
		os.Exit(1)
	}
}

func runServer() error {
	service := NewService(TextAnalyzer{})
	service.StartWorkers()

	server := &http.Server{
		Addr:              serverAddress,
		Handler:           NewHandler(service),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
	}

	signalContext, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	serverErrors := make(chan error, 1)

	go func() {
		log.Println("Text Analyzer HTTP API")
		log.Println("Server listening on http://" + serverAddress)
		log.Println("Press Ctrl+C to stop the server")

		serverErrors <- server.ListenAndServe()
	}()

	var serverErr error

	select {
	case <-signalContext.Done():
		log.Println("Shutdown signal received")

	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			serverErr = err
		}
	}

	stop()

	shutdownContext, cancel := context.WithTimeout(
		context.Background(),
		shutdownTimeout,
	)
	defer cancel()

	shutdownErr := shutdownApplication(
		shutdownContext,
		server,
		service,
	)

	if shutdownErr != nil {
		log.Println("Shutdown error:", shutdownErr)
	} else {
		log.Println("HTTP server and workers stopped successfully")
	}

	return errors.Join(serverErr, shutdownErr)
}

func shutdownApplication(
	ctx context.Context,
	server *http.Server,
	service *Service,
) error {
	service.BeginShutdown()

	httpErr := server.Shutdown(ctx)

	if httpErr != nil {
		_ = server.Close()
	}

	workerErr := service.ShutdownContext(ctx)

	return errors.Join(httpErr, workerErr)
}

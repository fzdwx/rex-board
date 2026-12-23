package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fzdwx/rex-board/internal/httpapi"
	"github.com/fzdwx/rex-board/internal/storage"
)

func main() {
	address := flag.String("addr", "127.0.0.1:4318", "HTTP listen address")
	databasePath := flag.String("db", "data/rex-board.sqlite", "SQLite database path")
	flag.Parse()

	store, err := storage.Open(*databasePath)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			if err := store.ExpireStaged(ctx); err != nil && ctx.Err() == nil {
				log.Printf("expire staged attachments: %v", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()

	host, _ := os.Hostname()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Content-Type", "application/json")
		if err := store.Ping(context.Background()); err != nil {
			response.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(response).Encode(map[string]string{"status": "error", "database": "unavailable"})
			return
		}
		_ = json.NewEncoder(response).Encode(map[string]string{"status": "ok", "database": "ok"})
	})
	mux.HandleFunc("GET /{$}", func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(response).Encode(map[string]string{
			"service": "rex-boardd",
			"status":  "ready",
		})
	})
	mux.Handle("/", (&httpapi.Server{Store: store, Host: host, PreviewURL: os.Getenv("REX_BOARD_PREVIEW_URL")}).Handler())

	log.Printf("rex-boardd listening on %s", *address)
	server := &http.Server{Addr: *address, Handler: mux}
	go func() {
		<-ctx.Done()
		_ = server.Shutdown(context.Background())
	}()
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

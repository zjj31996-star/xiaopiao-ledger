package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/zjj31996-star/xiaopiao-ledger/internal/api"
	"github.com/zjj31996-star/xiaopiao-ledger/internal/db"
)

//go:embed frontend/*
var embeddedFrontend embed.FS

func main() {
	// Keep Go runtime heap compact on constrained single-core VPS environments.
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(28 << 20) // 28 MiB soft cap
	}
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(40)
	}

	addr := strings.TrimSpace(os.Getenv("XIAOPIAO_ADDR"))
	if addr == "" {
		addr = "127.0.0.1:18910"
	}
	dataDir := strings.TrimSpace(os.Getenv("XIAOPIAO_DATA_DIR"))
	if dataDir == "" {
		dataDir = "./data"
	}

	store, err := db.Open(dataDir)
	if err != nil {
		log.Fatalf("failed to open ledger db: %v", err)
	}
	defer store.Close()

	var frontFS fs.FS
	if customDir := strings.TrimSpace(os.Getenv("XIAOPIAO_FRONTEND_DIR")); customDir != "" {
		if st, err := os.Stat(customDir); err == nil && st.IsDir() {
			log.Printf("serving frontend from disk: %s", customDir)
			frontFS = os.DirFS(customDir)
		}
	}
	if frontFS == nil {
		sub, err := fs.Sub(embeddedFrontend, "frontend")
		if err != nil {
			log.Fatalf("embed frontend sub fs: %v", err)
		}
		frontFS = sub
	}

	srv := api.NewServer(store, frontFS)
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("小票本 (XiaoPiao Ledger) v%s listening on http://%s (data: %s)", api.AppVersion, addr, dataDir)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		log.Fatalf("server error: %v", err)
	case sig := <-sigCh:
		log.Printf("received %s, shutting down gracefully...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
	}
}

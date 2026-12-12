package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"roomtone/internal/api"
	"roomtone/internal/config"
	"roomtone/internal/model"
	"roomtone/internal/navidrome"
	"roomtone/internal/store"
)

var buildVersion = "development"
var buildRevision = "unknown"

func build() model.Build { return model.Build{Version: buildVersion, Revision: buildRevision} }

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	var err error
	switch {
	case len(os.Args) == 1:
		err = run(logger)
	case len(os.Args) == 2 && os.Args[1] == "version":
		err = json.NewEncoder(os.Stdout).Encode(build())
	case len(os.Args) == 3 && os.Args[1] == "probe":
		err = probe(os.Args[2])
	default:
		err = errors.New("usage: roomtone [version | probe URL]")
	}
	if err != nil {
		logger.Error("roomtone exited", "error", err)
		os.Exit(1)
	}
}

func probe(url string) error {
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health probe returned %d", resp.StatusCode)
	}
	return nil
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Build = build()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := store.Open(ctx, cfg.DBPath, cfg.Key, cfg.Admin)
	if err != nil {
		return err
	}
	defer db.Close()

	server := &http.Server{
		Addr: cfg.ListenAddr, Handler: api.New(ctx, db, navidrome.New(cfg.Engine), logger, cfg),
		ReadHeaderTimeout: 8 * time.Second, ReadTimeout: 25 * time.Second,
		IdleTimeout: 75 * time.Second, MaxHeaderBytes: 32 << 10,
	}
	result := make(chan error, 1)
	go func() {
		logger.Info("roomtone listening", "address", cfg.ListenAddr)
		result <- server.ListenAndServe()
	}()
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		stop()
		shutdown, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			logger.Warn("closed remaining connections", "error", err)
		}
		if err := <-result; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"camada_abstracao/core"
	"camada_abstracao/ixc"
	"camada_abstracao/tools"
)

func main() {
	host, token := os.Getenv("IXC_HOST"), os.Getenv("IXC_TOKEN")
	if host == "" || token == "" {
		log.Fatal("configure IXC_HOST e IXC_TOKEN")
	}
	repo, err := ixc.New(host, token, os.Getenv("IXC_ALLOW_INSECURE_HTTP") == "true")
	if err != nil {
		log.Fatal(err)
	}
	raw, err := os.ReadFile(os.Getenv("GATEWAY_AGENTS_FILE"))
	if err != nil {
		log.Fatal("configure GATEWAY_AGENTS_FILE (veja agents.example.json): ", err)
	}
	var agents core.Agents
	if err := json.Unmarshal(raw, &agents); err != nil {
		log.Fatal("arquivo de agentes inválido: ", err)
	}
	if err := agents.Validate(); err != nil {
		log.Fatal(err)
	}
	registry := core.NewRegistry()
	for _, tool := range tools.All(repo) {
		if err := registry.Register(tool); err != nil {
			log.Fatal(err)
		}
	}
	addr := os.Getenv("GATEWAY_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	executor := core.NewExecutor(registry, slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	server := &http.Server{
		Addr:              addr,
		Handler:           core.NewHTTPHandler(executor, agents),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("gateway ouvindo em %s", addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// Command mcp-gateway serves the restricted DREVK MCP gateway over HTTP for
// the local Compose lab. It uses only synthetic fixture tickets and has no
// external network dependencies.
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

	"github.com/Shikhyy/drevk/internal/mcp"
)

func main() {
	listen := os.Getenv("DREVK_GATEWAY_LISTEN")
	if listen == "" {
		listen = "127.0.0.1:8090"
	}
	gw := mcp.NewEmbeddedGateway(nil)
	srv := &http.Server{
		Addr:              listen,
		Handler:           mcp.Handler(gw),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	log.Printf("drevk mcp-gateway listening on %s (synthetic fixtures only)", listen)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("mcp-gateway: %v", err)
	}
}

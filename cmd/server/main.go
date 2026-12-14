// Task Platform server: ek hi binary me API, webhook grahan aur
// (gupt raaste par) admin panel. PORT env ka samman hota hai.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"taskplatform/internal/api"
	"taskplatform/internal/config"
	"taskplatform/internal/store"
	"taskplatform/internal/wapix"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("server: database: %v", err)
	}
	defer db.Close()

	server, err := api.New(cfg, db, wapix.New(cfg.WapixBaseURL, cfg.WapixAPIKey))
	if err != nil {
		log.Fatalf("server: %v", err)
	}
	if !cfg.AdminEnabled() {
		log.Printf("server: admin band hai (gupt raasta ya admin pehchan set nahi)")
	}
	if cfg.WebhookSecret == "" {
		log.Printf("server: chetaavni — WAPIX_WEBHOOK_SECRET set nahi, webhook bina dastakhat jaanch ke chalega")
	}

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("server: port %s par sun raha hai", cfg.Port)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("server: band karna: %v", err)
	}
}

package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"amg-ecommerce/backend/pkg/identity/auth/authimpl"
	identityrest "amg-ecommerce/backend/pkg/identity/protocol/rest"
	"amg-ecommerce/backend/pkg/identity/storage/postgres"
	marketrest "amg-ecommerce/backend/pkg/market/protocol/rest"
	"amg-ecommerce/backend/pkg/market/storage/postgres/migrations"
	"amg-ecommerce/backend/pkg/notifications"
)

func Run(ctx context.Context, seed bool) error {
	if os.Getenv("DATABASE_URL") == "" {
		return errors.New("DATABASE_URL is required")
	}
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(5)
	startup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	service, err := authimpl.NewService(postgres.NewStore(db), os.Getenv("JWT_SIGNING_KEY"))
	if err != nil {
		return err
	}
	if err := migrations.Run(startup, db); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	if seed {
		return service.SeedAdmin(startup, os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_PASSWORD"))
	}

	origin := setting("MARKET_ORIGIN", "http://localhost:3000")
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.User != nil || origin != parsed.Scheme+"://"+parsed.Host {
		return errors.New("MARKET_ORIGIN must be the browser origin without a trailing slash")
	}
	var returnWindow time.Duration
	if value := os.Getenv("MARKET_COD_RETURN_WINDOW"); value != "" {
		returnWindow, err = time.ParseDuration(value)
		if err != nil || returnWindow <= 0 {
			return errors.New("MARKET_COD_RETURN_WINDOW must be a positive duration, such as 24h")
		}
	}
	switch os.Getenv("MARKET_EMAIL_MODE") {
	case "", "off":
	case "local":
		workerCtx, stopWorker := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			notifications.Run(workerCtx, db, notifications.ProtectedSender{Sender: notifications.LocalInbox{DB: db}, Secret: []byte(os.Getenv("JWT_SIGNING_KEY"))})
		}()
		defer func() { stopWorker(); <-done }()
	default:
		return errors.New("MARKET_EMAIL_MODE must be off or local")
	}
	identity := identityrest.NewServer(service, origin)
	if os.Getenv("MARKET_EMAIL_MODE") == "local" {
		identity.EnableRecovery()
	}
	handler := marketrest.NewServerWithReturnWindow(db, identity, returnWindow)
	server := &http.Server{
		Addr: setting("MARKET_ADDR", "127.0.0.1:8080"), Handler: http.TimeoutHandler(handler, 10*time.Second, "request timed out"),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
	}
	result := make(chan error, 1)
	go func() { result <- server.ListenAndServe() }()
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		return server.Shutdown(shutdown)
	}
}

func setting(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

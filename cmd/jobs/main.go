package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/trapped/jobs/internal/ai"
	"github.com/trapped/jobs/internal/app"
	"github.com/trapped/jobs/internal/find"
	"github.com/trapped/jobs/internal/store"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
func main() {
	if e := run(); e != nil {
		slog.Error(e.Error())
		os.Exit(1)
	}
}
func flag(name, enabled, disabled string) (bool, error) {
	switch env(name, disabled) {
	case enabled:
		return true, nil
	case disabled:
		return false, nil
	default:
		return false, fmt.Errorf("%s must be %s or %s", name, enabled, disabled)
	}
}

func run() error {
	cfg := app.Config{
		Base: env("BASE_URL", "http://127.0.0.1:8000"), Dist: env("DIST_DIR", "dist"),
		MCPHost: os.Getenv("JOBS_MCP_HOST"), MCPKey: os.Getenv("JOBS_MCP_API_KEY"),
	}
	port := env("PORT", "8000")
	importOnly := false
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "catalog-import":
			if len(os.Args) != 2 || os.Getenv("JOBS_CATALOG_DIR") == "" {
				return errors.New("catalog-import requires JOBS_CATALOG_DIR and no arguments")
			}
			importOnly = true
		case "catalog-check":
			return find.CheckCatalog(os.Getenv("JOBS_CATALOG_DIR"), os.Stdout)
		case "schema":
			b, e := app.Schema()
			if e == nil {
				_, e = os.Stdout.Write(b)
			}
			return e
		case "health":
			host, e := cfg.Host()
			if e != nil {
				return e
			}
			req, e := http.NewRequest("GET", "http://127.0.0.1:"+port+"/healthz", nil)
			if e != nil {
				return e
			}
			req.Host = host
			res, e := (&http.Client{Timeout: 4 * time.Second}).Do(req)
			if e != nil {
				return e
			}
			defer res.Body.Close()
			if res.StatusCode != 200 {
				return errors.New("Jobs is not ready")
			}
			_, e = io.Copy(os.Stdout, res.Body)
			return e
		case "probe":
		default:
			return errors.New("usage: jobs [catalog-check|catalog-import|schema|health|probe]")
		}
	}
	crawl, e := flag("JOBS_CRAWL", "true", "false")
	if e != nil {
		return e
	}
	decisions, e := flag("DECISIONS", "on", "off")
	if e != nil {
		return e
	}
	client, e := ai.New(os.Getenv("BIFROST_URL"), os.Getenv("BIFROST_API_KEY"), os.Getenv("BIFROST_CA"), os.Getenv("JOBS_AI_MODEL"), decisions)
	if e != nil {
		return e
	}
	browser, e := app.NewBrowser(os.Getenv("JOBS_BROWSERLESS_URL"), os.Getenv("JOBS_BROWSERLESS_TOKEN"))
	if e != nil {
		return e
	}
	a := &app.App{Crawl: crawl, Find: find.New(os.Getenv("SEARXNG_URL")), AI: client, Browser: browser, Build: env("GIT_SHA", "local")}
	if browser != nil {
		a.Find.Feishu = browser.Feishu
		a.Find.HiBob = browser.HiBob
	}
	if len(os.Args) > 1 && !importOnly {
		return probe(a)
	}
	if err := find.ConfigureCatalog(os.Getenv("JOBS_CATALOG_DIR")); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if os.Getenv("DATABASE_URL") == "" {
		return errors.New("DATABASE_URL is required")
	}
	pc, e := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if e != nil {
		return errors.New("invalid database configuration")
	}
	pc.MaxConns = 10
	pc.ConnConfig.ConnectTimeout = 5 * time.Second
	db, e := pgxpool.NewWithConfig(ctx, pc)
	if e != nil {
		return errors.New("cannot create database pool")
	}
	defer db.Close()
	initCtx, stop := context.WithTimeout(ctx, 60*time.Second)
	defer stop()
	if e = store.Migrate(initCtx, db); e != nil {
		if errors.Is(e, store.ErrMigrationMismatch) {
			return fmt.Errorf("%w. Use a matching build or a dedicated empty database", e)
		}
		return fmt.Errorf("database unavailable or migration failed (%T)", e)
	}
	a.Pool = db
	if importOnly {
		if e = a.ImportCatalog(ctx); e != nil {
			return fmt.Errorf("catalog import failed (%T)", e)
		}
		fmt.Println("Catalog imported")
		return nil
	}
	if e = a.Start(context.Background()); e != nil {
		return fmt.Errorf("workflow startup failed (%T)", e)
	}
	defer a.Stop()
	h, e := a.Handler(cfg)
	if e != nil {
		return e
	}
	server := http.Server{Addr: env("BIND", "127.0.0.1") + ":" + port, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 25 * time.Second, WriteTimeout: 75 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	slog.Info("Jobs ready", "origin", cfg.Base, "build", a.Build)
	select {
	case <-ctx.Done():
		quit, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(quit)
	case err := <-done:
		return err
	}
}

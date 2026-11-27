package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/irgipaulius/cogs/apps/park5night/internal/api"
	"github.com/irgipaulius/cogs/apps/park5night/internal/bake"
	"github.com/irgipaulius/cogs/apps/park5night/internal/db"
	"github.com/irgipaulius/cogs/apps/park5night/internal/scraper"
	"github.com/irgipaulius/cogs/apps/park5night/internal/store"
	"github.com/irgipaulius/cogs/pkg/cockpit"
	"github.com/irgipaulius/cogs/pkg/config"
	"github.com/irgipaulius/cogs/pkg/cors"
	"github.com/irgipaulius/cogs/pkg/limiter"
	"github.com/irgipaulius/cogs/pkg/observe"
	"github.com/irgipaulius/cogs/pkg/r2"
	"github.com/irgipaulius/cogs/pkg/server"
	"github.com/irgipaulius/cogs/pkg/session"
	"github.com/irgipaulius/cogs/pkg/sqliteopen"
	_ "modernc.org/sqlite"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	if cmd == "version" {
		fmt.Println("park5night 0.1.0")
		return
	}
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	envFile := fs.String("env", ".env", "env file")
	source := fs.String("source", "", "legacy sqlite to import once")
	_ = fs.Parse(os.Args[2:])

	ctx := context.Background()
	switch cmd {
	case "serve":
		if err := serve(ctx, *envFile); err != nil {
			log.Fatal(err)
		}
	case "migrate":
		pools, err := open(ctx, *envFile)
		if err != nil {
			log.Fatal(err)
		}
		defer pools.Close()
		v, err := db.MigrateUp(ctx, pools.Writer)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("migration version:", v)
	case "import":
		if err := runImport(ctx, *envFile, *source); err != nil {
			log.Fatal(err)
		}
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: app serve|migrate|import|version [-env .env] [-source path]")
}

func open(_ context.Context, envFile string) (*sqliteopen.Pools, error) {
	cfg, err := config.Load(envFile)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0o750); err != nil && filepath.Dir(cfg.DBPath) != "." {
		return nil, err
	}
	return sqliteopen.Open(sqliteopen.Config{Path: cfg.DBPath, ReaderConns: 8})
}

func runImport(ctx context.Context, envFile, source string) error {
	pools, err := open(ctx, envFile)
	if err != nil {
		return err
	}
	defer pools.Close()
	if _, err := db.MigrateUp(ctx, pools.Writer); err != nil {
		return err
	}
	if source == "" {
		source = os.Getenv("COGS_SEED_SQLITE")
	}
	if source == "" {
		return fmt.Errorf("pass -source or COGS_SEED_SQLITE")
	}
	n, err := store.ImportLegacy(ctx, pools.Writer, source)
	if err != nil {
		return err
	}
	fmt.Println("imported rows:", n)
	return nil
}

func serve(ctx context.Context, envFile string) error {
	cfg, err := config.Load(envFile)
	if err != nil {
		return err
	}
	pools, err := open(ctx, envFile)
	if err != nil {
		return err
	}
	defer pools.Close()
	ver, err := db.MigrateUp(ctx, pools.Writer)
	if err != nil {
		return err
	}
	writer := &store.Store{DB: pools.Writer}
	need, err := store.NeedsImport(ctx, pools.Writer)
	if err != nil {
		return err
	}
	if need {
		src := os.Getenv("COGS_SEED_SQLITE")
		if src != "" {
			if _, err := os.Stat(src); err == nil {
				log.Printf("importing legacy sqlite %s", src)
				if _, err := store.ImportLegacy(ctx, pools.Writer, src); err != nil {
					log.Printf("import failed: %v", err)
				}
			}
		}
	}

	obs, err := observe.Setup(cfg)
	if err != nil {
		return err
	}
	defer obs.Close()
	if obs.Logger != nil {
		slog.SetDefault(obs.Logger)
	}

	var r2c *r2.Client
	if cfg.R2AccountID != "" && cfg.R2AccessKeyID != "" {
		r2c, err = r2.New(ctx, r2.Config{
			AccountID: cfg.R2AccountID, AccessKeyID: cfg.R2AccessKeyID,
			SecretAccessKey: cfg.R2SecretAccessKey, Bucket: cfg.R2Bucket,
		})
		if err != nil {
			r2c = nil
		}
	}

	httpAPI := &api.API{
		Store: &store.Store{DB: pools.Reader},
		Bake: func() {
			if err := bake.Export(context.Background(), pools.Reader, "data/tiles", r2c); err != nil {
				log.Printf("bake: %v", err)
			}
		},
	}
	publicDir := os.Getenv("COGS_PUBLIC_DIR")
	if publicDir == "" {
		publicDir = "public"
	}
	files := http.FileServer(http.Dir(publicDir))
	origins := []string{"http://127.0.0.1:18790", "http://localhost:18790", "https://park5night.hyperreader.eu"}
	if cfg.PublicPageOrigin != "" {
		origins = append(origins, cfg.PublicPageOrigin)
	}
	wd, _ := os.Getwd()
	mux := server.NewMux(server.Deps{
		Config:       cfg,
		DB:           pools.Reader,
		Session:      &session.Manager{Secret: []byte(cfg.SessionSecret), TurnstileSecret: cfg.TurnstileSecret},
		IPLimiter:    limiter.NewLRU(20_000, 30, 60),
		MigrationVer: ver,
		Observe:      obs,
		Cockpit:      cockpit.FromConfig(cfg, wd),
		RegisterRoutes: func(m *http.ServeMux) {
			httpAPI.Register(m)
			m.Handle("GET /", files)
		},
	})
	handler := cors.Middleware(origins)(mux)

	scrapeCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	(&scraper.Runner{Store: writer}).Start(scrapeCtx)

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		slog.Info("listening", "addr", cfg.ListenAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	<-sig
	shutdown, done := context.WithTimeout(context.Background(), 8*time.Second)
	defer done()
	return srv.Shutdown(shutdown)
}

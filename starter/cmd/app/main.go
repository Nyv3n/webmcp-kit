// Command appslug is the App Name server.
//
//	appslug serve           run the server (default in the container image)
//	appslug check-config    check the settings and the database without starting (exit 0 or 1)
//	appslug healthcheck     ask the running server for liveness; -ready asks for readiness
//	appslug backup <file>   write a consistent, integrity-checked copy of the database
//
// Settings come from the environment only (APP_*, secrets also as *_FILE); see docs/config.md of the kit.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Nyv3n/webmcp-kit/config"
	"github.com/Nyv3n/webmcp-kit/sqlitex"

	"appslug/internal/app"
	"appslug/internal/storage"
)

var version = "dev"

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var code int
	switch cmd {
	case "serve":
		code = serve()
	case "check-config":
		code = checkConfig()
	case "healthcheck":
		code = healthcheck(os.Args[2:])
	case "backup":
		code = backup(os.Args[2:])
	case "version":
		fmt.Println(version)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q; use serve, check-config, healthcheck [-ready], backup <file> or version\n", cmd)
		code = 2
	}
	os.Exit(code)
}

func load() (config.Kit, bool) {
	k, err := app.Load(os.LookupEnv, os.Environ())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return k, false
	}
	return k, true
}

func serve() int {
	k, ok := load()
	if !ok {
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := os.MkdirAll(k.DataDir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	a, err := app.Build(ctx, k, os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = a.DB.Close() }()
	srv := &http.Server{Addr: k.ListenAddr, Handler: a.Handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown) //nolint:contextcheck // the run context is already done
	}()
	fmt.Fprintf(os.Stderr, "%s %s listening on %s (public URL %s)\n", app.Name, version, k.ListenAddr, k.PublicURL)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func checkConfig() int {
	var k config.Kit
	return config.RunCheck(os.Stdout, func() error {
		var err error
		k, err = app.Load(os.LookupEnv, os.Environ())
		if err == nil {
			config.WriteSettings(os.Stdout, k.Effective())
		}
		return err
	}, func() error {
		if k.DataDir == "" {
			return nil
		}
		state, err := storage.Check(context.Background(), k.DataDir)
		if err != nil {
			return fmt.Errorf("database: %w", err)
		}
		switch state {
		case sqlitex.StateForeign:
			return fmt.Errorf("database: %s/%s belongs to another app; use an empty data directory", k.DataDir, storage.File)
		case sqlitex.StateNewer:
			return fmt.Errorf("database: %s/%s was written by a newer version; run that version or restore a backup", k.DataDir, storage.File)
		}
		return nil
	})
}

// healthcheck asks the server on this machine (the image's HEALTHCHECK, the setup script's wait).
func healthcheck(args []string) int {
	fs := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	ready := fs.Bool("ready", false, "check readiness (database reachable) instead of liveness")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	addr := os.Getenv(app.EnvPrefix + "LISTEN_ADDR")
	if addr == "" {
		addr = "0.0.0.0:8080"
	}
	_, p, err := net.SplitHostPort(addr)
	port, perr := strconv.ParseUint(p, 10, 16)
	if err != nil || perr != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: %sLISTEN_ADDR=%q is not <host>:<port>\n", app.EnvPrefix, addr)
		return 1
	}
	path := "/api/v1/healthz"
	if *ready {
		path = "/api/v1/readyz"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// Loopback only; the port is an integer parsed from this process's own LISTEN_ADDR.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+strconv.FormatUint(port, 10)+path, nil) // #nosec G704
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	resp, err := http.DefaultClient.Do(req) // #nosec G704 -- see above
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "healthcheck: %s answered %d\n", path, resp.StatusCode)
		return 1
	}
	return 0
}

func backup(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: backup <file> (the file must not exist)")
		return 2
	}
	k, ok := load()
	if !ok {
		return 1
	}
	ctx := context.Background()
	db, err := storage.Open(ctx, k.DataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "backup:", err)
		return 1
	}
	defer func() { _ = db.Close() }()
	if err := sqlitex.Backup(ctx, db, args[0]); err != nil {
		fmt.Fprintln(os.Stderr, "backup:", err)
		return 1
	}
	fmt.Fprintln(os.Stderr, "backup written to", args[0])
	return 0
}

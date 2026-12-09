package cmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"

	"github.com/soerenschneider/barnacle/internal/config"
	"github.com/soerenschneider/barnacle/internal/web"
)

const (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 5 * time.Minute // moving a file across filesystems copies it
	idleTimeout       = 2 * time.Minute
	shutdownTimeout   = 10 * time.Second
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Serve a web UI to review the audit log and correct mistakes",
	Long: `Serve a web UI to review the audit log and correct barnacle's mistakes.

Moved and trashed files can be corrected, e.g. a show that was sorted as a movie, using the same naming rules as a
run, or returned to the loot dir so the next run sorts them again. Every correction is recorded in a new audit file.

The UI has no authentication. It listens on localhost by default; put it behind a reverse proxy that authenticates
users before listening on other addresses.

Behind a reverse proxy, --base-path serves the UI under a sub path such as /barnacle; it does not matter whether the
proxy strips the prefix. Pass the public host name of the UI with --allowed-host (including the port if it is not
the default one), so requests are accepted whether or not the proxy rewrites the Host header.

All flags can also be set in the "serve" section of the config file; flags that are given take precedence.
GET /healthz reports whether the UI can read the audit log, e.g. for container health checks. A JSON API is
described by the OpenAPI document at /api/openapi.yaml.`,
	RunE: Serve,
}

var (
	listenAddr    string
	serveReadOnly bool
	basePath      string
	allowedHosts  []string
)

func Serve(cmd *cobra.Command, _ []string) error {
	c, err := config.LoadConfig(configPath)
	if err != nil {
		return fmt.Errorf("error loading config: %w", err)
	}
	zerolog.SetGlobalLevel(logLevel(c))
	logConfig(c)
	if err = c.Validate(); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}

	sc := serveConfig(cmd, c.Serve)
	if err = sc.ValidateListen(); err != nil {
		return err
	}
	host, _, _ := net.SplitHostPort(sc.Listen)
	loopback := web.IsLoopbackHost(host)
	if !loopback {
		log.Warn().Str("listen", sc.Listen).Msg("The web UI has no authentication and is reachable from other hosts")
	}

	readOnly := sc.ReadOnly || c.DryRun
	log.Info().
		Str("listen", sc.Listen).
		Str("base-path", sc.BasePath).
		Strs("allowed-hosts", sc.AllowedHosts).
		Bool("read-only", readOnly).
		Msg("Using serve config")
	srv, err := web.New(c, web.Options{
		ReadOnly:     readOnly,
		LoopbackOnly: loopback,
		AllowedHosts: sc.AllowedHosts,
		BasePath:     sc.BasePath,
	})
	if err != nil {
		return err
	}

	httpServer := &http.Server{
		Addr:              sc.Listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Info().Str("url", "http://"+sc.Listen+srv.BasePath()+"/").Bool("read-only", readOnly).Msg("Serving web UI")
		errCh <- httpServer.ListenAndServe()
	}()

	select {
	case err = <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	log.Info().Msg("Shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	return httpServer.Shutdown(shutdownCtx)
}

// serveConfig returns the serve section of the config, overridden by the flags given on the command line.
func serveConfig(cmd *cobra.Command, sc config.ServeConfig) config.ServeConfig {
	flags := cmd.Flags()
	if flags.Changed("listen") {
		sc.Listen = listenAddr
	}
	if flags.Changed("base-path") {
		sc.BasePath = basePath
	}
	if flags.Changed("allowed-host") {
		sc.AllowedHosts = allowedHosts
	}
	if flags.Changed("read-only") {
		sc.ReadOnly = serveReadOnly
	}
	return sc
}

func init() {
	serveCmd.Flags().StringVarP(&listenAddr, "listen", "l", config.DefaultServeListen, "Address to listen on")
	serveCmd.Flags().BoolVar(&serveReadOnly, "read-only", false, "Only browse the audit log, disable corrections")
	serveCmd.Flags().StringVar(&basePath, "base-path", "", "Path prefix to serve the UI under, e.g. /barnacle")
	serveCmd.Flags().StringSliceVar(&allowedHosts, "allowed-host", nil,
		"Public host name of the UI behind a reverse proxy, e.g. media.example.com (repeatable)")
	rootCmd.AddCommand(serveCmd)
}

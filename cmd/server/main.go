package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Arnel-rah/camwatch/internal/central"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("camwatch-server", flag.ContinueOnError)
	flags.SetOutput(stderr)
	listenAddr := flags.String("listen", "127.0.0.1:8443", "HTTPS listen address")
	certPath := flags.String("tls-cert", "", "TLS certificate file")
	keyPath := flags.String("tls-key", "", "TLS private key file")
	agentsPath := flags.String("agents", "agents.yaml", "agent token environment-variable configuration")
	dataDir := flags.String("data", "data/reports", "directory for persisted site reports")
	adminTokenEnv := flags.String("admin-token-env", "CAMWATCH_ADMIN_TOKEN", "environment variable containing the report reader token")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "unexpected positional arguments")
		return 2
	}
	if *certPath == "" || *keyPath == "" {
		fmt.Fprintln(stderr, "-tls-cert and -tls-key are required")
		return 2
	}

	agents, err := central.LoadAgents(*agentsPath)
	if err != nil {
		fmt.Fprintf(stderr, "load agents: %v\n", err)
		return 2
	}
	adminToken := os.Getenv(*adminTokenEnv)
	api, err := central.NewServer(agents, adminToken, *dataDir)
	if err != nil {
		fmt.Fprintf(stderr, "configure API: %v\n", err)
		return 2
	}
	certificate, err := tls.LoadX509KeyPair(*certPath, *keyPath)
	if err != nil {
		fmt.Fprintf(stderr, "load TLS certificate: %v\n", err)
		return 2
	}
	listener, err := net.Listen("tcp", *listenAddr)
	if err != nil {
		fmt.Fprintf(stderr, "listen on %q: %v\n", *listenAddr, err)
		return 2
	}

	server := &http.Server{
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		TLSConfig: &tls.Config{
			MinVersion:   tls.VersionTLS12,
			Certificates: []tls.Certificate{certificate},
		},
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.ServeTLS(listener, "", "")
	}()
	fmt.Fprintf(stdout, "Camwatch report API listening on https://%s\n", listener.Addr())

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			fmt.Fprintf(stderr, "shutdown API: %v\n", err)
			return 1
		}
		return 0
	case err := <-serverErrors:
		if err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(stderr, "serve API: %v\n", err)
			return 1
		}
		return 0
	}
}

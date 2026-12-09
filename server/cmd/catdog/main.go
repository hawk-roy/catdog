package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/hawk-roy/catdog/server/internal/auth"
	"github.com/hawk-roy/catdog/server/internal/geocode"
	"github.com/hawk-roy/catdog/server/internal/httpapi"
	"github.com/hawk-roy/catdog/server/internal/pets"
	"github.com/hawk-roy/catdog/server/internal/postgres"
	"github.com/hawk-roy/catdog/server/internal/tracker"
	"github.com/hawk-roy/catdog/server/internal/wechat"
)

const tencentMapKeyEnv = "CATDOG_TENCENT_MAP_KEY"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := runCommand(ctx, logger, os.Args[1:]); err != nil {
		logger.Error("CATDOG stopped", "error", err.Error())
		os.Exit(1)
	}
}

func runCommand(ctx context.Context, logger *slog.Logger, args []string) error {
	if len(args) == 0 {
		return run(ctx, logger)
	}
	if args[0] == "seed-device" {
		return seedDevice(ctx, args[1:])
	}
	if len(args) == 1 && args[0] == "check-map-key" {
		return checkMapKey(ctx, logger)
	}
	return errors.New("unknown CATDOG command")
}

func checkMapKey(ctx context.Context, logger *slog.Logger) error {
	lookup := geocode.NewTencent(os.Getenv(tencentMapKeyEnv))
	if lookup == nil {
		return fmt.Errorf("%s is not set in this terminal", tencentMapKeyEnv)
	}
	// Check a public landmark instead of sending a saved fence location.
	if _, err := lookup(ctx, 39.908722, 116.397499); err != nil {
		return fmt.Errorf("Tencent WebService Key check: %w", err)
	}
	logger.Info("Tencent WebService Key check passed")
	return nil
}

func run(ctx context.Context, logger *slog.Logger) error {
	databaseURL := os.Getenv("CATDOG_DATABASE_URL")
	appID := strings.TrimSpace(os.Getenv("CATDOG_WECHAT_APP_ID"))
	appSecret := os.Getenv("CATDOG_WECHAT_APP_SECRET")
	if databaseURL == "" || appID == "" || appSecret == "" {
		return errors.New("CATDOG_DATABASE_URL, CATDOG_WECHAT_APP_ID and CATDOG_WECHAT_APP_SECRET are required")
	}
	agreementVersion := envOr("CATDOG_AGREEMENT_VERSION", "v1")
	privacyVersion := envOr("CATDOG_PRIVACY_VERSION", "v1")
	listenAddr := envOr("CATDOG_LISTEN_ADDR", "127.0.0.1:8080")
	simToken := strings.TrimSpace(os.Getenv("CATDOG_SIM_TOKEN"))
	if simToken != "" && len(simToken) < 16 {
		return errors.New("CATDOG_SIM_TOKEN must be at least 16 characters")
	}

	startup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	store, err := postgres.Open(startup, databaseURL)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %T", err)
	}
	defer store.Close()
	if err := store.Migrate(startup); err != nil {
		return fmt.Errorf("migrate PostgreSQL schema: %T", err)
	}
	cancel()

	service := auth.New(store, wechat.New(appID, appSecret), appID, agreementVersion, privacyVersion)
	lookup := geocode.NewTencent(os.Getenv(tencentMapKeyEnv))
	petService := pets.New(store)
	if lookup != nil {
		petService = pets.NewWithGeofenceAddressResolver(store, func(ctx context.Context, latitude, longitude float64) (string, error) {
			address, err := lookup(ctx, latitude, longitude)
			if err != nil && !errors.Is(err, context.Canceled) {
				logger.Warn("geofence address lookup failed", "reason", err.Error())
			}
			return address, err
		})
	}
	trackerService := tracker.NewWithSharedAddressResolver(store, lookup)
	defer trackerService.Close()
	server := &http.Server{
		Addr:              listenAddr,
		Handler:           httpapi.NewWithTrackers(service, petService, trackerService, simToken, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      25 * time.Second,
		IdleTimeout:       time.Minute,
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	if simToken != "" && !listener.Addr().(*net.TCPAddr).IP.IsLoopback() {
		listener.Close()
		return errors.New("CATDOG_SIM_TOKEN requires a loopback listen address")
	}
	logger.Info("CATDOG listening", "address", listener.Addr().String(), "geofenceAddressLookup", lookup != nil)
	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.Serve(listener)
	}()
	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		trackerService.Close()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

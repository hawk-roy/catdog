package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/hawk-roy/catdog/server/internal/postgres"
)

func seedDevice(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("seed-device", flag.ContinueOnError)
	serial := flags.String("serial", "", "display serial of the test device")
	model := flags.String("model", "demo", "model of the test device")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return errors.New("invalid seed-device arguments")
	}
	*serial, *model = strings.TrimSpace(*serial), strings.TrimSpace(*model)
	if flags.NArg() != 0 || !validDeviceLabel(*serial) || !validDeviceLabel(*model) {
		return errors.New("seed-device requires --serial and a valid model")
	}
	databaseURL := os.Getenv("CATDOG_DATABASE_URL")
	if databaseURL == "" {
		return errors.New("CATDOG_DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	store, err := postgres.Open(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %T", err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate PostgreSQL schema: %T", err)
	}
	device, err := store.SeedDevice(ctx, *serial, *model)
	if errors.Is(err, postgres.ErrDeviceSerialExists) {
		return err
	}
	if err != nil {
		return fmt.Errorf("seed device: %T", err)
	}
	return json.NewEncoder(os.Stdout).Encode(device)
}

func validDeviceLabel(label string) bool {
	return label != "" && utf8.RuneCountInString(label) <= 64 && !strings.ContainsFunc(label, unicode.IsControl)
}

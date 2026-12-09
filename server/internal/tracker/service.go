package tracker

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"sync"
	"time"
)

var (
	ErrNotFound       = errors.New("tracker was not found")
	ErrInvalid        = errors.New("invalid tracker request")
	ErrOffline        = errors.New("tracker is offline")
	ErrUpdateRequired = errors.New("tracker mode protocol needs an update")
	ErrBusy           = errors.New("tracker already has a command in progress")
	ErrRejected       = errors.New("tracker rejected the command")
	ErrTimeout        = errors.New("tracker command timed out")
)

const commandTimeout = 5 * time.Second

const (
	ModeProtocolV1 = 1
	ModeProtocolV2 = 2
)

type Report struct {
	Latitude   float64
	Longitude  float64
	RecordedAt time.Time
	BatteryPct *int
	SignalBars *int
	Mode       string
}

type Store interface {
	ResolveTracker(ctx context.Context, identifier string) (string, error)
	OwnsTracker(ctx context.Context, userID, deviceID string) (bool, error)
	ReadTrackerReport(ctx context.Context, userID, deviceID string) (*Report, error)
	SaveTrackerReport(ctx context.Context, deviceID string, report Report) error
	ReadTrackHistory(ctx context.Context, userID, petID string, start, end time.Time, limit int) ([]TrackPoint, error)
	CreateLocationShare(ctx context.Context, userID, petID string, digest [sha256.Size]byte, expiresAt time.Time) error
	ReadLocationShare(ctx context.Context, digest [sha256.Size]byte) (SharedLocationReport, error)
}

type Position struct {
	Latitude   float64   `json:"latitude"`
	Longitude  float64   `json:"longitude"`
	Address    *string   `json:"address"`
	RecordedAt time.Time `json:"recordedAt"`
}

type Telemetry struct {
	BatteryPct   *int      `json:"batteryPct"`
	SignalBars   *int      `json:"signalBars"`
	Position     *Position `json:"position"`
	Status       string    `json:"status"`
	Mode         *string   `json:"mode"`
	ModeProtocol int       `json:"modeProtocol"`
}

type CommandRequest struct {
	Action string `json:"action"`
	Mode   string `json:"mode,omitempty"`
}

type command struct {
	Type      string `json:"type"`
	CommandID string `json:"commandId"`
	CommandRequest
}

type pendingCommand struct {
	command
	ctx    context.Context
	result chan error
}

type device struct {
	send         func(command, time.Time) error
	close        func()
	modeProtocol int
	pending      *pendingCommand
}

type Service struct {
	store           Store
	sharedAddresses *sharedAddressCache
	mu              sync.Mutex
	devices         map[string]*device
	shutdown        map[string]bool
	closed          bool
}

func New(store Store) *Service {
	return NewWithSharedAddressResolver(store, nil)
}

func NewWithSharedAddressResolver(store Store, resolver func(context.Context, float64, float64) (string, error)) *Service {
	service := &Service{store: store, devices: make(map[string]*device), shutdown: make(map[string]bool)}
	if resolver != nil {
		service.sharedAddresses = &sharedAddressCache{resolve: resolver, entries: make(map[string]*sharedAddress)}
	}
	return service
}

func (s *Service) ResolveTracker(ctx context.Context, identifier string) (string, error) {
	return s.store.ResolveTracker(ctx, identifier)
}

func (s *Service) ReadTelemetry(ctx context.Context, userID, deviceID string) (Telemetry, error) {
	report, err := s.store.ReadTrackerReport(ctx, userID, deviceID)
	if err != nil {
		return Telemetry{}, err
	}
	return s.telemetryFromReport(deviceID, report), nil
}

func (s *Service) telemetryFromReport(deviceID string, report *Report) Telemetry {
	s.mu.Lock()
	result := Telemetry{Status: "offline"}
	if s.shutdown[deviceID] {
		result.Status = "shutdown"
	} else if d := s.devices[deviceID]; d != nil {
		result.Status = "online"
		result.ModeProtocol = d.modeProtocol
	}
	s.mu.Unlock()
	if report != nil {
		lat, lng := toGCJ02(report.Latitude, report.Longitude)
		result.Position = &Position{Latitude: lat, Longitude: lng, RecordedAt: report.RecordedAt}
		result.BatteryPct = report.BatteryPct
		result.SignalBars = report.SignalBars
		if result.ModeProtocol != ModeProtocolV1 {
			result.Mode = &report.Mode
		}
	}
	return result
}

func (s *Service) SendCommand(ctx context.Context, userID, deviceID string, request CommandRequest) (string, error) {
	if !validCommand(request) {
		return "", ErrInvalid
	}
	owned, err := s.store.OwnsTracker(ctx, userID, deviceID)
	if err != nil {
		return "", err
	}
	if !owned {
		return "", ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	pending := &pendingCommand{
		command: command{Type: "command", CommandID: "cmd_" + rand.Text(), CommandRequest: request},
		ctx:     ctx,
		result:  make(chan error, 1),
	}
	d, err := s.reserveCommand(ctx, deviceID, pending)
	if err != nil {
		return "", err
	}
	defer s.clearPending(d, pending)
	deadline, _ := ctx.Deadline()
	if err := d.send(pending.command, deadline); err != nil {
		s.detach(deviceID, d)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", ErrTimeout
		}
		return "", ErrOffline
	}
	select {
	case err = <-pending.result:
	case <-ctx.Done():
		// An acknowledgement received before the deadline still counts if the caller wakes after it.
		select {
		case err = <-pending.result:
		default:
			err = ErrTimeout
		}
	}
	if err != nil {
		return "", err
	}
	return pending.CommandID, nil
}

func validCommand(request CommandRequest) bool {
	switch request.Action {
	case "sound", "shutdown":
		return request.Mode == ""
	case "set-mode":
		return validMode(request.Mode)
	default:
		return false
	}
}

func validMode(mode string) bool {
	switch mode {
	case "power-saving", "normal", "search", "emergency":
		return true
	default:
		return false
	}
}

func (s *Service) reserveCommand(ctx context.Context, deviceID string, pending *pendingCommand) (*device, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.devices[deviceID]
	if d == nil || s.shutdown[deviceID] {
		return nil, ErrOffline
	}
	if pending.Action == "set-mode" && d.modeProtocol != ModeProtocolV2 {
		return nil, ErrUpdateRequired
	}
	if d.pending != nil {
		return nil, ErrBusy
	}
	if ctx.Err() != nil {
		return nil, ErrTimeout
	}
	d.pending = pending
	return d, nil
}

func (s *Service) clearPending(d *device, pending *pendingCommand) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d.pending == pending {
		d.pending = nil
	}
}

func (s *Service) acknowledge(deviceID string, d *device, id string, ok bool) (shutdown bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending := d.pending
	if s.devices[deviceID] != d || pending == nil || pending.CommandID != id || pending.ctx.Err() != nil {
		return false
	}
	d.pending = nil
	if !ok {
		pending.result <- ErrRejected
		return false
	}
	if pending.Action == "shutdown" {
		s.shutdown[deviceID] = true
		delete(s.devices, deviceID)
		shutdown = true
	}
	pending.result <- nil
	return shutdown
}

func (s *Service) attach(deviceID string, d *device) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.devices[deviceID] != nil {
		return false
	}
	delete(s.shutdown, deviceID)
	s.devices[deviceID] = d
	return true
}

func (s *Service) detach(deviceID string, d *device) {
	s.mu.Lock()
	if s.devices[deviceID] == d {
		delete(s.devices, deviceID)
		if d.pending != nil {
			d.pending.result <- ErrOffline
			d.pending = nil
		}
	}
	s.mu.Unlock()
	d.close()
}

func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	devices := s.devices
	s.devices = nil
	for _, d := range devices {
		if d.pending != nil {
			d.pending.result <- ErrOffline
			d.pending = nil
		}
	}
	s.mu.Unlock()
	for _, d := range devices {
		d.close()
	}
}

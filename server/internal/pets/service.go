package pets

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/hawk-roy/catdog/server/internal/avatar"
)

var (
	ErrInvalidRequest      = errors.New("invalid pet request")
	ErrNotFound            = errors.New("device not found")
	ErrPetNotFound         = errors.New("pet not found")
	ErrAvatarNotFound      = errors.New("pet avatar not found")
	ErrPetStillBound       = errors.New("pet still has a bound device")
	ErrDeviceAlreadyBound  = errors.New("device already bound")
	ErrIdempotencyConflict = errors.New("idempotency key already used for a different request")
)

type Device struct {
	DeviceID     string `json:"deviceId"`
	DeviceSerial string `json:"deviceSerial"`
}

type Binding struct {
	BindingID string `json:"bindingId"`
	Device
	ValidFrom time.Time `json:"validFrom"`
}

type Pet struct {
	PetID     string   `json:"petId"`
	Name      string   `json:"name"`
	AvatarURL *string  `json:"avatarUrl"`
	Binding   *Binding `json:"binding"`
}

type DeviceSummary struct {
	DeviceID         string     `json:"deviceId"`
	ConnectionStatus string     `json:"connectionStatus"`
	BatteryPct       *int       `json:"batteryPct"`
	SignalLevel      *int       `json:"signalLevel"`
	LastSeenAt       *time.Time `json:"lastSeenAt"`
}

type HomePet struct {
	Pet
	Device *DeviceSummary `json:"device"`
}

type ClaimRequest struct {
	DeviceCode string `json:"deviceCode"`
}

type CreateRequest struct {
	Name         string        `json:"name"`
	AvatarURL    *string       `json:"avatarUrl"`
	Binding      *ClaimRequest `json:"binding"`
	AvatarUpload []byte        `json:"-"`
}

type Create struct {
	PetID          string
	Name           string
	AvatarURL      *string
	Avatar         *avatar.Image
	BindingID      string
	DeviceCodeHash *[sha256.Size]byte
	IdempotencyKey string
	RequestHash    [sha256.Size]byte
}

type Store interface {
	CheckDeviceClaim(ctx context.Context, userID string, codeHash [sha256.Size]byte) (Device, error)
	CreatePet(ctx context.Context, userID string, data Create) (Pet, error)
	ListPets(ctx context.Context, userID string) ([]HomePet, error)
	PetAvatar(ctx context.Context, userID, petID string) (avatar.Image, error)
	BindDevice(ctx context.Context, userID, petID, bindingID string, codeHash [sha256.Size]byte) (Binding, error)
	UnbindDevice(ctx context.Context, userID, petID string) error
	HideFromHome(ctx context.Context, userID, petID string) error
	ReadGeofence(ctx context.Context, userID, petID string) (*Geofence, error)
	SaveGeofence(ctx context.Context, userID, petID string, fence Geofence) (Geofence, error)
	SetGeofenceAddress(ctx context.Context, userID, petID string, latitude, longitude float64, address string) (bool, error)
	DeleteGeofence(ctx context.Context, userID, petID string) error
}

type Service struct {
	store                  Store
	resolveGeofenceAddress func(context.Context, float64, float64) (string, error)
}

func New(store Store) *Service {
	return NewWithGeofenceAddressResolver(store, nil)
}

func NewWithGeofenceAddressResolver(store Store, resolver func(context.Context, float64, float64) (string, error)) *Service {
	return &Service{store: store, resolveGeofenceAddress: resolver}
}

func (s *Service) CheckDeviceClaim(ctx context.Context, userID string, request ClaimRequest) (Device, error) {
	code, err := normalizeDeviceCode(request.DeviceCode)
	if err != nil {
		return Device{}, err
	}
	return s.store.CheckDeviceClaim(ctx, userID, sha256.Sum256([]byte(code)))
}

func (s *Service) BindDevice(ctx context.Context, userID, petID string, request ClaimRequest) (Binding, error) {
	code, err := normalizeDeviceCode(request.DeviceCode)
	if err != nil {
		return Binding{}, err
	}
	return s.store.BindDevice(ctx, userID, petID, "b_"+rand.Text(), sha256.Sum256([]byte(code)))
}

func (s *Service) UnbindDevice(ctx context.Context, userID, petID string) error {
	return s.store.UnbindDevice(ctx, userID, petID)
}

func (s *Service) HideFromHome(ctx context.Context, userID, petID string) error {
	return s.store.HideFromHome(ctx, userID, petID)
}

func (s *Service) CreatePet(ctx context.Context, userID, key string, request CreateRequest) (Pet, error) {
	request.Name = strings.TrimSpace(request.Name)
	if request.Name == "" || utf8.RuneCountInString(request.Name) > 50 || strings.ContainsFunc(request.Name, unicode.IsControl) {
		return Pet{}, ErrInvalidRequest
	}
	if request.AvatarURL != nil {
		if request.AvatarUpload != nil {
			return Pet{}, avatar.ErrInvalid
		}
		avatar := strings.TrimSpace(*request.AvatarURL)
		if !validAvatarURL(avatar) {
			return Pet{}, ErrInvalidRequest
		}
		request.AvatarURL = &avatar
	}
	if len(key) > 128 || strings.ContainsFunc(key, func(r rune) bool { return r < 0x21 || r > 0x7e }) {
		return Pet{}, ErrInvalidRequest
	}

	data := Create{PetID: "p_" + rand.Text(), Name: request.Name, AvatarURL: request.AvatarURL, IdempotencyKey: key}
	if request.Binding != nil {
		code, err := normalizeDeviceCode(request.Binding.DeviceCode)
		if err != nil {
			return Pet{}, err
		}
		request.Binding = &ClaimRequest{DeviceCode: code}
		digest := sha256.Sum256([]byte(code))
		data.DeviceCodeHash = &digest
		data.BindingID = "b_" + rand.Text()
	}
	if request.AvatarUpload != nil {
		photo, err := avatar.Prepare(request.AvatarUpload)
		if err != nil {
			return Pet{}, err
		}
		avatarURL := "/v1/pets/" + data.PetID + "/avatar"
		data.Avatar = &photo
		data.AvatarURL = &avatarURL
	}
	if key != "" {
		requestBody, err := json.Marshal(request)
		if err != nil {
			return Pet{}, err
		}
		if request.AvatarUpload != nil {
			avatarHash := sha256.Sum256(request.AvatarUpload)
			requestBody = append(requestBody, 0)
			requestBody = append(requestBody, avatarHash[:]...)
		}
		data.RequestHash = sha256.Sum256(requestBody)
	}
	return s.store.CreatePet(ctx, userID, data)
}

func (s *Service) ListPets(ctx context.Context, userID string) ([]HomePet, error) {
	return s.store.ListPets(ctx, userID)
}

func (s *Service) PetAvatar(ctx context.Context, userID, petID string) (avatar.Image, error) {
	return s.store.PetAvatar(ctx, userID, petID)
}

func normalizeDeviceCode(code string) (string, error) {
	code = strings.TrimSpace(code)
	if code == "" || len(code) > 256 || strings.ContainsFunc(code, func(r rune) bool { return r < 0x21 || r > 0x7e }) {
		return "", ErrInvalidRequest
	}
	return code, nil
}

func validAvatarURL(value string) bool {
	if value == "/static/pets/cat.png" || value == "/static/pets/dog.png" {
		return true
	}
	if len(value) > 2048 || strings.ContainsFunc(value, unicode.IsControl) {
		return false
	}
	parsed, err := url.Parse(value)
	return err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" && parsed.User == nil && parsed.Fragment == ""
}

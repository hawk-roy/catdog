package tracker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	maxDeviceMessage = 4096
	deviceIdle       = 90 * time.Second
	storeTimeout     = 5 * time.Second
)

type deviceMessage struct {
	Type             string    `json:"type"`
	CoordinateSystem string    `json:"coordinateSystem"`
	Latitude         *float64  `json:"latitude"`
	Longitude        *float64  `json:"longitude"`
	RecordedAt       time.Time `json:"recordedAt"`
	BatteryPct       *int      `json:"batteryPct"`
	SignalBars       *int      `json:"signalBars"`
	Mode             string    `json:"mode"`
	CommandID        string    `json:"commandId"`
	OK               *bool     `json:"ok"`
	Error            string    `json:"error"`
}

// ServeDevice takes ownership of a socket after HTTP authentication and registration checks.
func (s *Service) ServeDevice(ctx context.Context, deviceID string, socket *websocket.Conn, modeProtocol int) error {
	var writeMu sync.Mutex
	d := &device{
		send: func(cmd command, deadline time.Time) error {
			writeMu.Lock()
			defer writeMu.Unlock()
			if err := socket.SetWriteDeadline(deadline); err != nil {
				return err
			}
			return socket.WriteJSON(cmd)
		},
		close:        func() { _ = socket.Close() },
		modeProtocol: modeProtocol,
	}
	if !s.attach(deviceID, d) {
		closeSocket(socket, websocket.ClosePolicyViolation, "Device already connected or server stopping")
		d.close()
		return nil
	}
	defer s.detach(deviceID, d)
	socket.SetReadLimit(maxDeviceMessage)
	if err := socket.SetReadDeadline(time.Now().Add(deviceIdle)); err != nil {
		return err
	}
	pong := socket.PingHandler()
	socket.SetPingHandler(func(data string) error {
		if err := socket.SetReadDeadline(time.Now().Add(deviceIdle)); err != nil {
			return err
		}
		return pong(data)
	})
	socket.SetPongHandler(func(string) error {
		return socket.SetReadDeadline(time.Now().Add(deviceIdle))
	})
	for {
		messageType, payload, err := socket.ReadMessage()
		if err != nil {
			// The peer can close normally, lose its connection, or disappear until the idle deadline.
			return nil
		}
		message, ok := decodeDeviceMessage(messageType, payload)
		if !ok {
			closeSocket(socket, websocket.CloseInvalidFramePayloadData, "Invalid device message")
			return nil
		}
		switch message.Type {
		case "report":
			report, ok := message.report(time.Now())
			if !ok {
				closeSocket(socket, websocket.CloseInvalidFramePayloadData, "Invalid tracker report")
				return nil
			}
			saveCtx, cancel := context.WithTimeout(ctx, storeTimeout)
			err := s.store.SaveTrackerReport(saveCtx, deviceID, report)
			cancel()
			if err != nil {
				if errors.Is(err, ErrNotFound) {
					closeSocket(socket, websocket.ClosePolicyViolation, "Device unavailable")
					return nil
				}
				closeSocket(socket, websocket.CloseInternalServerErr, "Report could not be saved")
				return err
			}
		case "ack":
			if message.CommandID == "" || message.OK == nil {
				closeSocket(socket, websocket.CloseInvalidFramePayloadData, "Invalid command acknowledgement")
				return nil
			}
			if s.acknowledge(deviceID, d, message.CommandID, *message.OK) {
				closeSocket(socket, websocket.CloseNormalClosure, "Device shut down")
				return nil
			}
		default:
			closeSocket(socket, websocket.CloseInvalidFramePayloadData, "Unrecognized message type")
			return nil
		}
		if err := socket.SetReadDeadline(time.Now().Add(deviceIdle)); err != nil {
			return err
		}
	}
}

func closeSocket(socket *websocket.Conn, code int, message string) {
	_ = socket.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, message), time.Now().Add(time.Second))
}

func decodeDeviceMessage(messageType int, payload []byte) (deviceMessage, bool) {
	var message deviceMessage
	if messageType != websocket.TextMessage {
		return message, false
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	ok := decoder.Decode(&message) == nil && decoder.Decode(new(json.RawMessage)) == io.EOF
	return message, ok
}

func (m deviceMessage) report(now time.Time) (Report, bool) {
	if m.CoordinateSystem != "WGS84" || m.Latitude == nil || m.Longitude == nil ||
		*m.Latitude < -90 || *m.Latitude > 90 || *m.Longitude < -180 || *m.Longitude > 180 ||
		m.RecordedAt.IsZero() || m.RecordedAt.After(now.Add(time.Minute)) ||
		!validMeasurement(m.BatteryPct, 100) || !validMeasurement(m.SignalBars, 4) || !validMode(m.Mode) {
		return Report{}, false
	}
	return Report{
		Latitude: *m.Latitude, Longitude: *m.Longitude, RecordedAt: m.RecordedAt.UTC(),
		BatteryPct: m.BatteryPct, SignalBars: m.SignalBars, Mode: m.Mode,
	}, true
}

func validMeasurement(value *int, max int) bool {
	return value == nil || (*value >= 0 && *value <= max)
}

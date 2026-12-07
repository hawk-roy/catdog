package tracker

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"
)

func TestReadTrackHistoryDayAndLimit(t *testing.T) {
	ctx := context.Background()
	points := make([]TrackPoint, maxDailyTrackPoints+1)
	points[0] = TrackPoint{Latitude: 39.908823, Longitude: 116.397470, RecordedAt: time.Date(2026, 12, 5, 0, 0, 0, 0, trackDayZone)}
	store := &historyTestStore{points: points}
	service := New(store)
	result, err := service.ReadTrackHistory(ctx, "alice", "pet", "2026-12-05")
	if err != nil || result.Date != "2026-12-05" || !result.Truncated || len(result.Points) != maxDailyTrackPoints {
		t.Fatalf("unexpected track history result: date=%s points=%d truncated=%t error=%v", result.Date, len(result.Points), result.Truncated, err)
	}
	wantStart := time.Date(2026, 12, 4, 16, 0, 0, 0, time.UTC)
	if store.start != wantStart || store.end != wantStart.Add(24*time.Hour) || store.limit != maxDailyTrackPoints+1 {
		t.Fatalf("history lookup used %v to %v, limit %d", store.start, store.end, store.limit)
	}
	point := result.Points[0]
	if point.RecordedAt != wantStart || math.Abs(point.Latitude-39.910226) > 0.000002 || math.Abs(point.Longitude-116.403714) > 0.000002 {
		t.Fatalf("expected UTC and GCJ-02 track point, got %+v", point)
	}
	for _, date := range []string{"", "2026-2-01", "2026-12-5", "2026-02-29", "0000-01-01", "2026-12-05T00:00:00Z"} {
		if _, err := service.ReadTrackHistory(ctx, "alice", "pet", date); !errors.Is(err, ErrInvalid) {
			t.Errorf("date %q returned error %v", date, err)
		}
	}
}

type historyTestStore struct {
	Store
	points     []TrackPoint
	start, end time.Time
	limit      int
}

func (s *historyTestStore) ReadTrackHistory(_ context.Context, _, _ string, start, end time.Time, limit int) ([]TrackPoint, error) {
	s.start, s.end, s.limit = start, end, limit
	return s.points, nil
}

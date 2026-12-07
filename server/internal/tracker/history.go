package tracker

import (
	"context"
	"time"
)

const maxDailyTrackPoints = 10_000

var trackDayZone = time.FixedZone("UTC+8", 8*60*60)

type TrackPoint struct {
	Latitude   float64   `json:"latitude"`
	Longitude  float64   `json:"longitude"`
	RecordedAt time.Time `json:"recordedAt"`
}

type TrackHistory struct {
	Date      string       `json:"date"`
	Points    []TrackPoint `json:"points"`
	Truncated bool         `json:"truncated"`
}

func (s *Service) ReadTrackHistory(ctx context.Context, userID, petID, date string) (TrackHistory, error) {
	start, err := time.ParseInLocation(time.DateOnly, date, trackDayZone)
	if err != nil || start.Year() < 1 || start.Format(time.DateOnly) != date {
		return TrackHistory{}, ErrInvalid
	}
	end := start.AddDate(0, 0, 1)
	points, err := s.store.ReadTrackHistory(ctx, userID, petID, start.UTC(), end.UTC(), maxDailyTrackPoints+1)
	if err != nil {
		return TrackHistory{}, err
	}
	truncated := len(points) > maxDailyTrackPoints
	if truncated {
		points = points[:maxDailyTrackPoints]
	}
	if points == nil {
		points = []TrackPoint{}
	}
	for i := range points {
		point := &points[i]
		point.Latitude, point.Longitude = toGCJ02(point.Latitude, point.Longitude)
		point.RecordedAt = point.RecordedAt.UTC()
	}
	return TrackHistory{Date: date, Points: points, Truncated: truncated}, nil
}

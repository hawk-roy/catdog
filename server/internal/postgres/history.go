package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/hawk-roy/catdog/server/internal/tracker"
)

func (s *Store) ReadTrackHistory(ctx context.Context, userID, petID string, start, end time.Time, limit int) ([]tracker.TrackPoint, error) {
	rows, err := s.pool.Query(ctx, `SELECT history.recorded_at, history.latitude, history.longitude
		FROM pets p
		LEFT JOIN LATERAL (
			SELECT h.recorded_at, h.latitude, h.longitude, b.binding_id
			FROM pet_device_bindings b
			JOIN tracker_history_points h ON h.binding_id = b.binding_id
			WHERE b.pet_id = p.pet_id AND b.valid_from < $4
				AND (b.valid_to IS NULL OR b.valid_to > $3)
				AND h.recorded_at >= GREATEST($3, b.valid_from) AND h.recorded_at < $4
				AND h.received_at >= b.valid_from
				AND (b.valid_to IS NULL OR (h.recorded_at < b.valid_to AND h.received_at < b.valid_to))
			ORDER BY h.recorded_at, b.binding_id
			LIMIT $5
		) history ON true
		WHERE p.owner_user_id = $1 AND p.pet_id = $2
		ORDER BY history.recorded_at, history.binding_id`, userID, petID, start, end, limit)
	if err != nil {
		return nil, fmt.Errorf("query pet track history: %w", err)
	}
	defer rows.Close()

	var points []tracker.TrackPoint
	owned := false
	for rows.Next() {
		owned = true
		var recordedAt *time.Time
		var latitude, longitude *float64
		if err := rows.Scan(&recordedAt, &latitude, &longitude); err != nil {
			return nil, fmt.Errorf("scan pet track history: %w", err)
		}
		if recordedAt != nil {
			points = append(points, tracker.TrackPoint{RecordedAt: *recordedAt, Latitude: *latitude, Longitude: *longitude})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read pet track history: %w", err)
	}
	if !owned {
		return nil, tracker.ErrNotFound
	}
	return points, nil
}

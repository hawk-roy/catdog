ALTER TABLE tracker_latest_reports
    DROP CONSTRAINT tracker_latest_reports_mode_check,
    ADD CONSTRAINT tracker_latest_reports_mode_check
        CHECK (mode IN ('power-saving', 'normal', 'search', 'emergency'));

-- What a user wants left out of the queue and of recommendations, on every device
-- (docs/architecture/contract.md §5.1, §5.18). No row: the user never saved a preference and has the
-- defaults of model.DefaultPreferences.
CREATE TABLE user_preferences (
    user_id            TEXT    PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    skip_long_tracks   INTEGER NOT NULL,
    long_track_minutes INTEGER NOT NULL, -- 1 to 600; kept while skip_long_tracks is 0
    skip_instrumentals INTEGER NOT NULL,
    updated_at         INTEGER NOT NULL
);

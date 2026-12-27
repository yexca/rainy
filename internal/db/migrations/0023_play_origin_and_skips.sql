-- Play origins and skips (docs/architecture/contract.md §5.1), read by the recommendations
-- only. play_history.origin says how the song got into the queue, as the web player reports
-- it; plays recorded before this column, by Subsonic clients, or without the field keep ''
-- (unknown): it cannot be worked out afterwards.
ALTER TABLE play_history ADD COLUMN origin TEXT NOT NULL DEFAULT ''; -- '' | user | auto | mix | picks (model.PlayOrigin…)

-- Songs a user moved on from early in the web player. A skip is no play, so it has a table of
-- its own: reports, histories, counts and scrobbling read play_history. Rows older than
-- store.SkipKeep are pruned.
CREATE TABLE track_skips (
    id         INTEGER PRIMARY KEY,
    user_id    TEXT    NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    track_id   TEXT    NOT NULL REFERENCES tracks (id) ON DELETE CASCADE,
    skipped_at INTEGER NOT NULL
);
CREATE INDEX idx_track_skips_user ON track_skips (user_id, skipped_at);
CREATE INDEX idx_track_skips_track ON track_skips (track_id);
CREATE INDEX idx_track_skips_time ON track_skips (skipped_at);

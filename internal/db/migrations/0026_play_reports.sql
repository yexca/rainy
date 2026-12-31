-- Play reports (docs/architecture/contract.md §5.1): players say how long a song was listened to
-- and how it ended, and send a report again when they get no answer. What tells a repeated report
-- from a new play is stored with it.
--
-- play_history.listened: seconds of the recording that were heard; 0 = not reported (plays
-- recorded before this column, by Subsonic clients and by POST /api/scrobble).
-- play_history.report_key: 'id:' and the id the player gave the play, or 'at:', the track id, ':'
-- and the start time in ms for a play reported with a start time but no id; '' = neither, never
-- taken for a repeat. Plays recorded before this column keep ''.
ALTER TABLE play_history ADD COLUMN listened   REAL NOT NULL DEFAULT 0;
ALTER TABLE play_history ADD COLUMN report_key TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX idx_play_history_report ON play_history (user_id, report_key) WHERE report_key != '';

-- Reports with an id that are no play: undecided ones ('none'), which a later report of the same
-- id may still turn into a play or a skip, and skips, which stay skips. A report that becomes a
-- play moves to play_history. Rows not reported again for store.SkipKeep are pruned.
CREATE TABLE play_reports (
    user_id    TEXT    NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id         TEXT    NOT NULL,                     -- the player's, unique per user
    track_id   TEXT    NOT NULL REFERENCES tracks (id) ON DELETE CASCADE,
    started_at INTEGER NOT NULL,                     -- of the first report
    listened   REAL    NOT NULL,                     -- the most any report said
    result     TEXT    NOT NULL DEFAULT 'none' CHECK (result IN ('none', 'skipped')),
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (user_id, id)
) WITHOUT ROWID;
CREATE INDEX idx_play_reports_track ON play_reports (track_id);
CREATE INDEX idx_play_reports_time ON play_reports (updated_at);

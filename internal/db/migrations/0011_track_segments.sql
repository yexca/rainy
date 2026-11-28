-- Track segments (docs/architecture/contract.md §5.1): the songs inside one long audio file,
-- such as a recorded live stream, indexed from the sidecar <basename>.cue next to the file.
-- The cue sheet is the source of truth; the scanner rebuilds these rows when it changes.
CREATE TABLE track_segments (
    track_id TEXT    NOT NULL REFERENCES tracks (id) ON DELETE CASCADE,
    position INTEGER NOT NULL,                 -- 1-based, in time order
    start_ms INTEGER NOT NULL,
    end_ms   INTEGER NOT NULL,                 -- > start_ms, ≤ the file's duration
    title    TEXT    NOT NULL DEFAULT '',
    artist   TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (track_id, position)
);

-- Existing tracks have no segments; the next scan indexes the cue sheets it finds.
ALTER TABLE tracks ADD COLUMN segment_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tracks ADD COLUMN segments_sig  TEXT    NOT NULL DEFAULT ''; -- "<size>:<mtime ms>:<duration ms>" of the indexed .cue and file; '' = none

-- Segment positions parallel to play_queues.track_ids (0 = the whole track). Saved queues
-- keep playing whole tracks.
ALTER TABLE play_queues ADD COLUMN segments TEXT NOT NULL DEFAULT '[]';

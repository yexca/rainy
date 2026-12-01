-- Shared embedded pictures (docs/architecture/contract.md §5.1, §5.2): tracks.cover_hash is the
-- SHA-256 (hex) of the embedded picture a track's cover serves, '-' when the file reports one
-- that cannot be read, and '' without one or until the next scan reads it. Tracks with the same
-- hash share one cover-art id, so clients fetch an album's picture once. Scans fill the column:
-- the first scan after this migration re-reads every track that has an embedded picture.
ALTER TABLE tracks ADD COLUMN cover_hash TEXT NOT NULL DEFAULT '';
CREATE INDEX idx_tracks_cover_hash ON tracks (cover_hash, id);

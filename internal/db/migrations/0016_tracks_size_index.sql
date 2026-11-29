-- Track indexes for query planning (docs/architecture/contract.md §5.1).
--
-- Without statistics, SQLite preferred the indexes that lead with the boolean "missing"
-- over idx_tracks_album for "album_id = ? AND missing = 0", so every album of a list scanned
-- every track. The moved-file lookups (missing or live tracks of one file size) keep an
-- index that leads with size. Rainy also runs PRAGMA optimize at startup and after scans.
DROP INDEX idx_tracks_missing;
DROP INDEX idx_tracks_missing_size;
CREATE INDEX idx_tracks_size_missing ON tracks (size, missing);

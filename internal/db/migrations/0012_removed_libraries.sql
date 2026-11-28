-- Removed libraries (docs/architecture/contract.md §5.1): removing a library keeps its row,
-- its track rows (marked missing) and everything attached to them, so stars, ratings, play
-- counts, bookmarks and playlist entries come back when the folder is added again or the
-- files appear in another library. Only an explicit purge deletes them. Existing libraries
-- stay active.
ALTER TABLE libraries ADD COLUMN removed_at INTEGER NOT NULL DEFAULT 0; -- unix ms, 0 = active

-- Moved-file candidates across libraries: missing (or live) tracks of one file size.
CREATE INDEX idx_tracks_missing_size ON tracks (missing, size);

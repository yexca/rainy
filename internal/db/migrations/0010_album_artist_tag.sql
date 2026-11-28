-- The raw ALBUMARTIST tag of each track (docs/architecture/contract.md §5.8). The scanner infers
-- the effective album artist of tracks without one from the other tracks of their album folder,
-- and keeps the tag so it can redo that when the folder changes.
ALTER TABLE tracks ADD COLUMN album_artist_tag TEXT NOT NULL DEFAULT '';

-- Existing rows: an effective album artist equal to the track artist on a non-compilation
-- track is what the fallback produces without the tag, so those rows keep ''; the next full
-- scan stores the exact tag. Re-running this leaves the same values.
UPDATE tracks SET album_artist_tag = album_artist WHERE NOT (album_artist = artist AND compilation = 0);

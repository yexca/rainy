-- Track artists (docs/architecture/contract.md §5.1): every artist of a track, one row per
-- value of its multi-valued ARTIST tag (role 'artist') and of its effective album artist
-- (role 'album_artist'), in tag order. Artist ids are HashID("artist", name) of the single
-- name, so each value of 「テスト歌手A / テスト歌手B」 is its own artist. tracks.artist and
-- tracks.album_artist keep the joined display strings; tracks.artist_id and
-- tracks.album_artist_id are the ids of the first values.
CREATE TABLE track_artists (
    track_id  TEXT    NOT NULL REFERENCES tracks (id) ON DELETE CASCADE,
    role      TEXT    NOT NULL CHECK (role IN ('artist', 'album_artist')),
    position  INTEGER NOT NULL,                -- 0-based, in tag order
    artist_id TEXT    NOT NULL,                -- HashID("artist", name)
    name      TEXT    NOT NULL,                -- spelled as on this track
    PRIMARY KEY (track_id, role, position)
);
CREATE INDEX idx_track_artists_artist ON track_artists (artist_id, role);

-- Existing rows link their current (joined) artists; the next full scan reads the files and
-- splits multi-valued tags. Re-running this leaves the same rows.
INSERT OR IGNORE INTO track_artists (track_id, role, position, artist_id, name)
    SELECT id, 'artist', 0, artist_id, artist FROM tracks WHERE artist_id != '';
INSERT OR IGNORE INTO track_artists (track_id, role, position, artist_id, name)
    SELECT id, 'album_artist', 0, album_artist_id, album_artist FROM tracks WHERE album_artist_id != '';

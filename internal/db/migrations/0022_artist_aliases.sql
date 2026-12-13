-- Artist aliases (docs/architecture/contract.md §5.1): a manager merges other names of an
-- artist into it, such as the names a singer used before. Tracks credited to an alias link
-- to the artist it is merged into (track_artists.artist_id, tracks.artist_id,
-- tracks.album_artist_id) and keep the name they credit, so browsing, search and counts
-- see one artist. Rows key on the artist ids, which hash the names, and keep the names;
-- rescanning cannot rebuild them: they are user state, like artist_members.
CREATE TABLE artist_aliases (
    alias_id    TEXT    PRIMARY KEY,                -- util.ArtistID(alias_name)
    alias_name  TEXT    NOT NULL,
    artist_id   TEXT    NOT NULL,                   -- util.ArtistID(artist_name): the artist it is merged into
    artist_name TEXT    NOT NULL,
    position    INTEGER NOT NULL,                   -- order in the artist's alias list, from 0
    display     INTEGER NOT NULL DEFAULT 0 CHECK (display IN (0, 1)), -- 1: the artist is shown with this name
    created_at  INTEGER NOT NULL,
    CHECK (alias_id != artist_id)
);
CREATE INDEX idx_artist_aliases_artist ON artist_aliases (artist_id);
CREATE UNIQUE INDEX idx_artist_aliases_display ON artist_aliases (artist_id) WHERE display = 1;

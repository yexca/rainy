-- Disc art (docs/architecture/contract.md §5.1): a picture of a disc's printed face, found by
-- scans next to the album's tracks (disc.jpg, cd2.png, CD2/disc.webp, ...). Like
-- albums.cover_path, the files stay the source of truth and the next scan fills the table.
CREATE TABLE album_discs (
    album_id TEXT    NOT NULL REFERENCES albums (id) ON DELETE CASCADE,
    disc     INTEGER NOT NULL,   -- disc number; tracks without one are disc 1
    path     TEXT    NOT NULL,   -- absolute path of the image
    PRIMARY KEY (album_id, disc)
) WITHOUT ROWID;

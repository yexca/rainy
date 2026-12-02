-- Measured loudness (docs/architecture/contract.md §5.1, §5.22): what ffmpeg measured for one
-- version of a track's file, in ReplayGain terms, for players of files without ReplayGain tags.
-- Rows are written on demand and are used only while size and mtime match the file's.
CREATE TABLE track_loudness (
    track_id TEXT    NOT NULL PRIMARY KEY REFERENCES tracks (id) ON DELETE CASCADE,
    size     INTEGER NOT NULL,                 -- of the measured file, in bytes
    mtime    INTEGER NOT NULL,                 -- of the measured file, unix ms
    gain     REAL    NOT NULL,                 -- dB to the ReplayGain 2.0 reference (-18 LUFS); 0 for silence
    peak     REAL    NOT NULL                  -- true peak, 1 = full scale
) WITHOUT ROWID;

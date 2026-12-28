-- Sound span (docs/architecture/contract.md §5.1, §5.22): where the sound of a measured file
-- starts and ends and where it reaches and leaves its level, in seconds, for players that let one
-- song pass into the next. sound_end = 0: measured before these columns existed; the loudness
-- stays in use, and the file is measured again when it is next asked for.
ALTER TABLE track_loudness ADD COLUMN sound_start REAL NOT NULL DEFAULT 0;
ALTER TABLE track_loudness ADD COLUMN sound_rise  REAL NOT NULL DEFAULT 0;
ALTER TABLE track_loudness ADD COLUMN sound_fall  REAL NOT NULL DEFAULT 0;
ALTER TABLE track_loudness ADD COLUMN sound_end   REAL NOT NULL DEFAULT 0;

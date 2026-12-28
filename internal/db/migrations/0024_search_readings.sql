-- Search readings (docs/architecture/contract.md §5.1): how the Chinese characters and kana of
-- the searched names are read in Latin letters (util.Readings), beside search_text. SQL cannot
-- work them out: store.RefreshSearch fills the rows that exist when the server starts.
ALTER TABLE tracks ADD COLUMN search_readings TEXT NOT NULL DEFAULT '';
ALTER TABLE albums ADD COLUMN search_readings TEXT NOT NULL DEFAULT '';
ALTER TABLE artists ADD COLUMN search_readings TEXT NOT NULL DEFAULT '';

-- Album release date (docs/architecture/contract.md §5.1): the most common month- or
-- day-precise date of an album's present tracks, "YYYY-MM" or "YYYY-MM-DD", in the album's
-- year; '' when none. Albums order by year, then this date, then name.
--
-- Existing rows start empty. The scanner derives the dates from the stored tracks.date of
-- every track when it refreshes all albums, which its first scan after startup always does.
ALTER TABLE albums ADD COLUMN release_date TEXT NOT NULL DEFAULT '';

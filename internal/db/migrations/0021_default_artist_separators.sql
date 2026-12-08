-- Default artist separators (docs/architecture/contract.md §5.2): settings.artistSeparators
-- defaults to model.DefaultArtistSeparators instead of empty, so one ARTIST or ALBUMARTIST
-- value such as 「テスト歌手A、テスト歌手B」 splits into its artists. Saving any setting
-- stores every field, so servers that kept the earlier empty default hold it as a row; turn
-- that row into the new default. A stored non-empty value is the administrator's and stays.
-- The next full scan applies it to the library. Re-running this changes nothing more.
UPDATE settings SET value = '"/ 、 ; ； & feat. ft."'
    WHERE key = 'artistSeparators' AND value = '""';

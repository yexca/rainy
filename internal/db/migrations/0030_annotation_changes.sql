-- When a user last changed the star and the rating of an item (docs/architecture/contract.md §5.1,
-- §7.3), so that an older change which arrives later, from a phone that was offline, does not
-- replace it. 0 = unknown: never changed, or a rating or a removed star from before these columns;
-- any change replaces it. A star there is was last changed when it was set.
ALTER TABLE annotations ADD COLUMN star_changed_at   INTEGER NOT NULL DEFAULT 0;
ALTER TABLE annotations ADD COLUMN rating_changed_at INTEGER NOT NULL DEFAULT 0;
UPDATE annotations SET star_changed_at = starred_at WHERE starred_at IS NOT NULL;

-- When a user deleted a bookmark (docs/architecture/contract.md §5.1), so that an older position
-- which arrives later, from a phone that was offline or a tab in the background, does not bring
-- it back. A table of its own: whatever reads bookmarks sees only those that exist. A user has a
-- track here or in bookmarks, never in both. Rows older than store.BookmarkDeletionKeep are pruned.
CREATE TABLE bookmark_deletions (
    user_id    TEXT    NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    track_id   TEXT    NOT NULL REFERENCES tracks (id) ON DELETE CASCADE,
    deleted_at INTEGER NOT NULL,
    PRIMARY KEY (user_id, track_id)
);
CREATE INDEX idx_bookmark_deletions_track ON bookmark_deletions (track_id);
CREATE INDEX idx_bookmark_deletions_time ON bookmark_deletions (deleted_at);

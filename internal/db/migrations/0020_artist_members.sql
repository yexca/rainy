-- Group members (docs/architecture/contract.md §5.1): managers list the members of a group,
-- such as a band or a duo, and both artist pages show the link. Rows key on the artist ids,
-- which hash the names, so they survive rescans, moves and tag edits; they keep the names
-- too, so a member without songs of their own is still listed. Rescanning cannot rebuild
-- them: they are user state, like favorites.
CREATE TABLE artist_members (
    group_id    TEXT    NOT NULL,                   -- util.ArtistID(group_name)
    group_name  TEXT    NOT NULL,
    member_id   TEXT    NOT NULL,                   -- util.ArtistID(member_name)
    member_name TEXT    NOT NULL,
    position    INTEGER NOT NULL,                   -- order in the group's member list, from 0
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (group_id, member_id),
    CHECK (group_id != member_id)
);
CREATE INDEX idx_artist_members_member ON artist_members (member_id);

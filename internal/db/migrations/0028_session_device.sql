-- Session device names (docs/architecture/contract.md §5.1, §5.5): what a client called its device
-- when it signed in for a token. '' = none given: sessions of the web app, which the device list
-- names by their user agent, and sessions from before this column.
ALTER TABLE sessions ADD COLUMN device_name TEXT NOT NULL DEFAULT '';

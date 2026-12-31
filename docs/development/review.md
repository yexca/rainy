# Code Review

Green checks show that the tested behavior works. They do not show that a
requirement was understood, that a rule has one owner, or that a test still
asserts what it should. Spend reading time where a defect is found late and
costs the most, and let the checks cover the rest.

## Reading Depth

A change takes the strictest depth of anything it touches. When only a few
files of a large change are strict, read those files at their depth and say so
in the [review summary](#review-summary).

| Depth | Applies to |
| --- | --- |
| **Every line** | The areas in [Read every line](#read-every-line) |
| **Key hunks** | Everything the other two rows do not name, such as store queries, tag parsing, recommendations, Subsonic responses, handlers, and the player engine and shared state in `web/` |
| **Results** | Styles, layout, translations, and docs: read the check results and look at the [browser checks](testing.md#browser-checks) |

### Read Every Line

A defect here can lose music or user state, or open a trust boundary, and may
stay unnoticed for a long time.

| Area | Where |
| --- | --- |
| Sign-in, sessions, roles, and rate limits | `internal/auth`, `auth.go`, `sessions.go`, `totp.go`, `ratelimit.go`, and `csrf.go` in `internal/api`, `internal/subsonic/auth.go`, `realip.go` and `devhost.go` in `internal/server` |
| Library and folder access | `internal/store/scope.go`, and raw SQL outside the store |
| Path checks | `paths.go` and `links.go` in `internal/util` |
| File changes | `internal/manage`, and the tag, picture, and rebuild writers in `internal/tags` |
| Missing, moved, and removed tracks | `walk.go` and `reconcile.go` in `internal/scanner`, and the deletes in `internal/store` |
| Schema and stored data | `internal/db`, `internal/backup` |
| Outbound requests and external programs | `internal/outbound`, `netguard.go` and `runtime.go` in `internal/lxmusic`, `run.go` and `update.go` in `internal/ytdlp`, and every new destination |
| What the checks enforce | The [guardrail files](ci.md#guardrail-files), `.claude/settings.json`, the Makefile, and the check scripts and allowlist in `scripts/` |

The rules these areas follow are in [Secure development](security.md),
[Library management](../architecture/library-management.md), and
[Migrations](migrations.md).

### What Checks Miss

Look for these first in every line and key hunk that is read:

- **A second copy of a rule.** Search for an existing owner before accepting a
  new limit, path check, identity rule, or fallback.
- **A misread requirement.** Tests written with the code repeat its
  assumptions.
- **A weaker test.** Look at loosened assertions, rewritten golden files, new
  skips, and mocks that replace the boundary under test.
- **A silent failure.** Look at swallowed errors, permissive defaults, and
  early returns that skip a release, rollback, rescan, or event.

## Review Summary

A change handed over for review ends with a short summary, in the handoff
message or the pull request description:

1. **Depth:** the depth of the change and the area that sets it.
2. **Read these:** each hunk that needs a person, as `file:line` with the
   question to answer there.
3. **Checks:** the commands that ran with their results, and the checks that
   were skipped with the reason.
4. **Tests and guardrails:** every existing assertion, golden file, skip, lint
   suppression, or guardrail file that changed, with the reason, or "none".
5. **Assumptions:** what the request left open and the choice made.

A change at the Results depth needs only the checks and the assumptions.

## Related Docs

- [Testing](testing.md)
- [Secure development](security.md)
- [CI and release automation](ci.md)

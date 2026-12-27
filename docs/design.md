# Design notes

Short records of the decisions that shape parityproof, and the ones that were
rejected.

## What "parity" means here

Two sides have parity when:

1. every table, column, index, and sequence exists on both sides with the same
   definition;
2. every table holds the same rows;
3. every file exists on both sides with the same bytes;
4. every configuration key is present on both sides.

Parity is **evidence**, not a mathematical proof. A checksum can collide, a
schema comparison reads only what PostgreSQL exposes through its catalogs, and
a file hash says nothing about whether the file is the right file. The tool's
job is to make "I think it all moved" specific and reviewable, not to promise
infallibility.

## Read-only by construction

Every SQL statement issued is a `SELECT` or `SHOW`. There is no code path that
writes, creates, restores, or locks. This matters because the tool is meant to
run against a production source minutes before a cutover: a verifier that can
change the thing it verifies is a liability.

The connection is a single `pgx.Conn`, not a pool, and queries run one at a
time. Sequential execution keeps memory flat and keeps the load on the source
predictable.

## The table checksum

```sql
SELECT count(*), md5(sum(hashtext(t::text)::bigint)::text) FROM "schema"."table" AS t
```

Alternatives considered:

| Approach | Why not |
|---|---|
| `md5(string_agg(row::text, '' ORDER BY id))` | Builds the whole table in memory; fails on large tables. |
| `EXCEPT` / `UNION ALL` between databases | Needs a foreign data wrapper or both tables in one database. |
| `pg_dump` + `pg_restore --clean` + diff | Writes to the target; not read-only. |
| Row-by-row comparison | Correct but far too slow for a pre-cutover gate. |

The chosen expression is order-independent and single-pass. The trade-off is
that it cannot say *which* row differs, only that something does. Row-level
diffing is the natural next step: bisect by key ranges, then compare columns.

`hashtext` is an undocumented-but-stable PostgreSQL internal. It is used
because it is fast, not because it is cryptographic. The checksum's strength
comes from summing 32-bit hashes over every row before taking an MD5.

## Files

Files are hashed fully with SHA-256 and keyed by their path relative to the
root. With several roots, the key is prefixed by the root's index, which means
`source.files` and `target.files` must list roots in the same order.

Rejected alternatives:

- **Compare modified times.** Every copy tool changes them; it would produce
  false positives on a correct migration.
- **Hash only size.** Cheap, but a one-byte change goes unnoticed.
- **Hash only a sample.** Defensible for very large trees, but surprising as a
  default. It belongs behind an explicit flag.

## Configuration

Only key names are compared. Values are never read into the report, because the
report is meant to be attached to a ticket or a CI artifact. A changed value is
deliberately invisible: the config check answers "did anything fail to be
copied", not "is the target configured correctly".

## Report and exit codes

- `0` — clean.
- `1` — differences. This is the useful failure for a gate.
- `2` — a check could not complete. Separating "could not check" from
  "checked and found differences" is what lets a pipeline tell an outage from
  a finding.

Passwords are stripped from connection strings before they enter the report.
The manifest itself still contains them, so it is treated as a secret.

## Non-goals

- **Not a backup tool.** It verifies a copy; it does not make one.
- **Not a migration copier.** `pgcopydb`, `pg_dump`, and friends move data.
  parityproof checks their work.
- **Not monitoring.** It is a pre-cutover gate, not a continuous replication
  verifier.
- **Not a schema linter.** It compares two sides; it has no opinion about what
  the schema *should* be.

## Planned, in order of value

1. Row-level diff by key range for tables whose checksum differs.
2. Chunked or sampled checksums behind a flag.
3. Parallel tables with a worker pool and one connection per worker.
4. Object storage (`S3`) as a file source.
5. MySQL support.
6. HTML report with a sign-off section.

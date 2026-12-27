# parityproof

[![ci](https://github.com/dehyabi/parityproof/actions/workflows/ci.yml/badge.svg)](https://github.com/dehyabi/parityproof/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/dehyabi/parityproof.svg)](https://pkg.go.dev/github.com/dehyabi/parityproof)

**Prove nothing was left behind.**

Before you point traffic at a new server, run `parityproof`. It compares a source and a target across four things — schema, rows, uploaded files, and configuration keys — and tells you exactly what did not arrive.

Migrations usually fail quietly. Row counts match but one column type changed. The database moved but 2,000 uploads did not. A `.env` key was never copied. `parityproof` turns "I think it all moved" into a report you can attach to a sign-off, and an exit code CI can enforce.

```console
$ parityproof verify --manifest cutover.yaml

SCHEMA   diff   3 tables · 8 columns · 2 indexes · 2 sequences
  - table missing in target  public.products
  - type differs             public.orders.status  (source text · target character varying)
  - index missing in target  public.orders.orders_customer_id_idx

DATA     diff   2 tables · 6 rows
  - row count differs        public.customers  (source 3 · target 4)

FILES    diff   3 files
  - missing in target        invoices/invoice-002.txt
  - content differs          photo.jpg  (sha256 d59e7192e9b2… vs a3198338c1d0…)

CONFIG   diff   4 keys
  - key missing in target    .env  (STRIPE_SECRET_KEY)

4 checks · 0 ok · 4 with differences · 12 findings
```

## What it checks

| Check | What it compares |
|---|---|
| `schema` | Tables, columns, types, nullability, defaults, indexes, sequences |
| `data` | Row counts and an order-independent checksum of every table |
| `files` | File names, sizes, and SHA-256 hashes |
| `config` | Variable **names** in `.env`-style files — never the values |

Each check can be switched off, and objects can be excluded with patterns (`*_old`, `audit`, `tmp/`).

## Install

```bash
go install github.com/dehyabi/parityproof/cmd/parityproof@latest
```

Or build from source:

```bash
git clone https://github.com/dehyabi/parityproof
cd parityproof
make build          # bin/parityproof
```

Requires Go 1.25 or newer. PostgreSQL 13+ for the database checks.

## Quick start

```bash
parityproof init            # writes a starter cutover.yaml
$EDITOR cutover.yaml
parityproof verify
```

```yaml
source:
  postgres: "postgres://user:password@old-host:5432/app"
  files: ["./old/uploads"]
  env: ["./old/.env"]

target:
  postgres: "postgres://user:password@new-host:5432/app"
  files: ["./new/uploads"]
  env: ["./new/.env"]

checks:                  # optional: unset checks follow their inputs
  schema: true
  data: true
  files: true
  config: true

ignore:
  tables: ["public.logs", "*_old"]
  files: ["tmp/"]

options:
  timeout: "10m"
```

Only the inputs you provide are checked. An unset check is enabled when both sides provide its input; an explicit `false` always stays off.

## Try the demo

The demo ships two deliberately mismatched PostgreSQL databases, two upload folders, and two `.env` files.

```bash
cd demo
docker compose up -d
cd ..
go run ./cmd/parityproof verify --manifest demo/cutover.yaml
```

No Docker? The file and configuration checks need nothing but the repository:

```bash
go run ./cmd/parityproof verify --manifest demo/cutover-files.yaml
```

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Everything matched |
| `1` | Differences were found |
| `2` | A check could not complete (connection, permission, timeout) |

Use it as a gate before switching traffic:

```yaml
- name: Prove the target has everything
  run: |
    go run github.com/dehyabi/parityproof/cmd/parityproof@latest \
      verify --manifest cutover.yaml --format json > parity.json
```

With `--fail-on-diff=false` the report is informational and the command exits `0` even when differences exist.

## How the data check works

For every table, `parityproof` runs one query on each side:

```sql
SELECT count(*), md5(sum(hashtext(t::text)::bigint)::text) FROM "schema"."table" AS t
```

The checksum is order-independent, so it does not care how PostgreSQL returns rows, and it never loads a table into memory. It scans each table once, which means:

- A **mismatch always means the data differs.**
- A **match means the data is almost certainly identical** — the same class of trade-off every checksum makes. In practice, `md5` of a per-row hash sum collides far less often than a row count alone.

The check reports counts first: if two tables have different row counts, it says so without computing the checksum.

## Safety

- **Read-only by construction.** The only statements issued are `SELECT`, `SHOW`, and catalog queries. `parityproof` never writes, never creates, and never restores.
- **Passwords are stripped** from connection strings in every report, including JSON.
- **Values are never reported** from `.env` files — only key names.
- Everything runs locally. No data, schema, or report leaves the machine.

Treat a manifest like a secret anyway: it contains connection strings.

## Limitations

Honest ones, not a roadmap disguised as documentation:

- **PostgreSQL only.** MySQL support is planned.
- **Full table scans.** A checksum reads the whole table; on very large tables the run is slow and I/O-heavy. Sampling and chunked comparison are not implemented yet.
- **One connection per side, sequential.** Fine for a pre-cutover check; not a high-throughput replication verifier.
- **Indexes are compared textually.** Two logically identical indexes with different generated names will be reported.
- **`text` vs `character varying` is reported as a difference**, even though PostgreSQL treats them as compatible in most contexts. That is deliberate: say what you see.
- **Configuration compares key names, not values.** A changed value is invisible on purpose.
- **Local files only.** S3 and other object stores are planned.

## Development

```bash
make test     # go test -race ./...
make vet
make build
```

The demo databases are the end-to-end fixture; `demo/seed/` is the source of truth for what a mismatch looks like.

## License

[MIT](LICENSE)

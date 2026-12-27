# Demo

Two PostgreSQL databases, two upload folders, and two `.env` files. The target
side is missing things on purpose, so every check has something to report.

## With databases

```bash
docker compose up -d
cd ..
go run ./cmd/parityproof verify --manifest demo/cutover.yaml
```

The databases listen on `localhost:55432` (source) and `localhost:55433`
(target). Expect exit code `1` and findings across all four checks.

To reset them:

```bash
docker compose down -v
docker compose up -d
```

## Without databases

```bash
go run ./cmd/parityproof verify --manifest demo/cutover-files.yaml
```

This runs the file and configuration checks only — no Docker required.

## What the mismatch looks like

| Check | Finding |
|---|---|
| schema | `products` table missing, `orders.status` type changed, `orders.created_at` default changed, one index missing |
| data | `customers` and `orders` have different row counts; `products` is absent |
| files | `invoices/invoice-002.txt` missing, `photo.jpg` differs, `stale.txt` left over |
| config | `STRIPE_SECRET_KEY` missing, `FEATURE_NEW_CHECKOUT` unexpected |

`ci.yaml` points at the databases used by the GitHub Actions workflow on the
default PostgreSQL port. `self.yaml` compares a database with itself and is
used to catch false positives.

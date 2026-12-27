# Security

parityproof runs against databases and storage that usually hold production
data. A few properties are deliberate:

- **Read-only.** The only statements issued are `SELECT` and `SHOW`. There is
  no code path that writes to either side.
- **No secrets in reports.** Passwords are removed from connection strings
  before a report is written, including the JSON form.
- **No values from `.env` files.** Only variable names are compared and
  reported.
- **No network calls** beyond the database endpoints and file paths you put in
  the manifest.

A manifest still contains connection strings, so treat it as a secret and keep
it out of version control if it points at production.

## Reporting a vulnerability

Please use GitHub's private vulnerability reporting on this repository
(Security → Report a vulnerability) rather than opening a public issue.

// Package postgres reads schema and data facts from a live PostgreSQL
// database. Every query here is read-only.
package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Client is a single read-only connection.
type Client struct {
	conn *pgx.Conn
}

// Connect opens a connection. The caller owns Close.
func Connect(ctx context.Context, dsn string) (*Client, error) {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	return &Client{conn: conn}, nil
}

// Close releases the connection.
func (c *Client) Close(ctx context.Context) error {
	return c.conn.Close(ctx)
}

// Table identifies one base table.
type Table struct {
	Schema string
	Name   string
}

// Key returns "schema.table".
func (t Table) Key() string { return t.Schema + "." + t.Name }

// Column is one column definition.
type Column struct {
	Schema   string
	Table    string
	Name     string
	Type     string
	Nullable string
	Default  string
}

// Key returns "schema.table.column".
func (c Column) Key() string { return c.Schema + "." + c.Table + "." + c.Name }

// Index is one index definition.
type Index struct {
	Schema string
	Table  string
	Name   string
	Def    string
}

// Key returns "schema.table.index".
func (i Index) Key() string { return i.Schema + "." + i.Table + "." + i.Name }

// Sequence is one sequence and, when it belongs to a table, that table's
// "schema.table" key.
type Sequence struct {
	Schema string
	Name   string
	Owner  string
}

// Key returns "schema.name".
func (s Sequence) Key() string { return s.Schema + "." + s.Name }

const userSchemas = `table_schema NOT IN ('pg_catalog', 'information_schema')
	AND table_schema NOT LIKE 'pg_toast%'
	AND table_schema NOT LIKE 'pg_temp%'`

// Tables lists base tables outside the system catalogs.
func (c *Client) Tables(ctx context.Context) ([]Table, error) {
	rows, err := c.conn.Query(ctx, `
		SELECT table_schema, table_name
		FROM information_schema.tables
		WHERE table_type = 'BASE TABLE' AND `+userSchemas+`
		ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Table
	for rows.Next() {
		var t Table
		if err := rows.Scan(&t.Schema, &t.Name); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Columns lists every column of every user table.
func (c *Client) Columns(ctx context.Context) ([]Column, error) {
	rows, err := c.conn.Query(ctx, `
		SELECT table_schema, table_name, column_name, data_type,
		       is_nullable, coalesce(column_default, '')
		FROM information_schema.columns
		WHERE `+userSchemas+`
		ORDER BY table_schema, table_name, ordinal_position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Column
	for rows.Next() {
		var col Column
		if err := rows.Scan(&col.Schema, &col.Table, &col.Name, &col.Type, &col.Nullable, &col.Default); err != nil {
			return nil, err
		}
		out = append(out, col)
	}
	return out, rows.Err()
}

// Indexes lists index definitions.
func (c *Client) Indexes(ctx context.Context) ([]Index, error) {
	rows, err := c.conn.Query(ctx, `
		SELECT schemaname, tablename, indexname, indexdef
		FROM pg_indexes
		WHERE schemaname NOT IN ('pg_catalog', 'information_schema')
		  AND schemaname NOT LIKE 'pg_temp%'
		ORDER BY 1, 2, 3`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Index
	for rows.Next() {
		var idx Index
		if err := rows.Scan(&idx.Schema, &idx.Table, &idx.Name, &idx.Def); err != nil {
			return nil, err
		}
		out = append(out, idx)
	}
	return out, rows.Err()
}

// Sequences lists sequences outside the system catalogs, with their owning
// table when they have one.
func (c *Client) Sequences(ctx context.Context) ([]Sequence, error) {
	rows, err := c.conn.Query(ctx, `
		SELECT DISTINCT ns.nspname, c.relname,
		       coalesce(tn.nspname || '.' || tc.relname, '')
		FROM pg_class c
		JOIN pg_namespace ns ON ns.oid = c.relnamespace
		LEFT JOIN pg_depend d
		       ON d.objid = c.oid
		      AND d.classid = 'pg_class'::regclass
		      AND d.refclassid = 'pg_class'::regclass
		      AND d.deptype IN ('a', 'i')
		LEFT JOIN pg_class tc ON tc.oid = d.refobjid AND tc.relkind = 'r'
		LEFT JOIN pg_namespace tn ON tn.oid = tc.relnamespace
		WHERE c.relkind = 'S'
		  AND ns.nspname NOT IN ('pg_catalog', 'information_schema')
		ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Sequence
	for rows.Next() {
		var s Sequence
		if err := rows.Scan(&s.Schema, &s.Name, &s.Owner); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// TableStats returns the row count and an order-independent checksum of a
// table's contents. The checksum is the MD5 of the sum of per-row hashtext
// values, which scans the table once and never loads it into memory.
//
// The value is a fingerprint, not a proof: a checksum match means the two
// tables are very likely identical, and a mismatch always means they differ.
func (c *Client) TableStats(ctx context.Context, schema, table string) (int64, string, error) {
	ident := pgx.Identifier{schema, table}.Sanitize()
	query := fmt.Sprintf(`
		SELECT count(*)::bigint,
		       coalesce(md5(sum(hashtext(t::text)::bigint)::text), '')
		FROM %s AS t`, ident)

	var rows int64
	var checksum string
	if err := c.conn.QueryRow(ctx, query).Scan(&rows, &checksum); err != nil {
		return 0, "", err
	}
	return rows, checksum, nil
}

// ServerVersion returns the server's version string, useful in reports.
func (c *Client) ServerVersion(ctx context.Context) (string, error) {
	var v string
	err := c.conn.QueryRow(ctx, `SHOW server_version`).Scan(&v)
	return strings.TrimSpace(v), err
}

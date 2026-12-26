package db

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TableInfo struct {
	Schema   string
	Name     string
	RowCount int64
	CountErr error
}

type ColumnInfo struct {
	Name       string
	DataType   string
	IsNullable string
}

type Explorer struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Explorer {
	return &Explorer{pool: pool}
}

func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("creating pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pinging: %w", err)
	}
	return pool, nil
}

func (e *Explorer) Close() {
	if e.pool != nil {
		e.pool.Close()
	}
}

func (e *Explorer) Pool() *pgxpool.Pool {
	return e.pool
}

func (e *Explorer) ListTables(ctx context.Context) ([]TableInfo, error) {
	rows, err := e.pool.Query(ctx,
		`SELECT t.table_schema, t.table_name, COALESCE(s.n_live_tup, 0)
FROM information_schema.tables t
LEFT JOIN pg_stat_user_tables s
  ON s.schemaname = t.table_schema AND s.relname = t.table_name
WHERE t.table_type = 'BASE TABLE'
  AND t.table_schema NOT IN ('pg_catalog', 'information_schema')
ORDER BY t.table_schema, t.table_name`)
	if err != nil {
		return nil, fmt.Errorf("listing tables: %w", err)
	}
	defer rows.Close()

	var out []TableInfo
	for rows.Next() {
		var sch, name string
		var rc int64
		if err := rows.Scan(&sch, &name, &rc); err != nil {
			return nil, fmt.Errorf("scanning table: %w", err)
		}
		out = append(out, TableInfo{Schema: sch, Name: name, RowCount: rc, CountErr: nil})
	}
	return out, rows.Err()
}

func (e *Explorer) countRows(ctx context.Context, schema, table string) (int64, error) {
	q := fmt.Sprintf("SELECT count(*) FROM %s", tableRef(schema, table))
	var count int64
	err := e.pool.QueryRow(ctx, q).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("counting rows for %s.%s: %w", schema, table, err)
	}
	return count, nil
}

func (e *Explorer) TableColumns(ctx context.Context, schema, table string) ([]ColumnInfo, error) {
	rows, err := e.pool.Query(ctx,
		`SELECT column_name, data_type, is_nullable
FROM information_schema.columns
WHERE table_schema = $1 AND table_name = $2
ORDER BY ordinal_position`,
		schema, table)
	if err != nil {
		return nil, fmt.Errorf("querying columns for %s.%s: %w", schema, table, err)
	}
	defer rows.Close()

	var cols []ColumnInfo
	for rows.Next() {
		var ci ColumnInfo
		if err := rows.Scan(&ci.Name, &ci.DataType, &ci.IsNullable); err != nil {
			return nil, fmt.Errorf("scanning column: %w", err)
		}
		cols = append(cols, ci)
	}
	return cols, rows.Err()
}

func (e *Explorer) FetchRows(ctx context.Context, schema, table string, limit, offset int) ([]string, [][]any, int64, error) {
	q := fmt.Sprintf("SELECT * FROM %s LIMIT $1 OFFSET $2", tableRef(schema, table))
	rows, err := e.pool.Query(ctx, q, limit, offset)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("fetching rows: %w", err)
	}
	defer rows.Close()

	fd := rows.FieldDescriptions()
	cols := make([]string, len(fd))
	for i, f := range fd {
		cols[i] = string(f.Name)
	}
	var out [][]any
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, nil, 0, err
		}
		row := make([]any, len(vals))
		copy(row, vals)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, 0, err
	}

	// total count
	total, err := e.countRows(ctx, schema, table)
	if err != nil {
		total = int64(len(out))
	}
	return cols, out, total, nil
}

func (e *Explorer) RunQuery(ctx context.Context, sql string) ([]string, [][]any, int64, error) {
	trimmed := strings.TrimSpace(sql)
	upper := strings.ToUpper(trimmed)
	isQuery := strings.HasPrefix(upper, "SELECT") ||
		strings.HasPrefix(upper, "WITH") ||
		strings.HasPrefix(upper, "EXPLAIN") ||
		strings.HasPrefix(upper, "SHOW") ||
		strings.HasPrefix(upper, "TABLE") ||
		strings.HasPrefix(upper, "VALUES")

	if isQuery {
		rows, err := e.pool.Query(ctx, trimmed)
		if err != nil {
			return nil, nil, 0, err
		}
		defer rows.Close()
		fd := rows.FieldDescriptions()
		cols := make([]string, len(fd))
		for i, f := range fd {
			cols[i] = string(f.Name)
		}
		var out [][]any
		for rows.Next() {
			vals, err := rows.Values()
			if err != nil {
				return nil, nil, 0, err
			}
			row := make([]any, len(vals))
			copy(row, vals)
			out = append(out, row)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, 0, err
		}
		affected := rows.CommandTag().RowsAffected()
		return cols, out, affected, nil
	}

	tag, err := e.pool.Exec(ctx, trimmed)
	if err != nil {
		return nil, nil, 0, err
	}
	return nil, nil, tag.RowsAffected(), nil
}

func (e *Explorer) ExportTable(ctx context.Context, schema, table, format, path string) error {
	q := fmt.Sprintf("SELECT * FROM %s", tableRef(schema, table))
	switch format {
	case "csv":
		return e.exportCSV(ctx, q, path)
	case "json":
		return e.exportJSON(ctx, q, path)
	default:
		return fmt.Errorf("unsupported format: %s", format)
	}
}

func (e *Explorer) exportCSV(ctx context.Context, query, path string) error {
	rows, err := e.pool.Query(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()

	fd := rows.FieldDescriptions()
	cols := make([]string, len(fd))
	for i, f := range fd {
		cols[i] = string(f.Name)
	}

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	if err := w.Write(cols); err != nil {
		return err
	}
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return err
		}
		row := make([]string, len(vals))
		for i, v := range vals {
			row[i] = formatValue(v)
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	w.Flush()
	return w.Error()
}

func (e *Explorer) exportJSON(ctx context.Context, query, path string) error {
	rows, err := e.pool.Query(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()

	fd := rows.FieldDescriptions()
	cols := make([]string, len(fd))
	for i, f := range fd {
		cols[i] = string(f.Name)
	}

	var arr []map[string]any
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return err
		}
		row := make(map[string]any, len(cols))
		for i, v := range vals {
			row[cols[i]] = formatValueAny(v)
		}
		arr = append(arr, row)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(arr)
}

// RunReadOnlyQuery executes a SELECT-only query inside a read-only transaction.
func (e *Explorer) RunReadOnlyQuery(ctx context.Context, sql string) ([]string, [][]any, error) {
	trimmed := strings.TrimSpace(sql)
	if trimmed == "" {
		return nil, nil, fmt.Errorf("empty query")
	}
	upper := strings.ToUpper(trimmed)
	allowed := strings.HasPrefix(upper, "SELECT") ||
		strings.HasPrefix(upper, "WITH") ||
		strings.HasPrefix(upper, "SHOW") ||
		strings.HasPrefix(upper, "EXPLAIN") ||
		strings.HasPrefix(upper, "TABLE") ||
		strings.HasPrefix(upper, "VALUES")
	if !allowed {
		return nil, nil, fmt.Errorf("only read-only SELECT queries are allowed")
	}
	tx, err := e.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, trimmed)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	fd := rows.FieldDescriptions()
	cols := make([]string, len(fd))
	for i, f := range fd {
		cols[i] = string(f.Name)
	}
	var out [][]any
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, nil, err
		}
		row := make([]any, len(vals))
		copy(row, vals)
		out = append(out, row)
		if len(out) > 500 {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return cols, out, nil
}

// SchemaDescription returns a text description of all tables and columns.
func (e *Explorer) SchemaDescription(ctx context.Context) (string, error) {
	tables, err := e.ListTables(ctx)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, t := range tables {
		cols, err := e.TableColumns(ctx, t.Schema, t.Name)
		if err != nil {
			continue
		}
		fmt.Fprintf(&b, "TABLE %s.%s (~%d rows)\n", t.Schema, t.Name, t.RowCount)
		for _, c := range cols {
			fmt.Fprintf(&b, "  - %s %s\n", c.Name, c.DataType)
		}
	}
	return b.String(), nil
}

func (e *Explorer) ExportQuery(ctx context.Context, query, format, path string) error {
	rows, err := e.pool.Query(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()

	fd := rows.FieldDescriptions()
	cols := make([]string, len(fd))
	for i, f := range fd {
		cols[i] = string(f.Name)
	}

	// collect all rows
	var all [][]any
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return err
		}
		row := make([]any, len(vals))
		copy(row, vals)
		all = append(all, row)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	switch format {
	case "csv":
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		w := csv.NewWriter(f)
		if err := w.Write(cols); err != nil {
			return err
		}
		for _, r := range all {
			row := make([]string, len(r))
			for i, v := range r {
				row[i] = formatValue(v)
			}
			if err := w.Write(row); err != nil {
				return err
			}
		}
		w.Flush()
		return w.Error()
	case "json":
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		var arr []map[string]any
		for _, r := range all {
			row := make(map[string]any, len(cols))
			for i, v := range r {
				row[cols[i]] = formatValueAny(v)
			}
			arr = append(arr, row)
		}
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		return enc.Encode(arr)
	default:
		return fmt.Errorf("unsupported format: %s", format)
	}
}

func tableRef(schema, table string) string {
	// Quote both identifiers safely
	return fmt.Sprintf("\"%s\".\"%s\"", strings.ReplaceAll(schema, "\"", "\"\""), strings.ReplaceAll(table, "\"", "\"\""))
}

func formatValue(v any) string {
	switch val := v.(type) {
	case []byte:
		return fmt.Sprintf("<%d bytes>", len(val))
	case time.Time:
		return val.UTC().Format(time.RFC3339)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", val)
	}
}

func formatValueAny(v any) any {
	switch val := v.(type) {
	case []byte:
		return fmt.Sprintf("<%d bytes>", len(val))
	case time.Time:
		return val.UTC().Format(time.RFC3339)
	case nil:
		return nil
	default:
		return fmt.Sprintf("%v", val)
	}
}

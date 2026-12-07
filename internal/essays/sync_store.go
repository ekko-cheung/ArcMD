package essays

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type syncTable struct {
	name, definition string
	columns          []string
}

var syncTables = []syncTable{
	{"notebook", "id TEXT PRIMARY KEY, parent_id TEXT, name TEXT NOT NULL, sort_order INTEGER NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL, deleted_at INTEGER, mtime INTEGER NOT NULL, icon TEXT",
		strings.Fields("id parent_id name sort_order created_at updated_at deleted_at mtime icon")},
	{"status", "id TEXT PRIMARY KEY, name TEXT NOT NULL, color TEXT NOT NULL, sort_order INTEGER NOT NULL, is_default INTEGER NOT NULL, deleted_at INTEGER, mtime INTEGER NOT NULL, icon TEXT",
		strings.Fields("id name color sort_order is_default deleted_at mtime icon")},
	{"tag", "id TEXT PRIMARY KEY, name TEXT NOT NULL, color TEXT NOT NULL, deleted_at INTEGER, mtime INTEGER NOT NULL",
		strings.Fields("id name color deleted_at mtime")},
	{"note", "id TEXT PRIMARY KEY, notebook_id TEXT NOT NULL, title TEXT NOT NULL, body_md TEXT NOT NULL, status_id TEXT, tag_ids TEXT NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL, deleted_at INTEGER, mtime INTEGER NOT NULL, pinned INTEGER NOT NULL DEFAULT 0 CHECK (pinned IN (0, 1))",
		strings.Fields("id notebook_id title body_md status_id tag_ids created_at updated_at deleted_at mtime pinned")},
}

func (t syncTable) remote() string { return "sync_" + t.name }
func (t syncTable) cursor() string { return "cursor_" + t.remote() }
func (t syncTable) tombstones() bool {
	return t.name == "status" || t.name == "tag"
}

type syncRow map[string]any

func (r syncRow) args(columns []string) []any {
	args := make([]any, len(columns))
	for i, column := range columns {
		args[i] = r[column]
	}
	return args
}

func (r syncRow) text(column string) string {
	text, _ := r[column].(string)
	return text
}

func (r syncRow) integer(column string) (int64, error) {
	switch value := r[column].(type) {
	case int64:
		return value, nil
	case json.Number:
		return value.Int64()
	default:
		return 0, fmt.Errorf("invalid %s in sync row %q", column, r.text("id"))
	}
}

type syncChange struct {
	table     syncTable
	row       syncRow
	tombstone bool
}

type syncDB interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func syncState(ctx context.Context, db syncDB, key string) (string, error) {
	var value string
	err := db.QueryRowContext(ctx, "SELECT value FROM sync_state WHERE key = ?", key).Scan(&value)
	if err == sql.ErrNoRows {
		err = nil
	}
	return value, err
}

func setSyncState(ctx context.Context, db syncDB, key, value string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO sync_state (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *store) syncIdentity(ctx context.Context, identity string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	existing, err := syncState(ctx, tx, "remote")
	if err != nil {
		return err
	}
	if existing != identity {
		if _, err := tx.ExecContext(ctx, "DELETE FROM sync_state WHERE key GLOB 'cursor_*'"); err != nil {
			return err
		}
		for _, table := range []string{"notebook", "status", "tag", "note", "sync_tombstone"} {
			if _, err := tx.ExecContext(ctx, "UPDATE "+table+" SET dirty = 1 WHERE dirty = 0"); err != nil {
				return err
			}
		}
		if err := setSyncState(ctx, tx, "remote", identity); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *store) pendingChanges(ctx context.Context) ([]syncChange, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var changes []syncChange
	for _, table := range syncTables {
		columns := slices.Clone(table.columns)
		for i, column := range columns {
			switch {
			case column == "deleted_at" && table.tombstones():
				columns[i] = "NULL"
			case column == "tag_ids":
				columns[i] = "(SELECT json_group_array(tag_id) FROM (SELECT tag_id FROM note_tag WHERE note_id = note.id ORDER BY tag_id))"
			}
		}
		query := "SELECT " + strings.Join(columns, ", ") + " FROM " + table.name + " WHERE dirty = 1 ORDER BY mtime, id LIMIT 50"
		rows, err := tx.QueryContext(ctx, query)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			values := make([]any, len(columns))
			pointers := make([]any, len(columns))
			for i := range pointers {
				pointers[i] = &values[i]
			}
			if err := rows.Scan(pointers...); err != nil {
				rows.Close()
				return nil, err
			}
			row := make(syncRow, len(columns))
			for i, c := range table.columns {
				row[c] = values[i]
			}
			changes = append(changes, syncChange{table: table, row: row})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if table.tombstones() {
			rows, err := tx.QueryContext(ctx, "SELECT id, mtime FROM sync_tombstone WHERE tbl = ? AND dirty = 1 LIMIT 50", table.name)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var id string
				var mtime int64
				if err := rows.Scan(&id, &mtime); err != nil {
					rows.Close()
					return nil, err
				}
				row := syncRow{"id": id, "mtime": mtime, "deleted_at": mtime,
					"name": "", "color": "#888888", "sort_order": int64(0), "is_default": int64(0)}
				changes = append(changes, syncChange{table: table, row: row, tombstone: true})
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return nil, err
			}
		}
	}
	return changes, tx.Commit()
}

func (s *store) markPushed(ctx context.Context, changes []syncChange) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, change := range changes {
		row := change.row
		query := "UPDATE " + change.table.name + " SET dirty = 0 WHERE id = ? AND mtime = ?"
		args := []any{row["id"], row["mtime"]}
		if change.tombstone {
			query = "UPDATE sync_tombstone SET dirty = 0 WHERE id = ? AND mtime = ? AND tbl = ?"
			args = append(args, change.table.name)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *store) applyRemote(ctx context.Context, incoming map[string][]syncRow, cursors map[string]int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "PRAGMA defer_foreign_keys = ON"); err != nil {
		return err
	}
	for _, table := range syncTables {
		for _, row := range incoming[table.name] {
			if err := applyRemoteRow(ctx, tx, table, row); err != nil {
				return fmt.Errorf("apply %s %q: %w", table.name, row.text("id"), err)
			}
		}
		if err := setSyncState(ctx, tx, table.cursor(), strconv.FormatInt(cursors[table.name], 10)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func applyRemoteRow(ctx context.Context, tx *sql.Tx, table syncTable, row syncRow) error {
	id, mtime := row.text("id"), int64(0)
	version, err := row.integer("mtime")
	if err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, "SELECT max(COALESCE((SELECT mtime FROM "+table.name+
		" WHERE id = ?), -1), COALESCE((SELECT mtime FROM sync_tombstone WHERE tbl = ? AND id = ?), -1))",
		id, table.name, id).Scan(&mtime); err != nil || version <= mtime {
		return err
	}
	cols := slices.Clone(table.columns)
	if table.tombstones() {
		if err := handleRemoteTagOrStatus(ctx, tx, table, row, version); err != nil || row["deleted_at"] != nil {
			return err
		}
		cols = slices.DeleteFunc(cols, func(col string) bool { return col == "deleted_at" })
	}
	if table.name == "note" {
		var known bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM notebook WHERE id = ?)", row["notebook_id"]).Scan(&known); err != nil || !known {
			return err
		}
		if row["status_id"] != nil {
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM status WHERE id = ?)", row["status_id"]).Scan(&known); err != nil {
				return err
			}
			if !known {
				row["status_id"] = nil
			}
		}
		cols = slices.DeleteFunc(cols, func(col string) bool { return col == "tag_ids" })
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO "+table.name+" ("+strings.Join(cols, ", ")+
		", dirty) VALUES ("+placeholders(len(cols))+", 0) ON CONFLICT(id) DO UPDATE SET "+
		columnUpdates(cols, "created_at")+", dirty = 0", row.args(cols)...); err != nil {
		return err
	}
	if table.name == "note" {
		return applyRemoteNoteTags(ctx, tx, row, version)
	}
	return nil
}

func handleRemoteTagOrStatus(ctx context.Context, tx *sql.Tx, table syncTable, row syncRow, version int64) error {
	id := row.text("id")
	if row["deleted_at"] != nil {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table.name+" WHERE id = ?", id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO sync_tombstone (tbl, id, mtime, dirty) VALUES (?, ?, ?, 0)", table.name, id, version)
		return err
	}
	var duplicate string
	err := tx.QueryRowContext(ctx, "SELECT id FROM "+table.name+" WHERE lower(name) = lower(?) AND id != ?", row["name"], id).Scan(&duplicate)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if duplicate != "" {
		query := "UPDATE note SET status_id = ? WHERE status_id = ?"
		if table.name == "tag" {
			query = "UPDATE OR IGNORE note_tag SET tag_id = ? WHERE tag_id = ?"
		}
		if _, err := tx.ExecContext(ctx, query, id, duplicate); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table.name+" WHERE id = ?", duplicate); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM sync_tombstone WHERE tbl = ? AND id IN (?, ?)", table.name, id, duplicate)
	return err
}

func applyRemoteNoteTags(ctx context.Context, tx *sql.Tx, row syncRow, version int64) error {
	var wanted []string
	if err := json.Unmarshal([]byte(row.text("tag_ids")), &wanted); err != nil {
		wanted = nil
	}
	id := row.text("id")
	if _, err := tx.ExecContext(ctx, `DELETE FROM note_tag WHERE note_id = ? AND tag_id NOT IN
		(SELECT value FROM json_each(?) WHERE type = 'text')`, id, jsonStrings(wanted)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO note_tag (note_id, tag_id)
		SELECT ?, tag.id FROM tag JOIN json_each(?) ON tag.id = json_each.value WHERE json_each.type = 'text'`,
		id, jsonStrings(wanted)); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE note SET dirty = 0, mtime = ? WHERE id = ? AND (dirty != 0 OR mtime != ?)", version, id, version)
	return err
}

func jsonStrings(values []string) string {
	if len(values) == 0 {
		return "[]"
	}
	encoded, _ := json.Marshal(values)
	return string(encoded)
}

func placeholders(count int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", count), ", ")
}

func columnUpdates(columns []string, immutable string) string {
	var assignments []string
	for _, col := range columns[1:] {
		if col != immutable {
			assignments = append(assignments, col+" = excluded."+col)
		}
	}
	return strings.Join(assignments, ", ")
}

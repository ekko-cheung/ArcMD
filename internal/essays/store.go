package essays

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

type store struct {
	db *sql.DB
}

var errNoteConflict = errors.New("this note changed elsewhere or was deleted")

type notebook struct {
	id, name string
	parent   sql.NullString
	icon     sql.NullString
}

type note struct {
	id, title, body string
	updatedAt       int64
	pinned          bool
	notebook        string
	status          sql.NullString
	tags            []string
}

type noteSummary struct {
	id, title, snippet string
	pinned             bool
	notebook, status   string
	tags               []string
	updatedAt          int64
	completedTasks     int
	incompleteTasks    int
}

func dataDir() (string, error) {
	if dir := os.Getenv("ESSAYS_DEV_DATA_DIR"); dir != "" {
		return filepath.Abs(dir)
	}
	var dir string
	var err error
	if runtime.GOOS == "windows" {
		dir = os.Getenv("APPDATA")
	} else {
		dir, err = os.UserConfigDir()
	}
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", errors.New("could not locate the Essays data directory")
	}
	return filepath.Join(dir, "com.essays.app"), nil
}

func openStore(dir string) (*store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path, err := filepath.Abs(filepath.Join(dir, "essays.db"))
	if err != nil {
		return nil, err
	}
	path = filepath.ToSlash(path)
	if runtime.GOOS == "windows" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	address := url.URL{Scheme: "file", Path: path}
	address.RawQuery = "_pragma=foreign_keys%281%29&_pragma=busy_timeout%282000%29"
	db, err := sql.Open("sqlite", address.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return &store{db: db}, nil
}

func migrate(db *sql.DB) error {
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 0 || version > len(files) {
		return fmt.Errorf("unsupported Essays database version %d", version)
	}
	for _, file := range files[version:] {
		script, err := migrations.ReadFile("migrations/" + file.Name())
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(script)); err != nil {
			return fmt.Errorf("apply %s: %w", file.Name(), err)
		}
	}
	if version != len(files) {
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", len(files))); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *store) notebooks() ([]notebook, error) {
	rows, err := s.db.Query(`SELECT id, name, parent_id, icon FROM notebook
		WHERE deleted_at IS NULL ORDER BY sort_order, created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []notebook
	for rows.Next() {
		var item notebook
		if err := rows.Scan(&item.id, &item.name, &item.parent, &item.icon); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

type noteFilter struct {
	statuses []string
	noStatus bool
	tags     []string
}

func (s *store) notes(notebookID, search string, descendants bool, filter noteFilter) ([]noteSummary, error) {
	where := []string{"n.deleted_at IS NULL"}
	var args []any
	if notebookID != "" {
		scope := "n.notebook_id = ?"
		if descendants {
			scope = `n.notebook_id IN (WITH RECURSIVE scope(id) AS (
				SELECT ? UNION SELECT n.id FROM notebook n JOIN scope ON n.parent_id = scope.id
				WHERE n.deleted_at IS NULL) SELECT id FROM scope)`
		}
		where = append(where, scope)
		args = append(args, notebookID)
	}
	if len(filter.statuses) != 0 || filter.noStatus {
		where = append(where, `(n.status_id IN (SELECT value FROM json_each(?)) OR (? AND n.status_id IS NULL))`)
		args = append(args, jsonStrings(filter.statuses), filter.noStatus)
	}
	if len(filter.tags) > 0 {
		where = append(where, `(SELECT COUNT(*) FROM note_tag WHERE note_id = n.id AND tag_id IN
			(SELECT value FROM json_each(?))) = ?`)
		args = append(args, jsonStrings(filter.tags), len(filter.tags))
	}
	escape := strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_")
	for _, word := range strings.Fields(search) {
		where = append(where, `(n.title LIKE ? ESCAPE '\' OR n.body_md LIKE ? ESCAPE '\')`)
		pattern := "%" + escape.Replace(word) + "%"
		args = append(args, pattern, pattern)
	}
	rows, err := s.db.Query(`SELECT n.id, n.title, n.body_md, n.pinned,
		n.notebook_id, COALESCE(n.status_id, ''), n.updated_at,
		(SELECT json_group_array(tag_id) FROM note_tag WHERE note_id = n.id),
		CASE WHEN instr(n.body_md, '[ ]') OR instr(n.body_md, '[x]') OR instr(n.body_md, '[X]')
			OR instr(n.body_md, '<') THEN n.body_md ELSE '' END
		FROM note n WHERE `+strings.Join(where, " AND ")+`
		ORDER BY n.pinned DESC, n.updated_at DESC, n.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []noteSummary
	for rows.Next() {
		var item noteSummary
		var tags, taskSource string
		if err := rows.Scan(&item.id, &item.title, &item.snippet, &item.pinned,
			&item.notebook, &item.status, &item.updatedAt, &tags, &taskSource); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(tags), &item.tags); err != nil {
			return nil, err
		}
		item.completedTasks, item.incompleteTasks = editor.CountMarkdownTasks(taskSource)
		item.snippet = notePreview(item.snippet)
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *store) note(id string) (note, error) {
	var item note
	var tags string
	err := s.db.QueryRow(`SELECT id, title, body_md, updated_at, pinned, notebook_id, status_id,
		(SELECT json_group_array(tag_id) FROM note_tag WHERE note_id = note.id) FROM note
		WHERE id = ? AND deleted_at IS NULL`, id).Scan(&item.id, &item.title, &item.body, &item.updatedAt,
		&item.pinned, &item.notebook, &item.status, &tags)
	if err == nil {
		err = json.Unmarshal([]byte(tags), &item.tags)
	}
	return item, err
}

func (s *store) updateNote(previous note, title, body string) (note, error) {
	if title == previous.title && body == previous.body {
		return previous, nil
	}
	now := max(time.Now().UnixMilli(), previous.updatedAt+1)
	result, err := s.db.Exec(`UPDATE note SET title = ?, body_md = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL AND updated_at = ? AND title = ? AND body_md = ?`,
		title, body, now, previous.id, previous.updatedAt, previous.title, previous.body)
	if err != nil {
		return previous, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return previous, err
	}
	if n == 0 {
		return previous, errNoteConflict
	}
	previous.title, previous.body, previous.updatedAt = title, body, now
	return previous, nil
}

func (s *store) createNote(notebookID string) (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	now := time.Now().UnixMilli()
	result, err := s.db.Exec(`INSERT INTO note
		(id, notebook_id, status_id, created_at, updated_at)
		SELECT ?, id, (SELECT id FROM status WHERE id = 'status-active'), ?, ?
		FROM notebook WHERE id = ? AND deleted_at IS NULL`, id.String(), now, now, notebookID)
	if err != nil {
		return "", err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		err = errors.New("the notebook no longer exists")
	}
	return id.String(), err
}

func (s *store) createNotebook(name string) (string, error) {
	return s.insertNotebook(name, "", "")
}

func (s *store) insertNotebook(name, parent, icon string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("enter a notebook name")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	now := time.Now().UnixMilli()
	_, err = s.db.Exec(`INSERT INTO notebook (id, name, sort_order, created_at, updated_at, parent_id, icon)
		SELECT ?, ?, COALESCE(MAX(sort_order) + 1, 0), ?, ?, NULLIF(?, ''), NULLIF(?, '')
		FROM notebook WHERE parent_id IS NULLIF(?, '') AND deleted_at IS NULL`, id.String(), name, now, now, parent, icon, parent)
	return id.String(), err
}

func (s *store) updateNoteDetails(previous note, status, notebookID string, pinned bool, tags []string) (note, error) {
	slices.Sort(tags)
	tags = slices.Compact(tags)
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return previous, err
	}
	defer tx.Rollback()
	now := previous.updatedAt
	wantStatus := sql.NullString{String: status, Valid: status != ""}
	haveTags := slices.Clone(previous.tags)
	slices.Sort(haveTags)
	if wantStatus != previous.status || notebookID != previous.notebook || !slices.Equal(haveTags, tags) {
		now = max(time.Now().UnixMilli(), now+1)
	}
	if now == previous.updatedAt && pinned == previous.pinned {
		return previous, nil
	}
	res, err := tx.Exec(`UPDATE note SET status_id = NULLIF(?, ''), notebook_id = ?, pinned = ?, updated_at = ?
		WHERE id = ? AND updated_at = ? AND pinned = ? AND deleted_at IS NULL
		AND EXISTS (SELECT 1 FROM notebook WHERE id = ? AND deleted_at IS NULL)`,
		status, notebookID, pinned, now, previous.id, previous.updatedAt, previous.pinned, notebookID)
	if err != nil {
		return previous, err
	}
	count, err := res.RowsAffected()
	if err != nil {
		return previous, err
	}
	if count == 0 {
		return previous, errors.New("the note or notebook changed elsewhere")
	}
	if !slices.Equal(haveTags, tags) {
		if _, err := tx.Exec("DELETE FROM note_tag WHERE note_id = ?", previous.id); err != nil {
			return previous, err
		}
		if _, err := tx.Exec("INSERT INTO note_tag(note_id, tag_id) SELECT ?, value FROM json_each(?)",
			previous.id, jsonStrings(tags)); err != nil {
			return previous, err
		}
	}
	if err := tx.Commit(); err != nil {
		return previous, err
	}
	return s.note(previous.id)
}

func (s *store) deleteNote(id string) error {
	_, err := s.db.Exec("UPDATE note SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL", time.Now().UnixMilli(), id)
	return err
}

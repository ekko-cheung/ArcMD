package essays

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestD1SyncBetweenProfiles(t *testing.T) {
	ctx := context.Background()
	source := openTestProfile(t)
	target := openTestProfile(t)
	remote, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	remote.SetMaxOpenConns(1)
	handler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		var body struct{ Batch []d1Statement }
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		data, err := executeTestD1(req.Context(), remote, body.Batch)
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"success": true, "result": data}); err != nil {
			t.Error(err)
		}
	})
	client := d1Client{url: "https://d1.test/query", token: "test-token", http: &http.Client{
		Transport: testD1Transport{handler},
	}}
	nb, err := source.createNotebook("Shared notebook")
	if err != nil {
		t.Fatal(err)
	}
	noteID, err := source.createNote(nb)
	if err != nil {
		t.Fatal(err)
	}
	original, err := source.note(noteID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.updateNote(original, "Draft", "新稿"); err != nil {
		t.Fatal(err)
	}
	if _, err := source.db.Exec("INSERT INTO tag(id, name, color) VALUES ('tag1', 'Draft', '#888888')"); err != nil {
		t.Fatal(err)
	}
	if _, err := source.db.Exec("INSERT INTO note_tag(note_id, tag_id) VALUES (?, 'tag1')", noteID); err != nil {
		t.Fatal(err)
	}
	if err := source.syncWithClient(ctx, client, "account/db"); err != nil {
		t.Fatal(err)
	}
	if err := target.syncWithClient(ctx, client, "account/db"); err != nil {
		t.Fatal(err)
	}
	item, err := target.note(noteID)
	if err != nil || item.body != "新稿" || item.notebook != nb || len(item.tags) != 1 || item.tags[0] != "tag1" {
		t.Fatalf("received %+v, %v", item, err)
	}
	var pending int
	if err := target.db.QueryRow("SELECT dirty FROM note WHERE id = ?", noteID).Scan(&pending); err != nil || pending != 0 {
		t.Fatalf("downloaded note became dirty: %d, %v", pending, err)
	}
	if err := target.deleteLabel(labelDraft{kind: "tag", label: label{id: "tag1"}}); err != nil {
		t.Fatal(err)
	}
	if err := target.syncWithClient(ctx, client, "account/db"); err != nil {
		t.Fatal(err)
	}
	if err := source.syncWithClient(ctx, client, "account/db"); err != nil {
		t.Fatal(err)
	}
	item, err = source.note(noteID)
	if err != nil || len(item.tags) != 0 {
		t.Fatalf("tag deletion did not propagate: %+v, %v", item, err)
	}
}

type testD1Transport struct{ handler http.Handler }

func (d testD1Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	response := httptest.NewRecorder()
	d.handler.ServeHTTP(response, req)
	return response.Result(), nil
}

func openTestProfile(t *testing.T) *store {
	t.Helper()
	s, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.db.Close() })
	return s
}

func executeTestD1(ctx context.Context, db *sql.DB, statements []d1Statement) ([]map[string]any, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var data []map[string]any
	for _, stmt := range statements {
		var result []syncRow
		switch {
		case strings.HasPrefix(stmt.SQL, "SELECT "), strings.HasPrefix(stmt.SQL, "PRAGMA "):
			rows, err := tx.QueryContext(ctx, stmt.SQL, stmt.Params...)
			if err != nil {
				return nil, err
			}
			result, err = readTestD1Rows(rows)
			if err != nil {
				return nil, err
			}
		default:
			if _, err := tx.ExecContext(ctx, stmt.SQL, stmt.Params...); err != nil {
				return nil, fmt.Errorf("%s: %w", stmt.SQL, err)
			}
		}
		data = append(data, map[string]any{"success": true, "results": result})
	}
	return data, tx.Commit()
}

func readTestD1Rows(rows *sql.Rows) ([]syncRow, error) {
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var result []syncRow
	for rows.Next() {
		values, ptrs := make([]any, len(columns)), make([]any, len(columns))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(syncRow)
		for i, col := range columns {
			row[col] = values[i]
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

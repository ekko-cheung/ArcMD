package essays

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

type syncSettings struct {
	Enabled         bool
	AccountID       string
	DatabaseID      string
	APIToken        string
	AutoSync        bool
	IntervalMinutes int
}

type d1Client struct {
	http  *http.Client
	url   string
	token string
}

type d1Statement struct {
	SQL    string `json:"sql"`
	Params []any  `json:"params"`
}

func (d d1Client) batch(ctx context.Context, statements ...d1Statement) ([][]syncRow, error) {
	for i := range statements {
		if statements[i].Params == nil {
			statements[i].Params = []any{}
		}
	}
	payload, err := json.Marshal(struct {
		Batch []d1Statement `json:"batch"`
	}{statements})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+d.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := d.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach Cloudflare: %w", err)
	}
	defer res.Body.Close()
	var data struct {
		Success bool
		Errors  []struct{ Message string }
		Result  []struct {
			Success bool
			Results []syncRow
		}
	}
	decoder := json.NewDecoder(res.Body)
	decoder.UseNumber()
	if err := decoder.Decode(&data); err != nil {
		return nil, fmt.Errorf("unexpected Cloudflare response (HTTP %d): %w", res.StatusCode, err)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 || !data.Success {
		messages := []string{res.Status}
		for _, item := range data.Errors {
			messages = append(messages, item.Message)
		}
		return nil, errors.New("Cloudflare D1: " + strings.Join(messages, ". "))
	}
	if len(data.Result) != len(statements) {
		return nil, errors.New("unexpected number of D1 batch results")
	}
	results := make([][]syncRow, len(data.Result))
	for i, result := range data.Result {
		if !result.Success {
			return nil, fmt.Errorf("Cloudflare D1 batch statement %d failed", i+1)
		}
		results[i] = result.Results
	}
	return results, nil
}

func (d d1Client) ensureSchema(ctx context.Context) error {
	var statements []d1Statement
	for _, table := range syncTables {
		name := table.remote()
		statements = append(statements,
			d1Statement{SQL: "CREATE TABLE IF NOT EXISTS " + name + " (" + table.definition + ", synced_at INTEGER NOT NULL DEFAULT 0)"},
			d1Statement{SQL: "CREATE INDEX IF NOT EXISTS idx_" + name + "_synced ON " + name + "(synced_at, id)"})
	}
	upgrades := []struct{ table, name, definition string }{
		{"sync_notebook", "icon", "TEXT"},
		{"sync_status", "icon", "TEXT"},
		{"sync_note", "pinned", "INTEGER NOT NULL DEFAULT 0 CHECK (pinned IN (0, 1))"},
	}
	offset := len(statements)
	for _, upgrade := range upgrades {
		statements = append(statements, d1Statement{SQL: "PRAGMA table_info(" + upgrade.table + ")"})
	}
	results, err := d.batch(ctx, statements...)
	if err != nil {
		return err
	}
	for i, upgrade := range upgrades {
		hasColumn := func(row syncRow) bool { return row.text("name") == upgrade.name }
		if slices.ContainsFunc(results[offset+i], hasColumn) {
			continue
		}
		_, err := d.batch(ctx, d1Statement{SQL: "ALTER TABLE " + upgrade.table + " ADD COLUMN " + upgrade.name + " " + upgrade.definition})
		if err != nil {
			rechecked, checkErr := d.batch(ctx, d1Statement{SQL: "PRAGMA table_info(" + upgrade.table + ")"})
			if checkErr != nil || !slices.ContainsFunc(rechecked[0], hasColumn) {
				return err
			}
		}
	}
	return nil
}

func (d d1Client) pull(ctx context.Context, table syncTable, cursor int64) ([]syncRow, int64, error) {
	var rows []syncRow
	var after string
	for {
		result, err := d.batch(ctx, d1Statement{
			SQL: "SELECT " + strings.Join(table.columns, ", ") + ", synced_at FROM " + table.remote() +
				" WHERE synced_at > ?1 OR (synced_at = ?1 AND id > ?2) ORDER BY synced_at, id LIMIT 100",
			Params: []any{cursor, after},
		})
		if err != nil {
			return nil, cursor, err
		}
		page := result[0]
		if len(page) > 0 {
			last := page[len(page)-1]
			cursor, err = last.integer("synced_at")
			after = last.text("id")
			if err != nil || after == "" {
				return nil, cursor, errors.New("invalid D1 pagination row")
			}
		}
		rows = append(rows, page...)
		if len(page) < 100 {
			return rows, cursor, nil
		}
	}
}

func (d d1Client) push(ctx context.Context, changes []syncChange) error {
	const now = "CAST((julianday('now') - 2440587.5) * 86400000 AS INTEGER)"
	for group := range slices.Chunk(changes, 25) {
		statements := make([]d1Statement, 0, len(group))
		for _, change := range group {
			table := change.table
			statements = append(statements, d1Statement{
				SQL: "INSERT INTO " + table.remote() + " (" + strings.Join(table.columns, ", ") + ", synced_at) VALUES (" +
					placeholders(len(table.columns)) + ", " + now + ") ON CONFLICT(id) DO UPDATE SET " +
					columnUpdates(table.columns, "") + ", synced_at = " + now + " WHERE excluded.mtime > " + table.remote() + ".mtime",
				Params: change.row.args(table.columns),
			})
		}
		if _, err := d.batch(ctx, statements...); err != nil {
			return err
		}
	}
	return nil
}

func (s *store) sync(ctx context.Context, cfg syncSettings) error {
	if !cfg.Enabled {
		return errors.New("sync is turned off")
	}
	d, err := newD1Client(cfg)
	if err != nil {
		return err
	}
	return s.syncWithClient(ctx, d, cfg.AccountID+"/"+cfg.DatabaseID)
}

func newD1Client(cfg syncSettings) (d1Client, error) {
	if cfg.AccountID == "" || cfg.DatabaseID == "" || cfg.APIToken == "" {
		return d1Client{}, errors.New("fill in the Cloudflare account ID, database ID and API token")
	}
	return d1Client{
		http:  &http.Client{Timeout: 60 * time.Second},
		url:   "https://api.cloudflare.com/client/v4/accounts/" + url.PathEscape(cfg.AccountID) + "/d1/database/" + url.PathEscape(cfg.DatabaseID) + "/query",
		token: cfg.APIToken,
	}, nil
}

func (s *store) syncWithClient(ctx context.Context, d d1Client, identity string) error {
	if err := d.ensureSchema(ctx); err != nil {
		return err
	}
	if err := s.syncIdentity(ctx, identity); err != nil {
		return err
	}
	incoming := make(map[string][]syncRow)
	cursors := make(map[string]int64)
	pullOrder := []syncTable{syncTables[3], syncTables[2], syncTables[1], syncTables[0]}
	for _, table := range pullOrder {
		value, err := syncState(ctx, s.db, table.cursor())
		if err != nil {
			return err
		}
		cursor, _ := strconv.ParseInt(value, 10, 64)
		incoming[table.name], cursors[table.name], err = d.pull(ctx, table, cursor)
		if err != nil {
			return err
		}
	}
	if err := s.applyRemote(ctx, incoming, cursors); err != nil {
		return err
	}
	for range 200 {
		rows, err := s.pendingChanges(ctx)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			break
		}
		if err := d.push(ctx, rows); err != nil {
			return err
		}
		if err := s.markPushed(ctx, rows); err != nil {
			return err
		}
	}
	return setSyncState(ctx, s.db, "last_sync_at", strconv.FormatInt(time.Now().UnixMilli(), 10))
}

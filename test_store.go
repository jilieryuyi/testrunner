package main

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

// testStore persists the latest outcome for each package directory and test function.
type testStore struct {
	db *sql.DB
}

func openTestStore(path string) (*testStore, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA busy_timeout = 5000; PRAGMA journal_mode = WAL;`); err != nil {
		db.Close()
		return nil, fmt.Errorf("configure SQLite: %w", err)
	}
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS test_results (
			path TEXT NOT NULL,
			test_func TEXT NOT NULL,
			pass INTEGER NOT NULL CHECK (pass IN (0, 1)),
			err_msg TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (path, test_func)
		)
	`)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("create test_results table: %w", err)
	}
	return &testStore{db: db}, nil
}

func (s *testStore) close() error {
	return s.db.Close()
}

func (s *testStore) failedFirst(path string, tests []string) ([]string, error) {
	rows, err := s.db.Query(`SELECT test_func FROM test_results WHERE path = ? AND pass = 0`, path)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	failed := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		failed[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var retry, remaining []string
	for _, name := range tests {
		if failed[name] {
			retry = append(retry, name)
		} else {
			remaining = append(remaining, name)
		}
	}
	// parseTestNames already sorts names; keep that order in each group.
	sort.Strings(retry)
	sort.Strings(remaining)
	return append(retry, remaining...), nil
}

func (s *testStore) record(path, testFunc string, passed bool, errMsg string) error {
	pass := 0
	if passed {
		pass = 1
		errMsg = ""
	}
	_, err := s.db.Exec(`
		INSERT INTO test_results (path, test_func, pass, err_msg)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(path, test_func) DO UPDATE SET
			pass = excluded.pass,
			err_msg = excluded.err_msg
	`, path, testFunc, pass, strings.TrimSpace(errMsg))
	return err
}

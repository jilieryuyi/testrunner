package main

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTestStoreRetriesFailuresFirstAndUpdatesResults(t *testing.T) {
	store, err := openTestStore(filepath.Join(t.TempDir(), "test-results.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.close()

	path := filepath.Clean("/project/pkg")
	if err := store.record(path, "TestB", false, "first failure"); err != nil {
		t.Fatal(err)
	}
	if err := store.record(path, "TestD", false, "second failure"); err != nil {
		t.Fatal(err)
	}

	got, err := store.failedFirst(path, []string{"TestA", "TestB", "TestC", "TestD"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"TestB", "TestD", "TestA", "TestC"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("failedFirst() = %#v, want %#v", got, want)
	}

	// A recovered failure is marked as passed and its stale error is cleared.
	if err := store.record(path, "TestB", true, "must be discarded"); err != nil {
		t.Fatal(err)
	}
	got, err = store.failedFirst(path, []string{"TestA", "TestB", "TestC", "TestD"})
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"TestD", "TestA", "TestB", "TestC"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("after recovery failedFirst() = %#v, want %#v", got, want)
	}

	var pass int
	var errMsg string
	if err := store.db.QueryRow(`SELECT pass, err_msg FROM test_results WHERE path = ? AND test_func = ?`, path, "TestB").Scan(&pass, &errMsg); err != nil {
		t.Fatal(err)
	}
	if pass != 1 || errMsg != "" {
		t.Fatalf("recovered row = pass:%d err_msg:%q, want pass:1 err_msg empty", pass, errMsg)
	}

	// The composite primary key must prevent duplicate rows on subsequent runs.
	if err := store.record(path, "TestB", false, "regressed"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM test_results WHERE path = ? AND test_func = ?`, path, "TestB").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("row count = %d, want 1", count)
	}
}

func TestTestStoreSeparatesPackagePaths(t *testing.T) {
	store, err := openTestStore(filepath.Join(t.TempDir(), "test-results.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.close()

	if err := store.record("/project/a", "TestSame", false, "a failed"); err != nil {
		t.Fatal(err)
	}
	if err := store.record("/project/b", "TestSame", true, ""); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM test_results WHERE test_func = ?`, "TestSame").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("rows = %d, want 2", count)
	}
	var _ *sql.DB // Keep the test explicit that storage is backed by database/sql.
}

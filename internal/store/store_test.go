package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestAddAndList(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "dogear.db")
	st, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

	id1, existed, err := st.AddImport(ctx, NewImport{SourceURL: "https://example.com/1"}, t0)
	if err != nil || existed {
		t.Fatalf("first add: id=%d existed=%v err=%v", id1, existed, err)
	}
	id2, _, err := st.AddImport(ctx, NewImport{SourceURL: "https://example.com/2"}, t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	again, existed, err := st.AddImport(ctx, NewImport{SourceURL: "https://example.com/1"}, t0.Add(time.Hour))
	if err != nil || !existed || again != id1 {
		t.Fatalf("duplicate: id=%d existed=%v err=%v, want id %d existed", again, existed, err, id1)
	}

	list, err := st.ListImports(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != id2 || list[1].ID != id1 {
		t.Fatalf("want newest first [%d %d], got %+v", id2, id1, list)
	}
	if !list[1].CreatedAt.Equal(t0) || list[1].Status != Queued || !list[1].QueuedAt.Equal(t0) {
		t.Errorf("row not stored as given: %+v", list[1])
	}

	// Reopening applies no migration twice and keeps the data.
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	list, err = st.ListImports(ctx, 1)
	if err != nil || len(list) != 1 {
		t.Fatalf("after reopen: %v %v", list, err)
	}
}

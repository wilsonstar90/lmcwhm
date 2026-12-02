package audit

import (
	"context"
	"github.com/wilsonstar90/lmcwhm/internal/store"
	"path/filepath"
	"testing"
)

func TestCategoryPagination(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	log := New(st)
	ctx := context.Background()
	log.Record(ctx, "operator", "203.0.113.1", "terminal", "terminal.open", "host")
	log.Record(ctx, "operator", "203.0.113.1", "files", "files.write", "file.txt")
	log.Record(ctx, "operator", "203.0.113.1", "terminal", "terminal.close", "host duration_s=2")
	rows, total, err := log.ListCategory(ctx, 1, 1, "terminal")
	if err != nil || total != 2 || len(rows) != 1 || rows[0].Action != "terminal.open" {
		t.Fatalf("category page: %#v %d %v", rows, total, err)
	}
	rows, total, err = log.ListCategory(ctx, 20, 0, "terminal' OR 1=1 --")
	if err != nil || total != 0 || len(rows) != 0 {
		t.Fatalf("literal category: %#v %d %v", rows, total, err)
	}
	rows, total, err = log.List(ctx, 20, 0)
	if err != nil || total != 3 || len(rows) != 3 {
		t.Fatalf("unfiltered: %#v %d %v", rows, total, err)
	}
}

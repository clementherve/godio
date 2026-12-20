package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/clementherve/godio/internal/pipeline"
)

func session(t *testing.T, root string, at time.Time, title, notes string) *pipeline.Session {
	t.Helper()
	s, err := pipeline.NewSession(root, at)
	if err != nil {
		t.Fatal(err)
	}
	s.Meta.Title, s.Meta.Duration = title, time.Hour
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if notes != "" {
		if err := os.WriteFile(s.Path("notes.md"), []byte(notes), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func mustOpen(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func list(t *testing.T, s *Store, q string) []Session {
	t.Helper()
	out, err := s.List(q)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSyncAndSearch(t *testing.T) {
	root := filepath.Join(t.TempDir(), "sessions")
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	a := session(t, root, at, "Budget", "- [ ] appeler Zoé\n- [x] fait")
	session(t, root, at.Add(time.Hour), "", "")
	if err := os.MkdirAll(filepath.Join(root, "not-a-session"), 0o755); err != nil {
		t.Fatal(err)
	}

	s := mustOpen(t, filepath.Join(t.TempDir(), "i.db"))
	if err := s.Sync(root); err != nil {
		t.Fatal(err)
	}
	all := list(t, s, "")
	if len(all) != 2 || all[1].ID != a.ID() {
		t.Fatalf("list = %+v, want both, newest first", all)
	}
	if got := all[1]; got.State != StateDone || got.Actions != 1 || !got.Started.Equal(at) || got.Duration != time.Hour {
		t.Errorf("row = %+v", got)
	}
	if all[0].State != StateRecorded {
		t.Errorf("state = %q", all[0].State)
	}
	if got := list(t, s, "budget ZOÉ"); len(got) != 1 {
		t.Errorf("search found %d, want 1", len(got))
	}
	if got := list(t, s, "%"); len(got) != 0 {
		t.Errorf("%% acted as a wildcard: %d found", len(got))
	}

	if err := s.AddRun(a, pipeline.Run{Stage: pipeline.StageExtract, Started: at, Model: "opus", Effort: "max", Err: errors.New("boom")}); err != nil {
		t.Fatal(err)
	}
	// A second sync keeps the history of a session that is still there...
	if err := s.Sync(root); err != nil {
		t.Fatal(err)
	}
	runs, err := s.Runs(a.ID())
	if err != nil || len(runs) != 1 || runs[0].Model != "opus" || runs[0].Err == nil {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	// ...and drops one whose folder is gone.
	os.RemoveAll(a.Dir)
	if err := s.Sync(root); err != nil {
		t.Fatal(err)
	}
	if got := list(t, s, ""); len(got) != 1 {
		t.Errorf("%d sessions after deleting one of two", len(got))
	}
	if runs, _ := s.Runs(a.ID()); len(runs) != 0 {
		t.Error("the runs of a deleted session survived it")
	}
}

func TestDamagedFileIsReplaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "i.db")
	if err := os.WriteFile(path, []byte("this is certainly not a database, whatever its name says"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := mustOpen(t, path)
	if got := list(t, s, ""); len(got) != 0 {
		t.Errorf("%d sessions in a new index", len(got))
	}
	if _, err := os.Stat(path + ".damaged"); err != nil {
		t.Error("the damaged file was not kept")
	}
}

func TestNewerSchemaIsLeftAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "i.db")
	s := mustOpen(t, path)
	if _, err := s.db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(path); err == nil {
		t.Fatal("opened an index from the future")
	}
	if _, err := os.Stat(path + ".damaged"); err == nil {
		t.Error("an index from the future was set aside as damaged")
	}
}

func TestTwoProcesses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "i.db")
	root := filepath.Join(t.TempDir(), "sessions")
	a, b := mustOpen(t, path), mustOpen(t, path)
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	done := make(chan error, 2)
	for i, s := range []*Store{a, b} {
		sess := session(t, root, at.Add(time.Duration(i)*time.Hour), "", "")
		go func() {
			var err error
			for j := 0; j < 50 && err == nil; j++ {
				err = s.AddRun(sess, pipeline.Run{Stage: pipeline.StageWrite, Started: at})
			}
			done <- err
		}()
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}

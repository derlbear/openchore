package backup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRestoreSwapRollsBackOnFailure(t *testing.T) {
	root := t.TempDir()
	pending := filepath.Join(root, ".pending")
	if err := os.Mkdir(pending, 0700); err != nil {
		t.Fatal(err)
	}
	j := journal{}
	for _, name := range []string{"database", "photos", "audio"} {
		item := swap{Live: filepath.Join(root, name), New: filepath.Join(root, "new-"+name), Old: filepath.Join(root, "old-"+name), HadOld: true}
		for p, c := range map[string]string{item.Live: "original " + name, item.New: "replacement " + name} {
			if err := os.WriteFile(p, []byte(c), 0600); err != nil {
				t.Fatal(err)
			}
		}
		j.Items = append(j.Items, item)
	}
	s := &Service{Root: root}
	id := randomID()
	err := s.apply(pending, id, j, func(a, b string) error {
		if a == j.Items[1].New {
			return errors.New("simulated media replacement failure")
		}
		return os.Rename(a, b)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range j.Items {
		b, err := os.ReadFile(entry.Live)
		if err != nil || string(b) != "original "+filepath.Base(entry.Live) {
			t.Fatalf("original not restored: %s (%v)", b, err)
		}
	}
	result, err := s.Status(id)
	if err != nil || result.State != "failed" {
		t.Fatalf("result = %+v, %v", result, err)
	}
}

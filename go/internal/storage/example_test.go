package storage_test

import (
	"dsh-lesson/internal/storage"
	"strconv"
	"testing"
)

// This is a host of the same service used by the session cache. The price
// example needs neither a running model nor an account.
func TestBasketDemo(t *testing.T) {
	root := t.TempDir()
	spec := storage.Spec{
		Name: "basket", Version: 1,
		Tables: map[string]storage.Validator{
			"prices": func(v storage.Value) bool { n, err := strconv.Atoi(string(v)); return err == nil && n >= 0 },
		},
	}
	store := storage.NewJSON(root, nil)
	defer store.Close()
	domain, err := store.Domains.Open(spec)
	if err != nil {
		t.Fatal(err)
	}
	store.Domains.Subscribe(func(c storage.Change) {
		v, err := domain.Get(c.Table, c.Key)
		if err != nil || string(v) != string(c.Value) {
			t.Error("通知和回读不一致")
			return
		}
		t.Logf("提交 %s.%s.%s = %s", c.Domain, c.Table, c.Key, v)
	})
	if err := domain.Put("prices", "A", storage.Value("7")); err != nil {
		t.Fatal(err)
	}
	_, err = domain.Update("prices", "A", func(old storage.Value) (storage.Value, error) {
		n, err := strconv.Atoi(string(old))
		if err != nil {
			return nil, err
		}
		return storage.Value(strconv.Itoa(n + 1)), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}

	next := storage.NewJSON(root, nil)
	defer next.Close()
	reopened, err := next.Domains.Open(spec)
	if err != nil {
		t.Fatal(err)
	}
	v, err := reopened.Get("prices", "A")
	if err != nil || string(v) != "8" {
		t.Fatal("重开后应该得到 8")
	}
	t.Logf("重开 A = %s", v)
}

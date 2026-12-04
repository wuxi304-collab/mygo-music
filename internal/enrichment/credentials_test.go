package enrichment

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Provider credentials round-trip through the existing sealed store without plaintext on disk.
func TestCredentialStoreSealsAndPersistsValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	store, err := NewCredentialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	const token = "private-provider-token"
	if err := store.Set("fanart", token); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(token)) {
		t.Fatal("credential file contains plaintext token")
	}
	reloaded, err := NewCredentialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := reloaded.Get("fanart"); !ok || got != token {
		t.Fatalf("credential=%q present=%v", got, ok)
	}
	if err := reloaded.Delete("fanart"); err != nil {
		t.Fatal(err)
	}
	if _, ok := reloaded.Get("fanart"); ok {
		t.Fatal("deleted credential is still present")
	}
}

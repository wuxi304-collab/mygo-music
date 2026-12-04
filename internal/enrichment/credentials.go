package enrichment

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"musme/internal/secret"
)

type CredentialStore struct {
	mu   sync.Mutex
	path string
	keys map[string]string
}

func NewCredentialStore(path string) (*CredentialStore, error) {
	store := &CredentialStore{path: path, keys: make(map[string]string)}
	raw, err := os.ReadFile(path)
	if err == nil {
		plain, _, err := secret.Unseal(raw)
		if err != nil {
			return nil, fmt.Errorf("enrichment: open credentials: %w", err)
		}
		if err := json.Unmarshal(plain, &store.keys); err != nil {
			return nil, fmt.Errorf("enrichment: read credentials: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("enrichment: read credentials: %w", err)
	}
	if store.keys == nil {
		store.keys = make(map[string]string)
	}
	return store, nil
}

func (s *CredentialStore) Get(provider string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.keys[provider]
	return value, ok
}

func (s *CredentialStore) Set(provider, value string) error {
	provider = strings.TrimSpace(provider)
	if provider == "" || strings.TrimSpace(value) == "" {
		return errors.New("enrichment: credential provider and value are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, existed := s.keys[provider]
	s.keys[provider] = value
	if err := s.save(); err != nil {
		if existed {
			s.keys[provider] = previous
		} else {
			delete(s.keys, provider)
		}
		return err
	}
	return nil
}

func (s *CredentialStore) Delete(provider string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, existed := s.keys[provider]
	delete(s.keys, provider)
	if err := s.save(); err != nil {
		if existed {
			s.keys[provider] = previous
		}
		return err
	}
	return nil
}

func (s *CredentialStore) save() error {
	plain, err := json.Marshal(s.keys)
	if err != nil {
		return err
	}
	sealed, err := secret.Seal(plain)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	return writeCacheAtomic(s.path, sealed)
}

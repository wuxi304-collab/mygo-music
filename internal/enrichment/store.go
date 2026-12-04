package enrichment

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

var ErrLocked = errors.New("enrichment: track data is locked")

type stateFile struct {
	Version    int                     `json:"version"`
	Locks      map[string]string       `json:"locks,omitempty"`
	Reviews    map[string]ReviewRecord `json:"reviews,omitempty"`
	Identities map[string]Identity     `json:"identities,omitempty"`
}

type StateStore struct {
	mu   sync.Mutex
	path string
	data stateFile
}

func NewStateStore(path string) (*StateStore, error) {
	store := &StateStore{path: path, data: stateFile{
		Version: 1, Locks: make(map[string]string), Reviews: make(map[string]ReviewRecord), Identities: make(map[string]Identity),
	}}
	raw, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(raw, &store.data); err != nil {
			return nil, fmt.Errorf("enrichment: read state: %w", err)
		}
		if store.data.Version != 1 {
			return nil, fmt.Errorf("enrichment: unsupported state version %d", store.data.Version)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("enrichment: read state: %w", err)
	}
	if store.data.Locks == nil {
		store.data.Locks = make(map[string]string)
	}
	if store.data.Reviews == nil {
		store.data.Reviews = make(map[string]ReviewRecord)
	}
	if store.data.Identities == nil {
		store.data.Identities = make(map[string]Identity)
	}
	return store, nil
}

func ReviewKey(kind Kind, trackID string) string {
	return string(kind) + "\x00" + trackID
}

func answerFingerprint(kind Kind, trackID string, data any, provenance Provenance) (string, error) {
	payload := struct {
		Kind       Kind       `json:"kind"`
		TrackID    string     `json:"trackId"`
		Data       any        `json:"data"`
		Provenance Provenance `json:"provenance"`
	}{kind, trackID, data, provenance}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func (s *StateStore) LockedFingerprint(kind Kind, trackID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Locks[ReviewKey(kind, trackID)]
}

func (s *StateStore) BoundIdentity(trackID string) Identity {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Identities[trackID]
}

func (s *StateStore) Lock(kind Kind, trackID, fingerprint string) error {
	if fingerprint == "" {
		return errors.New("enrichment: empty lock fingerprint")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := ReviewKey(kind, trackID)
	if existing := s.data.Locks[key]; existing != "" && existing != fingerprint {
		return ErrLocked
	}
	previous := s.data.Locks[key]
	previousReview, hadReview := s.data.Reviews[key]
	s.data.Locks[key] = fingerprint
	delete(s.data.Reviews, key)
	if err := s.save(); err != nil {
		if previous == "" {
			delete(s.data.Locks, key)
		} else {
			s.data.Locks[key] = previous
		}
		if hadReview {
			s.data.Reviews[key] = previousReview
		}
		return err
	}
	return nil
}

func (s *StateStore) ClearLock(kind Kind, trackID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := ReviewKey(kind, trackID)
	previous := s.data.Locks[key]
	delete(s.data.Locks, key)
	if err := s.save(); err != nil {
		s.data.Locks[key] = previous
		return err
	}
	return nil
}

func (s *StateStore) PutReview(record ReviewRecord) error {
	if record.Key == "" || record.Key != ReviewKey(record.Kind, record.TrackID) || !json.Valid(record.Data) {
		return errors.New("enrichment: invalid review record")
	}
	if record.CreatedAt.IsZero() {
		record.CreatedAt = time.Now()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, existed := s.data.Reviews[record.Key]
	s.data.Reviews[record.Key] = record
	if err := s.save(); err != nil {
		if existed {
			s.data.Reviews[record.Key] = previous
		} else {
			delete(s.data.Reviews, record.Key)
		}
		return err
	}
	return nil
}

func (s *StateStore) Reviews() []ReviewRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := make([]string, 0, len(s.data.Reviews))
	for key := range s.data.Reviews {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]ReviewRecord, 0, len(keys))
	for _, key := range keys {
		record := s.data.Reviews[key]
		record.Data = append(json.RawMessage(nil), record.Data...)
		out = append(out, record)
	}
	return out
}

func (s *StateStore) ResolveReview(key string, accept bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, ok := s.data.Reviews[key]
	if !ok {
		return errors.New("enrichment: review not found")
	}
	lockKey := ReviewKey(record.Kind, record.TrackID)
	previousLock := s.data.Locks[lockKey]
	var fingerprint string
	var bound Identity
	var previousIdentity Identity
	var hadIdentity bool
	if accept {
		var err error
		fingerprint, err = answerFingerprint(record.Kind, record.TrackID, record.Data, record.Provenance)
		if err != nil {
			return err
		}
		if previousLock != "" && previousLock != fingerprint {
			return ErrLocked
		}
		candidate, err := globalIdentity(record.Candidate)
		if err != nil {
			return err
		}
		previousIdentity, hadIdentity = s.data.Identities[record.TrackID]
		local := previousIdentity
		local.TrackID = record.TrackID
		bound, err = mergeIdentity(local, candidate)
		if err != nil {
			return err
		}
		bound.TrackID = ""
		if bound != (Identity{}) {
			s.data.Identities[record.TrackID] = bound
		}
		s.data.Locks[lockKey] = fingerprint
	}
	delete(s.data.Reviews, key)
	if err := s.save(); err != nil {
		s.data.Reviews[key] = record
		if accept {
			if previousLock == "" {
				delete(s.data.Locks, lockKey)
			} else {
				s.data.Locks[lockKey] = previousLock
			}
			if hadIdentity {
				s.data.Identities[record.TrackID] = previousIdentity
			} else {
				delete(s.data.Identities, record.TrackID)
			}
		}
		return err
	}
	return nil
}

func (s *StateStore) save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	return writeCacheAtomic(s.path, raw)
}

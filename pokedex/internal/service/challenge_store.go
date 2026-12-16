package service

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

const challengeTTL = 5 * time.Minute

type challengeEntry struct {
	data    webauthn.SessionData
	expires time.Time
}

// challengeStore keeps the state of in-flight WebAuthn ceremonies between the
// "begin" and "finish" requests. Entries live for minutes at most, so keeping
// them in memory is fine: a restart only cancels ceremonies in progress.
type challengeStore struct {
	mu      sync.Mutex
	entries map[string]challengeEntry
}

func newChallengeStore() *challengeStore {
	return &challengeStore{entries: make(map[string]challengeEntry)}
}

// put stores the session data and returns the random id used to find it again.
func (s *challengeStore) put(data webauthn.SessionData) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	id := base64.RawURLEncoding.EncodeToString(raw)

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	for key, entry := range s.entries {
		if now.After(entry.expires) {
			delete(s.entries, key)
		}
	}
	s.entries[id] = challengeEntry{data: data, expires: now.Add(challengeTTL)}

	return id, nil
}

// take returns and removes the session data, so a challenge is only ever used once.
func (s *challengeStore) take(id string) (webauthn.SessionData, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[id]
	delete(s.entries, id)

	if !ok || time.Now().After(entry.expires) {
		return webauthn.SessionData{}, false
	}
	return entry.data, true
}

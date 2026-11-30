package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// ReviewResult stores quiz completion score returned by <!--prof-review-->.
type ReviewResult struct {
	Score int `json:"score"`
	Of    int `json:"of"`
}

// Message represents a single chat turn in a session.
type Message struct {
	ID          string        `json:"id"`
	Role        string        `json:"role"` // "user" | "assistant"
	Content     string        `json:"content"`
	Corrections []string      `json:"corrections,omitempty"`
	Review      *ReviewResult `json:"review,omitempty"`
	Timestamp   string        `json:"timestamp"`
}

// Session represents a learning tab/thread persisted for warm startup.
type Session struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	ProfID         string    `json:"profId"`
	ConversationID string    `json:"conversationId,omitempty"`
	Tags           []string  `json:"tags,omitempty"`
	Archived       bool      `json:"archived"`
	CreatedAt      string    `json:"createdAt"`
	UpdatedAt      string    `json:"updatedAt"`
	Messages       []Message `json:"messages"`
}

// SessionStore persists warm sessions in ~/.prof-app/sessions.json.
type SessionStore struct {
	mu       sync.Mutex
	path     string
	sessions []Session
}

// NewSessionStore loads existing sessions from disk for instant warm start.
func NewSessionStore(dataDir string) (*SessionStore, error) {
	p := filepath.Join(dataDir, "sessions.json")
	st := &SessionStore{path: p}
	if data, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(data, &st.sessions)
	}
	return st, nil
}

func (s *SessionStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.sessions, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0o644)
}

// List returns all sessions sorted by most recently updated.
func (s *SessionStore) List() []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Session, len(s.sessions))
	copy(out, s.sessions)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].UpdatedAt > out[j].UpdatedAt
	})
	return out
}

// Get returns a session by ID.
func (s *SessionStore) Get(id string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sess := range s.sessions {
		if sess.ID == id {
			return sess, true
		}
	}
	return Session{}, false
}

// Create creates and persists a new session.
func (s *SessionStore) Create(title, profID string, tags []string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC().Format(time.RFC3339)
	if title == "" {
		title = "New Session"
	}
	if profID == "" {
		profID = "dev"
	}
	sess := Session{
		ID:        fmt.Sprintf("s-%d", time.Now().UnixNano()),
		Title:     title,
		ProfID:    profID,
		Tags:      tags,
		CreatedAt: now,
		UpdatedAt: now,
		Messages:  []Message{},
	}
	s.sessions = append([]Session{sess}, s.sessions...)
	return sess, s.saveLocked()
}

// Upsert updates an existing session or inserts it.
func (s *SessionStore) Upsert(sess Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	for i := range s.sessions {
		if s.sessions[i].ID == sess.ID {
			s.sessions[i] = sess
			return s.saveLocked()
		}
	}
	s.sessions = append([]Session{sess}, s.sessions...)
	return s.saveLocked()
}

// SetArchived toggles a session's archived state.
func (s *SessionStore) SetArchived(id string, archived bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.sessions {
		if s.sessions[i].ID == id {
			s.sessions[i].Archived = archived
			s.sessions[i].UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			return s.saveLocked()
		}
	}
	return nil
}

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
	Score   int    `json:"score"`
	Of      int    `json:"of"`
	Quality string `json:"quality,omitempty"` // "again" | "good" | "easy"
}

// ToolChip records a tool execution summary shown on a message.
type ToolChip struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Kind    string `json:"kind"`
	Status  string `json:"status"`
	Verdict string `json:"verdict,omitempty"`
}

// Message represents a single chat turn or system note in a session.
type Message struct {
	ID          string        `json:"id"`
	Role        string        `json:"role"` // "user" | "assistant" | "note"
	Content     string        `json:"content"`
	Thought     string        `json:"thought,omitempty"`
	Corrections []string      `json:"corrections,omitempty"`
	Tools       []ToolChip    `json:"tools,omitempty"`
	Review      *ReviewResult `json:"review,omitempty"`
	Error       string        `json:"error,omitempty"`
	ForkID      string        `json:"forkId,omitempty"` // present on "moved to its own tab" note
	Timestamp   string        `json:"timestamp"`
}

// Session represents a learning tab/thread persisted for warm startup.
type Session struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	ProfID         string    `json:"profId"`
	ConversationID string    `json:"conversationId,omitempty"`
	Seed           string    `json:"seed,omitempty"`       // carried context for the first turn of a new thread
	Primed         bool      `json:"primed"`               // persona+protocol already sent on this thread
	RouteFrom      string    `json:"routeFrom,omitempty"`  // parent session id (enables "undo fork")
	LessonSlug     string    `json:"lessonSlug,omitempty"` // lesson file this session owns
	Tags           []string  `json:"tags,omitempty"`
	Archived       bool      `json:"archived"`
	CreatedAt      string    `json:"createdAt"`
	UpdatedAt      string    `json:"updatedAt"`
	Messages       []Message `json:"messages"`
}

// SessionMeta stores tab-list metadata in sessions/index.json without message bodies.
type SessionMeta struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	ProfID         string   `json:"profId"`
	ConversationID string   `json:"conversationId,omitempty"`
	Primed         bool     `json:"primed"`
	RouteFrom      string   `json:"routeFrom,omitempty"`
	LessonSlug     string   `json:"lessonSlug,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	Archived       bool     `json:"archived"`
	CreatedAt      string   `json:"createdAt"`
	UpdatedAt      string   `json:"updatedAt"`
}

// SessionStore persists warm sessions across sessions/index.json and sessions/<id>.json.
type SessionStore struct {
	dir        string
	indexPath  string
	legacyPath string

	indexMu  sync.Mutex
	order    []string
	sessions map[string]Session

	locksMu sync.Mutex
	locks   map[string]*sync.Mutex
}

// NewSessionStore loads split session files or migrates legacy sessions.json atomically.
func NewSessionStore(dataDir string) (*SessionStore, error) {
	dir := filepath.Join(dataDir, "sessions")
	st := &SessionStore{
		dir:        dir,
		indexPath:  filepath.Join(dir, "index.json"),
		legacyPath: filepath.Join(dataDir, "sessions.json"),
		sessions:   make(map[string]Session),
		locks:      make(map[string]*sync.Mutex),
	}

	data, err := os.ReadFile(st.indexPath)
	if err == nil {
		var metas []SessionMeta
		if err := json.Unmarshal(data, &metas); err != nil {
			return nil, fmt.Errorf("corrupt %s: %w", st.indexPath, err)
		}
		for _, m := range metas {
			sess, err := st.readSessionFile(m)
			if err != nil {
				return nil, err
			}
			st.order = append(st.order, sess.ID)
			st.sessions[sess.ID] = sess
		}
		return st, nil
	}
	if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read %s: %w", st.indexPath, err)
	}

	// Migrate legacy sessions.json if present (without deleting the legacy file).
	legacyBytes, lerr := os.ReadFile(st.legacyPath)
	if lerr != nil {
		if os.IsNotExist(lerr) {
			return st, nil
		}
		return nil, fmt.Errorf("read %s: %w", st.legacyPath, lerr)
	}

	var legacy []Session
	if err := json.Unmarshal(legacyBytes, &legacy); err != nil {
		return nil, fmt.Errorf("corrupt %s: %w", st.legacyPath, err)
	}
	for _, s := range legacy {
		if s.Messages == nil {
			s.Messages = []Message{}
		}
		st.order = append(st.order, s.ID)
		st.sessions[s.ID] = cloneSession(s)
		if err := st.writeSessionFileLocked(s); err != nil {
			return nil, err
		}
	}
	if err := st.writeIndexLocked(); err != nil {
		return nil, err
	}
	return st, nil
}

func (s *SessionStore) sessionMu(id string) *sync.Mutex {
	s.locksMu.Lock()
	defer s.locksMu.Unlock()
	m, ok := s.locks[id]
	if !ok {
		m = &sync.Mutex{}
		s.locks[id] = m
	}
	return m
}

func (s *SessionStore) sessionFilePath(id string) (string, error) {
	base := filepath.Base(id)
	if base != id || base == "." || base == ".." || base == "" {
		return "", fmt.Errorf("invalid session id %q", id)
	}
	return filepath.Join(s.dir, base+".json"), nil
}

func (s *SessionStore) readSessionFile(meta SessionMeta) (Session, error) {
	p, err := s.sessionFilePath(meta.ID)
	if err != nil {
		return Session{}, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return Session{
				ID:             meta.ID,
				Title:          meta.Title,
				ProfID:         meta.ProfID,
				ConversationID: meta.ConversationID,
				Primed:         meta.Primed,
				RouteFrom:      meta.RouteFrom,
				LessonSlug:     meta.LessonSlug,
				Tags:           append([]string(nil), meta.Tags...),
				Archived:       meta.Archived,
				CreatedAt:      meta.CreatedAt,
				UpdatedAt:      meta.UpdatedAt,
				Messages:       []Message{},
			}, nil
		}
		return Session{}, fmt.Errorf("read %s: %w", p, err)
	}
	var sess Session
	if err := json.Unmarshal(b, &sess); err != nil {
		return Session{}, fmt.Errorf("corrupt %s: %w", p, err)
	}
	if sess.Messages == nil {
		sess.Messages = []Message{}
	}
	return sess, nil
}

func (s *SessionStore) writeSessionFileLocked(sess Session) error {
	p, err := s.sessionFilePath(sess.ID)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(p, b)
}

func (s *SessionStore) writeIndexLocked() error {
	metas := make([]SessionMeta, 0, len(s.order))
	for _, id := range s.order {
		sess, ok := s.sessions[id]
		if !ok {
			continue
		}
		metas = append(metas, SessionMeta{
			ID:             sess.ID,
			Title:          sess.Title,
			ProfID:         sess.ProfID,
			ConversationID: sess.ConversationID,
			Primed:         sess.Primed,
			RouteFrom:      sess.RouteFrom,
			LessonSlug:     sess.LessonSlug,
			Tags:           append([]string(nil), sess.Tags...),
			Archived:       sess.Archived,
			CreatedAt:      sess.CreatedAt,
			UpdatedAt:      sess.UpdatedAt,
		})
	}
	b, err := json.MarshalIndent(metas, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.indexPath, b)
}

func cloneSession(sess Session) Session {
	out := sess
	if sess.Tags != nil {
		out.Tags = append([]string(nil), sess.Tags...)
	}
	if sess.Messages != nil {
		out.Messages = make([]Message, len(sess.Messages))
		for i, m := range sess.Messages {
			cp := m
			if m.Corrections != nil {
				cp.Corrections = append([]string(nil), m.Corrections...)
			}
			if m.Tools != nil {
				cp.Tools = append([]ToolChip(nil), m.Tools...)
			}
			if m.Review != nil {
				r := *m.Review
				cp.Review = &r
			}
			out.Messages[i] = cp
		}
	} else {
		out.Messages = []Message{}
	}
	return out
}

// List returns deep copies of all sessions sorted by most recently updated.
func (s *SessionStore) List() []Session {
	s.indexMu.Lock()
	defer s.indexMu.Unlock()
	out := make([]Session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		out = append(out, cloneSession(sess))
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].UpdatedAt > out[j].UpdatedAt
	})
	return out
}

// Get returns a deep copy of a session by ID.
func (s *SessionStore) Get(id string) (Session, bool) {
	s.indexMu.Lock()
	sess, ok := s.sessions[id]
	s.indexMu.Unlock()
	if !ok {
		return Session{}, false
	}
	return cloneSession(sess), true
}

// Create creates and persists a new session.
func (s *SessionStore) Create(title, profID string, tags []string) (Session, error) {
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
		Tags:      append([]string(nil), tags...),
		CreatedAt: now,
		UpdatedAt: now,
		Messages:  []Message{},
	}

	mu := s.sessionMu(sess.ID)
	mu.Lock()
	defer mu.Unlock()

	if err := s.writeSessionFileLocked(sess); err != nil {
		return Session{}, err
	}

	s.indexMu.Lock()
	s.order = append([]string{sess.ID}, s.order...)
	s.sessions[sess.ID] = cloneSession(sess)
	err := s.writeIndexLocked()
	s.indexMu.Unlock()
	if err != nil {
		return Session{}, err
	}
	return cloneSession(sess), nil
}

// Upsert writes one session file and updates index metadata atomically.
func (s *SessionStore) Upsert(sess Session) error {
	mu := s.sessionMu(sess.ID)
	mu.Lock()
	defer mu.Unlock()

	sess.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if sess.Messages == nil {
		sess.Messages = []Message{}
	}
	cp := cloneSession(sess)
	if err := s.writeSessionFileLocked(cp); err != nil {
		return err
	}

	s.indexMu.Lock()
	if _, exists := s.sessions[cp.ID]; !exists {
		s.order = append([]string{cp.ID}, s.order...)
	}
	s.sessions[cp.ID] = cp
	err := s.writeIndexLocked()
	s.indexMu.Unlock()
	return err
}

// Mutate applies fn under the session's per-session mutex and persists the result.
func (s *SessionStore) Mutate(id string, fn func(*Session) error) (Session, error) {
	mu := s.sessionMu(id)
	mu.Lock()
	defer mu.Unlock()

	s.indexMu.Lock()
	cur, ok := s.sessions[id]
	s.indexMu.Unlock()
	if !ok {
		return Session{}, fmt.Errorf("session %q not found", id)
	}

	cp := cloneSession(cur)
	if err := fn(&cp); err != nil {
		return Session{}, err
	}
	cp.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := s.writeSessionFileLocked(cp); err != nil {
		return Session{}, err
	}

	s.indexMu.Lock()
	s.sessions[id] = cp
	err := s.writeIndexLocked()
	s.indexMu.Unlock()
	if err != nil {
		return Session{}, err
	}
	return cloneSession(cp), nil
}

// SetArchived toggles a session's archived state.
func (s *SessionStore) SetArchived(id string, archived bool) error {
	_, err := s.Mutate(id, func(sess *Session) error {
		sess.Archived = archived
		return nil
	})
	return err
}

// MarkAllThreadsNotLive clears backend live priming so threads reload lazily after restart.
func (s *SessionStore) MarkAllThreadsNotLive() error {
	s.indexMu.Lock()
	ids := append([]string(nil), s.order...)
	s.indexMu.Unlock()
	for _, id := range ids {
		if _, err := s.Mutate(id, func(sess *Session) error {
			sess.Primed = false
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// AgentModel describes a fallback model preset for an ACP agent.
type AgentModel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Agent defines an ACP CLI backend configuration persisted in ~/.prof-app/agents.json.
type Agent struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Description    string            `json:"description,omitempty"`
	Command        string            `json:"command"`
	Args           []string          `json:"args"`
	Env            map[string]string `json:"env,omitempty"`
	ModelsCommand  string            `json:"modelsCommand,omitempty"`
	ModelsArgs     []string          `json:"modelsArgs,omitempty"`
	EffortConfigID string            `json:"effortConfigId,omitempty"`
	Presets        []AgentModel      `json:"presets,omitempty"`
}

func defaultAgents() []Agent {
	return []Agent{
		{
			ID:             "agy",
			Name:           "Antigravity",
			Description:    "Google Antigravity CLI via ACP (agy acp --sandbox)",
			Command:        "agy",
			Args:           []string{"acp", "--sandbox", "--disable-telemetry"},
			ModelsCommand:  "agy",
			ModelsArgs:     []string{"models"},
			EffortConfigID: "reasoning_effort",
			Presets: []AgentModel{
				{ID: "gemini-4-hydrogen-high", Name: "Gemini 4 Hydrogen (High)"},
				{ID: "gemini-4-hydrogen-medium", Name: "Gemini 4 Hydrogen (Medium)"},
				{ID: "gemini-3.8-flash-high", Name: "Gemini 3.8 Flash (High)"},
				{ID: "claude-sonnet-4-6", Name: "Claude Sonnet 4.6 (Thinking)"},
				{ID: "claude-opus-4-6-thinking", Name: "Claude Opus 4.6 (Thinking)"},
			},
		},
		{
			ID:             "claude",
			Name:           "Claude Code (ACP)",
			Description:    "Claude Code via claude-code-acp / @agentclientprotocol/claude-agent-acp",
			Command:        "claude-code-acp",
			Args:           []string{},
			EffortConfigID: "reasoning_effort",
			Presets: []AgentModel{
				{ID: "sonnet", Name: "Claude Sonnet (Latest)"},
				{ID: "opus", Name: "Claude Opus (Latest)"},
				{ID: "haiku", Name: "Claude Haiku (Latest)"},
			},
		},
		{
			ID:             "copilot",
			Name:           "GitHub Copilot",
			Description:    "GitHub Copilot CLI via ACP (copilot --acp)",
			Command:        "copilot",
			Args:           []string{"--acp"},
			EffortConfigID: "reasoning_effort",
		},
		{
			ID:            "gemini",
			Name:          "Gemini CLI",
			Description:   "Google Gemini CLI via ACP (gemini --acp --sandbox)",
			Command:       "gemini",
			Args:          []string{"--acp", "--sandbox"},
			ModelsCommand: "gemini",
			ModelsArgs:    []string{"--list-models"},
		},
	}
}

// AgentStore manages ACP agent configurations in ~/.prof-app/agents.json.
type AgentStore struct {
	mu     sync.RWMutex
	path   string
	agents []Agent
}

// NewAgentStore loads or seeds ~/.prof-app/agents.json.
func NewAgentStore(dataDir string) (*AgentStore, error) {
	p := filepath.Join(dataDir, "agents.json")
	s := &AgentStore{path: p}
	if err := s.loadOrSeed(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *AgentStore) loadOrSeed() error {
	data, err := os.ReadFile(s.path)
	if err == nil {
		var loaded []Agent
		if err := json.Unmarshal(data, &loaded); err != nil {
			return fmt.Errorf("corrupt %s: %w", s.path, err)
		}
		if len(loaded) > 0 {
			s.agents = loaded
			if s.mergeMissingDefaults() {
				if err := s.saveLocked(); err != nil {
					return err
				}
			}
			return nil
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("read %s: %w", s.path, err)
	}

	s.agents = defaultAgents()
	return s.saveLocked()
}

// Reload re-reads agents.json from disk without losing existing state on error.
func (s *AgentStore) Reload() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			s.mu.Lock()
			s.agents = defaultAgents()
			err = s.saveLocked()
			s.mu.Unlock()
			return err
		}
		return fmt.Errorf("read %s: %w", s.path, err)
	}
	var loaded []Agent
	if err := json.Unmarshal(data, &loaded); err != nil {
		return fmt.Errorf("corrupt %s: %w", s.path, err)
	}
	if len(loaded) == 0 {
		return fmt.Errorf("%s contains no agents", s.path)
	}
	s.mu.Lock()
	s.agents = loaded
	s.mu.Unlock()
	return nil
}

func (s *AgentStore) mergeMissingDefaults() bool {
	changed := false
	for _, def := range defaultAgents() {
		if !s.hasLocked(def.ID) {
			s.agents = append(s.agents, def)
			changed = true
		}
	}
	return changed
}

func (s *AgentStore) hasLocked(id string) bool {
	for _, a := range s.agents {
		if strings.EqualFold(a.ID, id) {
			return true
		}
	}
	return false
}

func (s *AgentStore) saveLocked() error {
	b, err := json.MarshalIndent(s.agents, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.path, b)
}

// Path returns the backing agents.json file path.
func (s *AgentStore) Path() string {
	return s.path
}

// List returns a deep-enough copy of all configured agents.
func (s *AgentStore) List() []Agent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Agent, len(s.agents))
	for i, a := range s.agents {
		out[i] = cloneAgent(a)
	}
	return out
}

// Get finds an agent by ID (case-insensitive).
func (s *AgentStore) Get(id string) (Agent, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.agents {
		if strings.EqualFold(a.ID, id) {
			return cloneAgent(a), true
		}
	}
	return Agent{}, false
}

// First returns the default primary agent (preferring "agy" if present, else index 0).
func (s *AgentStore) First() Agent {
	if a, ok := s.Get("agy"); ok {
		return a
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.agents) > 0 {
		return cloneAgent(s.agents[0])
	}
	return defaultAgents()[0]
}

func cloneAgent(a Agent) Agent {
	if a.Args != nil {
		a.Args = append([]string(nil), a.Args...)
	}
	if a.ModelsArgs != nil {
		a.ModelsArgs = append([]string(nil), a.ModelsArgs...)
	}
	if a.Presets != nil {
		a.Presets = append([]AgentModel(nil), a.Presets...)
	}
	if a.Env != nil {
		envCopy := make(map[string]string, len(a.Env))
		for k, v := range a.Env {
			envCopy[k] = v
		}
		a.Env = envCopy
	}
	return a
}

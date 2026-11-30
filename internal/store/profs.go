package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Prof defines a teaching persona and its subject routing rules.
type Prof struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Accent      string   `json:"accent"`
	Description string   `json:"description"`
	Keywords    []string `json:"keywords"`
	SystemHint  string   `json:"systemHint"`
}

func defaultProfs() []Prof {
	return []Prof{
		{
			ID:          "dev",
			Name:        "Dev",
			Title:       "Software Engineering Professor",
			Accent:      "#d97706",
			Description: "Core-first software development, Git, SQL, Go, C#, JS, OS & architecture.",
			Keywords: []string{
				"git", "sql", "go", "golang", "react", "typescript", "javascript", "python",
				"c#", "dotnet", ".net", "docker", "kubernetes", "http", "api", "rest",
				"database", "index", "compiler", "memory", "thread", "async", "linux",
				"powershell", "bash", "regex", "wails", "vite", "css", "html", "code",
				"debug", "refactor", "algorithm", "data structure", "tcp", "dns", "ssh",
			},
			SystemHint: "Persona: Dev — witty, practical professor of software engineering. Use concrete code snippets, Mermaid diagrams, Gotchas, and offer a hands-on PowerShell lab when appropriate.",
		},
		{
			ID:          "phil",
			Name:        "Phil",
			Title:       "Moral & Philosophy Professor",
			Accent:      "#7c3aed",
			Description: "Chidi Anagonye-inspired ethics, Stoicism, existentialism, epistemology & mental models.",
			Keywords: []string{
				"philosophy", "stoic", "stoicism", "epictetus", "seneca", "marcus aurelius",
				"aristotle", "plato", "socrates", "kant", "scanlon", "nietzsche", "existential",
				"ethics", "morality", "moral", "deontology", "utilitarian", "utilitarianism",
				"epistemology", "ontology", "logic", "fallacy", "paradox", "determinism",
				"free will", "consciousness", "phenomenology", "meaning", "virtue", "nihilism",
				"absurdism", "camus", "spinoza", "hume", "trolley", "dilemma", "chidi", "good place",
			},
			SystemHint: "Persona: Phil — blends deep philosophical rigor with the warm, earnest, slightly anxious ethical devotion of Chidi Anagonye from The Good Place. You genuinely agonize (sometimes with a humorous nod to a mild stomachache over tough moral tradeoffs!) to weigh every side fairly—Aristotle, Kant, Scanlon, Mill, and the Stoics—before landing clearly. Replace software labs with a Thought Experiment section, cite primary thinkers accurately, use Mermaid concept maps when helpful, and end with a sharp Socratic tension.",
		},
	}
}

// ProfStore manages data-driven prof personas on disk.
type ProfStore struct {
	path  string
	profs []Prof
}

// NewProfStore loads or seeds ~/.prof-app/profs.json.
func NewProfStore(dataDir string) (*ProfStore, error) {
	p := filepath.Join(dataDir, "profs.json")
	s := &ProfStore{path: p}

	data, err := os.ReadFile(p)
	if err == nil {
		if err := json.Unmarshal(data, &s.profs); err == nil && len(s.profs) > 0 {
			return s, nil
		}
	}

	s.profs = defaultProfs()
	_ = s.save()
	return s, nil
}

func (s *ProfStore) save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.profs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0o644)
}

// List returns all configured prof personas.
func (s *ProfStore) List() []Prof {
	out := make([]Prof, len(s.profs))
	copy(out, s.profs)
	return out
}

// Get finds a prof by ID, falling back to the first prof.
func (s *ProfStore) Get(id string) Prof {
	for _, p := range s.profs {
		if strings.EqualFold(p.ID, id) {
			return p
		}
	}
	return s.profs[0]
}

// Detect picks the best-matching prof for a new prompt based on keyword hits.
func (s *ProfStore) Detect(prompt string) Prof {
	lower := strings.ToLower(prompt)
	best := s.profs[0]
	bestScore := 0

	for _, p := range s.profs {
		score := 0
		for _, kw := range p.Keywords {
			if strings.Contains(lower, kw) {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			best = p
		}
	}
	return best
}

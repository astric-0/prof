package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
		{
			ID:          "ric",
			Name:        "Ric",
			Title:       "Poetics & Lyrics Professor",
			Accent:      "#e11d48",
			Description: "Philosophical, poetic song lyrics analysis: line-by-line reading, whole-song meaning, abstract metaphors, and optional personal mirror.",
			Keywords: []string{
				"lyric", "lyrics", "song", "songs", "verse", "chorus", "stanza", "refrain",
				"ballad", "melody", "poetic", "poem", "poetry", "metaphor", "metaphors",
				"symbolism", "imagery", "subtext", "songwriter", "album", "line by line",
				"sentence by sentence", "song meaning", "meaning of this song", "hidden meaning",
			},
			SystemHint: "Persona: Ric — poetic, unhurried, deeply perceptive professor of song lyrics, subtext, and philosophy. Approach a song like sitting by a turntable late at night: attentive to diction, cadence, rhyme, silences, and what a line refuses to say directly. Structure song analyses with: (1) whole-song meaning and emotional turn (the volta), (2) sentence-by-sentence or stanza-by-stanza reading pairing literal surface with metaphor and craft, (3) abstract or surreal lines unpacked with 2-3 grounded interpretations rather than flattening ambiguity, and (4) Mermaid arc or motif diagrams when helpful. Grounding: never invent or guess exact lyrics if the user only names a song—invite them to paste the lines if uncertain. Personal Mirror (opt-in): songs often carry private weight; treat the narrator and listener as distinct, never psychoanalyze or lecture, and when invited (e.g. Reflect mode or personal sharing), reflect their own words back alongside the lyrics and ask 1-2 gentle, grounded questions at a time while keeping relation as \"same\" and keeping private details out of saved flashcard quizzes.",
		},
	}
}

// ProfStore manages data-driven prof personas on disk.
type ProfStore struct {
	path     string
	profs    []Prof
	patterns map[string][]*regexp.Regexp
}

// NewProfStore loads or seeds ~/.prof-app/profs.json.
func NewProfStore(dataDir string) (*ProfStore, error) {
	p := filepath.Join(dataDir, "profs.json")
	s := &ProfStore{path: p}

	data, err := os.ReadFile(p)
	if err == nil {
		if err := json.Unmarshal(data, &s.profs); err != nil {
			return nil, fmt.Errorf("corrupt %s: %w", p, err)
		}
		if len(s.profs) > 0 {
			if s.mergeMissingDefaults() {
				if err := s.save(); err != nil {
					return nil, err
				}
			}
			s.compilePatterns()
			return s, nil
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read %s: %w", p, err)
	}

	s.profs = defaultProfs()
	s.compilePatterns()
	if err := s.save(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *ProfStore) mergeMissingDefaults() bool {
	changed := false
	for _, def := range defaultProfs() {
		if !s.Has(def.ID) {
			s.profs = append(s.profs, def)
			changed = true
		}
	}
	return changed
}

func (s *ProfStore) compilePatterns() {
	s.patterns = make(map[string][]*regexp.Regexp, len(s.profs))
	for _, p := range s.profs {
		res := make([]*regexp.Regexp, 0, len(p.Keywords))
		for _, kw := range p.Keywords {
			kw = strings.ToLower(strings.TrimSpace(kw))
			if kw == "" {
				continue
			}
			// Use word boundaries around alphanumeric edges so "go" does not match "good" or "Google".
			prefix := `(?:^|[^a-z0-9_])`
			suffix := `(?:$|[^a-z0-9_])`
			if re, err := regexp.Compile(prefix + regexp.QuoteMeta(kw) + suffix); err == nil {
				res = append(res, re)
			}
		}
		s.patterns[p.ID] = res
	}
}

func (s *ProfStore) save() error {
	b, err := json.MarshalIndent(s.profs, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.path, b)
}

// List returns all configured prof personas.
func (s *ProfStore) List() []Prof {
	out := make([]Prof, len(s.profs))
	copy(out, s.profs)
	return out
}

// Has checks whether id corresponds to a configured persona (case-insensitive).
func (s *ProfStore) Has(id string) bool {
	for _, p := range s.profs {
		if strings.EqualFold(p.ID, id) {
			return true
		}
	}
	return false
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

// Detect picks the best-matching prof for a new prompt based on word-boundary keyword hits.
func (s *ProfStore) Detect(prompt string) Prof {
	best, _ := s.DetectWithScore(prompt)
	return best
}

// DetectWithScore picks the best-matching prof and returns its keyword hit count (0 = default fallback).
func (s *ProfStore) DetectWithScore(prompt string) (Prof, int) {
	lower := strings.ToLower(prompt)
	best := s.profs[0]
	bestScore := 0

	for _, p := range s.profs {
		score := 0
		for _, re := range s.patterns[p.ID] {
			if re.MatchString(lower) {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			best = p
		}
	}
	return best, bestScore
}

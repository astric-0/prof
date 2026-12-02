package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var reviewLadder = []int{1, 3, 7, 16, 35, 90, 180}

// GradeRecord records a single spaced-repetition grading event.
type GradeRecord struct {
	Date       string `json:"date"`
	Quality    string `json:"quality"` // "again" | "good" | "easy"
	Score      int    `json:"score,omitempty"`
	Of         int    `json:"of,omitempty"`
	Source     string `json:"source,omitempty"`
	StepBefore int    `json:"stepBefore,omitempty"`
}

// Review tracks spaced-repetition state for one lesson slug in reviews.json.
type Review struct {
	Step    int           `json:"step"`
	Next    string        `json:"next"` // YYYY-MM-DD
	History []GradeRecord `json:"history"`
}

// Lesson represents a saved markdown lesson note.
type Lesson struct {
	Slug       string   `json:"slug"`
	Title      string   `json:"title"`
	Tags       []string `json:"tags"`
	Created    string   `json:"created"`
	Summary    string   `json:"summary"`
	NextReview string   `json:"nextReview,omitempty"`
	Due        bool     `json:"due"`
	FilePath   string   `json:"filePath"`
}

// LessonStore manages lesson markdown files, reviews.json, and INDEX.md.
type LessonStore struct {
	mu          sync.Mutex
	root        string
	reviewsPath string
	reviews     map[string]Review
	nowFn       func() time.Time
}

// NewLessonStore creates a LessonStore rooted at root and loads reviews.json from dataDir.
func NewLessonStore(root, dataDir string) (*LessonStore, error) {
	reviewsPath := filepath.Join(dataDir, "reviews.json")
	st := &LessonStore{
		root:        root,
		reviewsPath: reviewsPath,
		reviews:     make(map[string]Review),
		nowFn:       time.Now,
	}
	if dataDir != "" {
		b, err := os.ReadFile(reviewsPath)
		if err == nil {
			if err := json.Unmarshal(b, &st.reviews); err != nil {
				return nil, fmt.Errorf("corrupt %s: %w", reviewsPath, err)
			}
		} else if !os.IsNotExist(err) {
			return nil, fmt.Errorf("read %s: %w", reviewsPath, err)
		}
	}
	return st, nil
}

// Root returns the lessons directory path.
func (l *LessonStore) Root() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.root
}

// SetRoot updates the lessons directory path at runtime.
func (l *LessonStore) SetRoot(root string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if strings.TrimSpace(root) != "" {
		l.root = strings.TrimSpace(root)
	}
}

func (l *LessonStore) path(slug string) (string, error) {
	base := filepath.Base(slug)
	if base != slug || base == "." || base == ".." || base == "" {
		return "", fmt.Errorf("invalid lesson slug %q", slug)
	}
	return filepath.Join(l.root, base+".md"), nil
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func toSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = slugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "lesson"
	}
	return s
}

func parseFrontmatter(content string) (title, created, summary string, tags []string) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return "", "", "", nil
	}
	for _, line := range lines[1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" {
			break
		}
		if idx := strings.Index(trimmed, ":"); idx > 0 {
			k := strings.TrimSpace(trimmed[:idx])
			v := strings.TrimSpace(trimmed[idx+1:])
			v = strings.Trim(v, `"'`)
			switch k {
			case "title":
				title = v
			case "created":
				created = v
			case "summary":
				summary = v
			case "tags":
				v = strings.Trim(v, "[]")
				for _, t := range strings.Split(v, ",") {
					t = strings.TrimSpace(strings.Trim(t, `"'`))
					if t != "" {
						tags = append(tags, t)
					}
				}
			}
		}
	}
	return
}

func (l *LessonStore) saveReviewsLocked() error {
	if l.reviewsPath == "" {
		return nil
	}
	b, err := json.MarshalIndent(l.reviews, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(l.reviewsPath, b)
}

func (l *LessonStore) todayStr() string {
	return l.nowFn().Format("2006-01-02")
}

// List returns all saved lessons sorted with due reviews first, then newest-first.
func (l *LessonStore) List() ([]Lesson, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.listLocked()
}

func (l *LessonStore) listLocked() ([]Lesson, error) {
	if err := os.MkdirAll(l.root, 0o755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(l.root)
	if err != nil {
		return nil, err
	}
	today := l.todayStr()
	var lessons []Lesson
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") || strings.EqualFold(e.Name(), "INDEX.md") {
			continue
		}
		full := filepath.Join(l.root, e.Name())
		b, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		title, created, summary, tags := parseFrontmatter(string(b))
		slug := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		if title == "" {
			title = slug
		}
		rev := l.reviews[slug]
		due := rev.Next != "" && rev.Next <= today
		lessons = append(lessons, Lesson{
			Slug:       slug,
			Title:      title,
			Tags:       tags,
			Created:    created,
			Summary:    summary,
			NextReview: rev.Next,
			Due:        due,
			FilePath:   full,
		})
	}
	sort.SliceStable(lessons, func(i, j int) bool {
		if lessons[i].Due != lessons[j].Due {
			return lessons[i].Due
		}
		return lessons[i].Created > lessons[j].Created
	})
	return lessons, nil
}

// Read returns the markdown content of a saved lesson after validating the slug.
func (l *LessonStore) Read(slug string) (string, error) {
	l.mu.Lock()
	full, err := l.path(slug)
	l.mu.Unlock()
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(full)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Save writes a new lesson file (never overwriting existing files) and rebuilds INDEX.md.
func (l *LessonStore) Save(rawMarkdown string) (Lesson, error) {
	return l.SaveForSession(rawMarkdown, "")
}

// SaveForSession updates ownedSlug if provided, or allocates a fresh unique slug, then schedules spaced repetition.
func (l *LessonStore) SaveForSession(rawMarkdown, ownedSlug string) (Lesson, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if err := os.MkdirAll(l.root, 0o755); err != nil {
		return Lesson{}, err
	}
	title, created, summary, tags := parseFrontmatter(rawMarkdown)
	if title == "" {
		title = "Lesson " + l.todayStr()
	}
	if created == "" {
		created = l.todayStr()
	}

	var slug string
	var target string
	if ownedSlug != "" {
		p, err := l.path(ownedSlug)
		if err != nil {
			return Lesson{}, err
		}
		slug = ownedSlug
		target = p
	} else {
		baseSlug := toSlug(title)
		slug = baseSlug
		for n := 2; ; n++ {
			candidate, err := l.path(slug)
			if err != nil {
				return Lesson{}, err
			}
			if _, err := os.Stat(candidate); os.IsNotExist(err) {
				target = candidate
				break
			}
			slug = fmt.Sprintf("%s-%d", baseSlug, n)
		}
	}

	if err := writeAtomic(target, []byte(strings.TrimSpace(rawMarkdown)+"\n")); err != nil {
		return Lesson{}, err
	}

	// First save schedules tomorrow; existing reviews keep their schedule.
	rev, exists := l.reviews[slug]
	if !exists || rev.Next == "" {
		rev = Review{
			Step: 0,
			Next: l.nowFn().AddDate(0, 0, reviewLadder[0]).Format("2006-01-02"),
		}
		l.reviews[slug] = rev
		if err := l.saveReviewsLocked(); err != nil {
			return Lesson{}, err
		}
	}

	if err := l.rebuildIndexLocked(); err != nil {
		return Lesson{}, err
	}

	today := l.todayStr()
	return Lesson{
		Slug:       slug,
		Title:      title,
		Tags:       tags,
		Created:    created,
		Summary:    summary,
		NextReview: rev.Next,
		Due:        rev.Next != "" && rev.Next <= today,
		FilePath:   target,
	}, nil
}

// AutoQuality converts a quiz score into a spaced-repetition grade.
func AutoQuality(score, of int) string {
	if of <= 0 {
		return "again"
	}
	ratio := float64(score) / float64(of)
	switch {
	case ratio >= 0.9:
		return "easy"
	case ratio >= 0.6:
		return "good"
	default:
		return "again"
	}
}

// Grade advances or resets a lesson's spaced-repetition schedule and rebuilds INDEX.md.
// Grading from the same non-empty source (review session ID) replaces that session's previous grade instead of stacking.
func (l *LessonStore) Grade(slug, quality string, score, of int, source string) (Review, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if _, err := l.path(slug); err != nil {
		return Review{}, err
	}

	rev := l.reviews[slug]
	if n := len(rev.History); n > 0 && source != "" && rev.History[n-1].Source == source {
		rev.Step = rev.History[n-1].StepBefore
		rev.History = rev.History[:n-1]
	}
	before := rev.Step

	switch strings.ToLower(strings.TrimSpace(quality)) {
	case "easy":
		rev.Step += 2
		quality = "easy"
	case "good":
		rev.Step++
		quality = "good"
	case "again":
		rev.Step = 0
		quality = "again"
	default:
		return Review{}, fmt.Errorf("invalid review quality %q", quality)
	}
	if rev.Step >= len(reviewLadder) {
		rev.Step = len(reviewLadder) - 1
	}

	rev.Next = l.nowFn().AddDate(0, 0, reviewLadder[rev.Step]).Format("2006-01-02")
	rev.History = append(rev.History, GradeRecord{
		Date:       l.todayStr(),
		Quality:    quality,
		Score:      score,
		Of:         of,
		Source:     source,
		StepBefore: before,
	})
	l.reviews[slug] = rev

	if err := l.saveReviewsLocked(); err != nil {
		return Review{}, err
	}
	if err := l.rebuildIndexLocked(); err != nil {
		return Review{}, err
	}
	return rev, nil
}

// RebuildIndex regenerates INDEX.md cleanly from disk.
func (l *LessonStore) RebuildIndex() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.rebuildIndexLocked()
}

func (l *LessonStore) rebuildIndexLocked() error {
	lessons, err := l.listLocked()
	if err != nil {
		return err
	}
	var sb strings.Builder
	sb.WriteString("# Lessons Index\n\n")
	sb.WriteString("| Date | Lesson | Tags | One-liner | Next review |\n")
	sb.WriteString("|---|---|---|---|---|\n")
	for _, ls := range lessons {
		tagStr := strings.Join(ls.Tags, ", ")
		summary := strings.ReplaceAll(ls.Summary, "|", "/")
		nextRev := ls.NextReview
		if nextRev == "" {
			nextRev = "-"
		}
		sb.WriteString(fmt.Sprintf("| %s | [%s](%s.md) | %s | %s | %s |\n",
			ls.Created, ls.Title, ls.Slug, tagStr, summary, nextRev))
	}
	return writeAtomic(filepath.Join(l.root, "INDEX.md"), []byte(sb.String()))
}

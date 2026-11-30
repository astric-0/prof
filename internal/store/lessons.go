package store

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Lesson represents a saved markdown lesson note in C:\Notes\lessons\.
type Lesson struct {
	Slug       string   `json:"slug"`
	Title      string   `json:"title"`
	Tags       []string `json:"tags"`
	Created    string   `json:"created"`
	Summary    string   `json:"summary"`
	NextReview string   `json:"nextReview,omitempty"`
	FilePath   string   `json:"filePath"`
}

// LessonStore manages lesson markdown files and INDEX.md.
type LessonStore struct {
	root string
}

// NewLessonStore creates a LessonStore rooted at C:\Notes\lessons.
func NewLessonStore(root string) *LessonStore {
	return &LessonStore{root: root}
}

// Root returns the lessons directory path.
func (l *LessonStore) Root() string {
	return l.root
}

// SetRoot updates the lessons directory path at runtime.
func (l *LessonStore) SetRoot(root string) {
	if strings.TrimSpace(root) != "" {
		l.root = strings.TrimSpace(root)
	}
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

// List returns all saved lessons sorted newest-first.
func (l *LessonStore) List() ([]Lesson, error) {
	if err := os.MkdirAll(l.root, 0o755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(l.root)
	if err != nil {
		return nil, err
	}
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
		lessons = append(lessons, Lesson{
			Slug:     slug,
			Title:    title,
			Tags:     tags,
			Created:  created,
			Summary:  summary,
			FilePath: full,
		})
	}
	sort.SliceStable(lessons, func(i, j int) bool {
		return lessons[i].Created > lessons[j].Created
	})
	return lessons, nil
}

// Read returns the markdown content of a saved lesson.
func (l *LessonStore) Read(slug string) (string, error) {
	full := filepath.Join(l.root, slug+".md")
	b, err := os.ReadFile(full)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Save writes a lesson note (never overwriting a different lesson) and rebuilds INDEX.md.
func (l *LessonStore) Save(rawMarkdown string) (Lesson, error) {
	if err := os.MkdirAll(l.root, 0o755); err != nil {
		return Lesson{}, err
	}
	title, created, summary, tags := parseFrontmatter(rawMarkdown)
	if title == "" {
		title = "Lesson " + time.Now().Format("2006-01-02")
	}
	if created == "" {
		created = time.Now().Format("2006-01-02")
	}
	baseSlug := toSlug(title)
	slug := baseSlug
	for n := 2; ; n++ {
		candidate := filepath.Join(l.root, slug+".md")
		existing, err := os.ReadFile(candidate)
		if os.IsNotExist(err) {
			break
		}
		if err == nil {
			exTitle, _, _, _ := parseFrontmatter(string(existing))
			if strings.EqualFold(exTitle, title) {
				break
			}
		}
		slug = fmt.Sprintf("%s-%d", baseSlug, n)
	}

	target := filepath.Join(l.root, slug+".md")
	if err := os.WriteFile(target, []byte(strings.TrimSpace(rawMarkdown)+"\n"), 0o644); err != nil {
		return Lesson{}, err
	}

	_ = l.RebuildIndex()
	return Lesson{
		Slug:     slug,
		Title:    title,
		Tags:     tags,
		Created:  created,
		Summary:  summary,
		FilePath: target,
	}, nil
}

// RebuildIndex regenerates C:\Notes\lessons\INDEX.md cleanly from disk.
func (l *LessonStore) RebuildIndex() error {
	lessons, err := l.List()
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
	return os.WriteFile(filepath.Join(l.root, "INDEX.md"), []byte(sb.String()), 0o644)
}

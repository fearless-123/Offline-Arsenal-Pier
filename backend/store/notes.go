package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"pier/model"
)

var noteIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// NoteStore 以纯 Markdown 文件（带 front matter）持久化协作笔记，无需数据库。
type NoteStore struct {
	mu  sync.RWMutex
	dir string
}

// NewNoteStore 创建（并确保存在）笔记目录。
func NewNoteStore(dir string) (*NoteStore, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create notes dir: %w", err)
	}
	return &NoteStore{dir: dir}, nil
}

// Dir 返回笔记目录。
func (s *NoteStore) Dir() string { return s.dir }

// Count 返回笔记数量。
func (s *NoteStore) Count() int {
	items, err := s.List()
	if err != nil {
		return 0
	}
	return len(items)
}

// List 返回所有笔记摘要，按更新时间倒序。
func (s *NoteStore) List() ([]model.NoteSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []model.NoteSummary{}, nil
		}
		return nil, err
	}

	items := make([]model.NoteSummary, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		if !noteIDPattern.MatchString(id) {
			continue
		}
		note, err := s.readUnlocked(id)
		if err != nil {
			continue
		}
		items = append(items, note.ToSummary())
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].UpdatedAt == items[j].UpdatedAt {
			return items[i].Title < items[j].Title
		}
		return items[i].UpdatedAt > items[j].UpdatedAt
	})
	return items, nil
}

// Get 读取单条笔记。
func (s *NoteStore) Get(id string) (model.Note, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.readUnlocked(id)
}

// Create 新建笔记。
func (s *NoteStore) Create(in model.NoteInput, fallbackAuthor string) (model.Note, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id := newNoteID()
	now := time.Now().Format(time.RFC3339)
	author := cleanAuthor(in.Author, fallbackAuthor)
	note := model.Note{
		ID:        id,
		Title:     cleanTitle(in.Title),
		Tags:      cleanTags(in.Tags),
		Author:    author,
		Editor:    author,
		Content:   in.Content,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if note.Title == "" {
		note.Title = "未命名笔记"
	}
	s.fillDerived(&note)
	if err := s.writeUnlocked(note); err != nil {
		return model.Note{}, err
	}
	return note, nil
}

// Update 覆盖更新笔记正文与元数据。
func (s *NoteStore) Update(id string, in model.NoteInput, fallbackAuthor string) (model.Note, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	existing, err := s.readUnlocked(id)
	if err != nil {
		return model.Note{}, err
	}
	note := existing
	note.Title = cleanTitle(in.Title)
	if note.Title == "" {
		note.Title = "未命名笔记"
	}
	note.Content = in.Content
	note.Tags = cleanTags(in.Tags)
	if editor := cleanAuthor(in.Author, fallbackAuthor); editor != "" {
		note.Editor = editor
	}
	note.UpdatedAt = time.Now().Format(time.RFC3339)
	s.fillDerived(&note)
	if err := s.writeUnlocked(note); err != nil {
		return model.Note{}, err
	}
	return note, nil
}

// Delete 删除笔记。
func (s *NoteStore) Delete(id string) error {
	if !noteIDPattern.MatchString(id) {
		return errors.New("invalid note id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.pathFor(id)
	if _, err := os.Stat(path); err != nil {
		return err
	}
	return os.Remove(path)
}

func (s *NoteStore) pathFor(id string) string {
	return filepath.Join(s.dir, id+".md")
}

func (s *NoteStore) readUnlocked(id string) (model.Note, error) {
	if !noteIDPattern.MatchString(id) {
		return model.Note{}, errors.New("invalid note id")
	}
	data, err := os.ReadFile(s.pathFor(id))
	if err != nil {
		if os.IsNotExist(err) {
			return model.Note{}, errors.New("note not found")
		}
		return model.Note{}, err
	}
	note := parseNoteFile(id, data)
	s.fillDerived(&note)
	return note, nil
}

func (s *NoteStore) writeUnlocked(note model.Note) error {
	content := renderNoteFile(note)
	tmp := s.pathFor(note.ID) + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.pathFor(note.ID))
}

func (s *NoteStore) fillDerived(note *model.Note) {
	note.Chars = utf8.RuneCountInString(note.Content)
	note.Lines = strings.Count(note.Content, "\n") + 1
	note.Excerpt = makeExcerpt(note.Content, 140)
}

func parseNoteFile(id string, data []byte) model.Note {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	note := model.Note{ID: id}
	body := text
	if strings.HasPrefix(text, "---\n") {
		rest := text[4:]
		if idx := strings.Index(rest, "\n---\n"); idx >= 0 {
			header := rest[:idx]
			body = rest[idx+len("\n---\n"):]
			for _, line := range strings.Split(header, "\n") {
				key, value, ok := strings.Cut(line, ":")
				if !ok {
					continue
				}
				switch strings.ToLower(strings.TrimSpace(key)) {
				case "title":
					note.Title = strings.TrimSpace(value)
				case "author":
					note.Author = strings.TrimSpace(value)
				case "editor":
					note.Editor = strings.TrimSpace(value)
				case "tags":
					note.Tags = splitTags(value)
				case "created":
					note.CreatedAt = strings.TrimSpace(value)
				case "updated":
					note.UpdatedAt = strings.TrimSpace(value)
				}
			}
		}
	}
	note.Content = strings.TrimPrefix(body, "\n")
	if note.Title == "" {
		note.Title = "未命名笔记"
	}
	return note
}

func renderNoteFile(note model.Note) string {
	var builder strings.Builder
	builder.WriteString("---\n")
	builder.WriteString("title: " + oneLine(note.Title) + "\n")
	if note.Author != "" {
		builder.WriteString("author: " + oneLine(note.Author) + "\n")
	}
	if note.Editor != "" {
		builder.WriteString("editor: " + oneLine(note.Editor) + "\n")
	}
	if len(note.Tags) > 0 {
		builder.WriteString("tags: " + strings.Join(note.Tags, ", ") + "\n")
	}
	builder.WriteString("created: " + note.CreatedAt + "\n")
	builder.WriteString("updated: " + note.UpdatedAt + "\n")
	builder.WriteString("---\n\n")
	builder.WriteString(note.Content)
	if !strings.HasSuffix(note.Content, "\n") {
		builder.WriteString("\n")
	}
	return builder.String()
}

func newNoteID() string {
	buf := make([]byte, 3)
	if _, err := rand.Read(buf); err != nil {
		return time.Now().Format("20060102-150405") + "-000000"
	}
	return time.Now().Format("20060102-150405") + "-" + hex.EncodeToString(buf)
}

func cleanTitle(title string) string {
	return strings.TrimSpace(oneLine(title))
}

func oneLine(text string) string {
	text = strings.ReplaceAll(text, "\r", " ")
	text = strings.ReplaceAll(text, "\n", " ")
	return strings.TrimSpace(text)
}

func cleanAuthor(author, fallback string) string {
	value := oneLine(author)
	if value == "" {
		value = oneLine(fallback)
	}
	if value == "" {
		value = "匿名"
	}
	runes := []rune(value)
	if len(runes) > 32 {
		value = string(runes[:32])
	}
	return value
}

func cleanTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(oneLine(tag))
		tag = strings.TrimPrefix(tag, "#")
		if tag == "" {
			continue
		}
		key := strings.ToLower(tag)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, tag)
		if len(out) >= 12 {
			break
		}
	}
	return out
}

func splitTags(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；'
	})
	return cleanTags(fields)
}

func makeExcerpt(content string, limit int) string {
	text := stripMarkdown(content)
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return string([]rune(text)[:limit]) + "…"
}

func stripMarkdown(content string) string {
	var builder strings.Builder
	inFence := false
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		trimmed = strings.TrimLeft(trimmed, "#> ")
		trimmed = strings.TrimSpace(trimmed)
		if trimmed == "" || trimmed == "---" {
			continue
		}
		builder.WriteString(trimmed)
		builder.WriteString(" ")
	}
	text := builder.String()
	text = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`).ReplaceAllString(text, "")
	text = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`).ReplaceAllString(text, "$1")
	text = strings.ReplaceAll(text, "`", "")
	text = strings.ReplaceAll(text, "**", "")
	text = strings.ReplaceAll(text, "__", "")
	return strings.Join(strings.Fields(text), " ")
}

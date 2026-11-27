package model

// Note 是一条共享的 Markdown 笔记（局域网成员共同可见、可编辑）。
type Note struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Tags      []string `json:"tags"`
	Author    string   `json:"author"`
	Editor    string   `json:"editor"`
	Content   string   `json:"content"`
	Excerpt   string   `json:"excerpt"`
	Chars     int      `json:"chars"`
	Lines     int      `json:"lines"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
}

// NoteSummary 用于列表接口，避免传输完整正文。
type NoteSummary struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Tags      []string `json:"tags"`
	Author    string   `json:"author"`
	Editor    string   `json:"editor"`
	Excerpt   string   `json:"excerpt"`
	Chars     int      `json:"chars"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
}

// NoteInput 是创建/更新笔记的入参。作者字段表示本次操作者昵称。
type NoteInput struct {
	Title         string   `json:"title"`
	Author        string   `json:"author"`
	Tags          []string `json:"tags"`
	Content       string   `json:"content"`
	BaseUpdatedAt string   `json:"base_updated_at"`
}

func (n Note) ToSummary() NoteSummary {
	return NoteSummary{
		ID:        n.ID,
		Title:     n.Title,
		Tags:      append([]string(nil), n.Tags...),
		Author:    n.Author,
		Editor:    n.Editor,
		Excerpt:   n.Excerpt,
		Chars:     n.Chars,
		CreatedAt: n.CreatedAt,
		UpdatedAt: n.UpdatedAt,
	}
}

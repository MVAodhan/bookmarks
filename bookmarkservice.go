package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// Bookmark is a stored bookmark as returned to the frontend.
type Bookmark struct {
	ID          int64    `json:"id"`
	Title       string   `json:"title"`
	URL         string   `json:"url"`
	Description string   `json:"description"`
	Note        string   `json:"note"`
	CoverURL    string   `json:"coverUrl"`
	Highlights  string   `json:"highlights"`
	Favorite    bool     `json:"favorite"`
	Domain      string   `json:"domain"`
	Tags        []string `json:"tags"`
	Collection  string   `json:"collection"`
	CreatedAt   string   `json:"createdAt"`
}

// AddBookmarkOptions are the fields the frontend submits when creating a
// bookmark. Title/URL/tags/collection are the basic fields; the rest are
// optional additional fields and may be nil.
type AddBookmarkOptions struct {
	Title       string   `json:"title"`
	URL         string   `json:"url"`
	Tags        []string `json:"tags"`
	Collection  string   `json:"collection"`
	Description *string  `json:"description"`
	Note        *string  `json:"note"`
	CoverURL    *string  `json:"coverUrl"`
	Highlights  *string  `json:"highlights"`
	Favorite    *bool    `json:"favorite"`
	// SourceFile is the bare name of the markdown file (from the AI source
	// folder) this bookmark was generated from, if any. It is recorded so the
	// file is excluded from future AI generation sources.
	SourceFile *string `json:"sourceFile"`
}

// Collection is a user-created grouping of bookmarks.
type Collection struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

// ImportResult reports the outcome of a CSV import.
type ImportResult struct {
	Imported int64 `json:"imported"`
	Skipped  int64 `json:"skipped"`
	Total    int64 `json:"total"`
}

const bookmarkSchema = `
CREATE TABLE IF NOT EXISTS bookmarks (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	title       TEXT NOT NULL,
	url         TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	note        TEXT NOT NULL DEFAULT '',
	cover_url   TEXT NOT NULL DEFAULT '',
	highlights  TEXT NOT NULL DEFAULT '',
	favorite    NUMERIC NOT NULL DEFAULT 0,
	collection  TEXT NOT NULL DEFAULT 'Unsorted',
	created_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tags (
	id   INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS collections (
	id   INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL COLLATE NOCASE UNIQUE
);

CREATE TABLE IF NOT EXISTS bookmark_tags (
	bookmark_id INTEGER NOT NULL REFERENCES bookmarks(id) ON DELETE CASCADE,
	tag_id      INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
	PRIMARY KEY (bookmark_id, tag_id)
);

-- Markdown files from the AI source folder that have been turned into
-- bookmarks. content_hash is the file's SHA-256 at bookmark time: if the file
-- is later edited the hash no longer matches and it is offered as a source
-- again. Deleting the bookmark removes the row (ON DELETE CASCADE), offering
-- the file again.
CREATE TABLE IF NOT EXISTS source_files (
	file_name    TEXT PRIMARY KEY,
	content_hash TEXT NOT NULL,
	bookmark_id  INTEGER NOT NULL REFERENCES bookmarks(id) ON DELETE CASCADE,
	created_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_bookmarks_created ON bookmarks(created_at);
CREATE INDEX IF NOT EXISTS idx_tags_bookmark ON bookmark_tags(tag_id);
`

// BookmarkService stores bookmarks in a SQLite database under ~/.bookmark.
type BookmarkService struct {
	db *sql.DB
}

// NewBookmarkService opens the database, creating the ~/.bookmark directory and
// the schema (plus first-run sample data) if they don't exist yet.
func NewBookmarkService() (*BookmarkService, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve home directory: %w", err)
	}
	dir := filepath.Join(home, ".bookmark")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create %s: %w", dir, err)
	}

	dsn := "file:" + filepath.Join(dir, "bookmarks.db") +
		"?_busy_timeout=5000&_journal_mode=WAL&_foreign_keys=on"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open bookmarks database: %w", err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open bookmarks database: %w", err)
	}
	if _, err := db.Exec(bookmarkSchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate bookmarks database: %w", err)
	}
	if err := ensureColumns(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate bookmarks database: %w", err)
	}

	s := &BookmarkService{db: db}
	if err := s.seedIfEmpty(); err != nil {
		db.Close()
		return nil, fmt.Errorf("seed bookmarks database: %w", err)
	}
	return s, nil
}

// AddBookmark stores a new bookmark and its tags, returning the created record.
func (s *BookmarkService) AddBookmark(options AddBookmarkOptions) (*Bookmark, error) {
	title := strings.TrimSpace(options.Title)
	rawURL := strings.TrimSpace(options.URL)
	description := derefString(options.Description)
	note := derefString(options.Note)
	coverURL := derefString(options.CoverURL)
	highlights := derefString(options.Highlights)
	favorite := options.Favorite != nil && *options.Favorite

	if rawURL == "" {
		return nil, fmt.Errorf("a URL is required")
	}
	if !strings.Contains(rawURL, "://") {
		rawURL = "https://" + rawURL
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("%q is not a valid URL", options.URL)
	}
	if title == "" {
		title = parsed.Host
	}
	collection := strings.TrimSpace(options.Collection)
	if collection == "" {
		collection = "Unsorted"
	}
	tags := normalizeTags(options.Tags)
	createdAt := time.Now().UTC().Format(time.RFC3339)

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	result, err := tx.Exec(
		`INSERT INTO bookmarks (title, url, description, note, cover_url, highlights, favorite, collection, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		title, rawURL, description, note, coverURL, highlights, favorite, collection, createdAt,
	)
	if err != nil {
		return nil, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}
	for _, tag := range tags {
		tagID, err := ensureTag(tx, tag)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(
			`INSERT INTO bookmark_tags (bookmark_id, tag_id) VALUES (?, ?) ON CONFLICT DO NOTHING`,
			id, tagID,
		); err != nil {
			return nil, err
		}
	}
	if sourceFile := strings.TrimSpace(derefString(options.SourceFile)); sourceFile != "" {
		if err := recordSourceFile(tx, sourceFile, id, createdAt); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &Bookmark{
		ID:          id,
		Title:       title,
		URL:         rawURL,
		Description: description,
		Note:        note,
		CoverURL:    coverURL,
		Highlights:  highlights,
		Favorite:    favorite,
		Domain:      domainOf(rawURL),
		Tags:        tags,
		Collection:  collection,
		CreatedAt:   createdAt,
	}, nil
}

// ListBookmarks returns every bookmark, newest first, with their tag names.
func (s *BookmarkService) ListBookmarks() ([]*Bookmark, error) {
	rows, err := s.db.Query(`
		SELECT b.id, b.title, b.url, b.description, b.note, b.cover_url, b.highlights, b.favorite,
		       b.collection, b.created_at,
		       COALESCE(GROUP_CONCAT(t.name, ' '), '')
		FROM bookmarks b
		LEFT JOIN bookmark_tags bt ON bt.bookmark_id = b.id
		LEFT JOIN tags t ON t.id = bt.tag_id
		GROUP BY b.id
		ORDER BY b.created_at DESC, b.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bookmarks := []*Bookmark{}
	for rows.Next() {
		var b Bookmark
		var tagList string
		if err := rows.Scan(&b.ID, &b.Title, &b.URL, &b.Description, &b.Note, &b.CoverURL, &b.Highlights, &b.Favorite, &b.Collection, &b.CreatedAt, &tagList); err != nil {
			return nil, err
		}
		if tagList != "" {
			// Tag names never contain spaces (input is split on commas and
			// spaces), so a space-separated GROUP_CONCAT is safe to split.
			b.Tags = strings.Split(tagList, " ")
		} else {
			b.Tags = []string{}
		}
		b.Domain = domainOf(b.URL)
		bookmarks = append(bookmarks, &b)
	}
	return bookmarks, rows.Err()
}

// GetBookmark returns a single bookmark with its tags.
func (s *BookmarkService) GetBookmark(id int64) (*Bookmark, error) {
	row := s.db.QueryRow(`
		SELECT b.id, b.title, b.url, b.description, b.note, b.cover_url, b.highlights, b.favorite,
		       b.collection, b.created_at, COALESCE(GROUP_CONCAT(t.name, ' '), '')
		FROM bookmarks b
		LEFT JOIN bookmark_tags bt ON bt.bookmark_id = b.id
		LEFT JOIN tags t ON t.id = bt.tag_id
		WHERE b.id = ?
		GROUP BY b.id`, id)

	var b Bookmark
	var tagList string
	if err := row.Scan(&b.ID, &b.Title, &b.URL, &b.Description, &b.Note, &b.CoverURL, &b.Highlights, &b.Favorite, &b.Collection, &b.CreatedAt, &tagList); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("bookmark %d not found", id)
		}
		return nil, err
	}
	if tagList != "" {
		b.Tags = strings.Split(tagList, " ")
	} else {
		b.Tags = []string{}
	}
	b.Domain = domainOf(b.URL)
	return &b, nil
}

// UpdateBookmarkOptions are the editable fields for an existing bookmark.
type UpdateBookmarkOptions struct {
	Title       string   `json:"title"`
	URL         string   `json:"url"`
	Description string   `json:"description"`
	Note        string   `json:"note"`
	CoverURL    string   `json:"coverUrl"`
	Highlights  string   `json:"highlights"`
	Favorite    bool     `json:"favorite"`
	Collection  string   `json:"collection"`
	Tags        []string `json:"tags"`
}

// UpdateBookmark replaces the editable fields of a bookmark and its tag set,
// returning the updated record.
func (s *BookmarkService) UpdateBookmark(id int64, options UpdateBookmarkOptions) (*Bookmark, error) {
	title := strings.TrimSpace(options.Title)
	rawURL := strings.TrimSpace(options.URL)
	if rawURL == "" {
		return nil, fmt.Errorf("a URL is required")
	}
	if !strings.Contains(rawURL, "://") {
		rawURL = "https://" + rawURL
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("%q is not a valid URL", options.URL)
	}
	if title == "" {
		title = parsed.Host
	}
	collection := strings.TrimSpace(options.Collection)
	if collection == "" {
		collection = "Unsorted"
	}
	tags := normalizeTags(options.Tags)

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	result, err := tx.Exec(
		`UPDATE bookmarks
		 SET title = ?, url = ?, description = ?, note = ?, cover_url = ?, highlights = ?, favorite = ?, collection = ?
		 WHERE id = ?`,
		title, rawURL, strings.TrimSpace(options.Description), strings.TrimSpace(options.Note),
		strings.TrimSpace(options.CoverURL), strings.TrimSpace(options.Highlights), options.Favorite,
		collection, id,
	)
	if err != nil {
		return nil, err
	}
	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return nil, fmt.Errorf("bookmark %d not found", id)
	}

	// Replace the tag set, then prune tags that no bookmark references anymore.
	if _, err := tx.Exec(`DELETE FROM bookmark_tags WHERE bookmark_id = ?`, id); err != nil {
		return nil, err
	}
	for _, tag := range tags {
		tagID, err := ensureTag(tx, tag)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(
			`INSERT INTO bookmark_tags (bookmark_id, tag_id) VALUES (?, ?) ON CONFLICT DO NOTHING`,
			id, tagID,
		); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`DELETE FROM tags WHERE id NOT IN (SELECT DISTINCT tag_id FROM bookmark_tags)`); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetBookmark(id)
}

// DeleteBookmark removes a bookmark and its tag links, pruning tags that no
// longer belong to any bookmark.
func (s *BookmarkService) DeleteBookmark(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	result, err := tx.Exec(`DELETE FROM bookmarks WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return fmt.Errorf("bookmark %d not found", id)
	}
	if _, err := tx.Exec(`DELETE FROM bookmark_tags WHERE bookmark_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM tags WHERE id NOT IN (SELECT DISTINCT tag_id FROM bookmark_tags)`); err != nil {
		return err
	}
	// The ON DELETE CASCADE on source_files.bookmark_id also covers this; the
	// explicit delete keeps the cleanup visible and robust if the foreign key
	// pragma is ever disabled.
	if _, err := tx.Exec(`DELETE FROM source_files WHERE bookmark_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// recordSourceFile marks a markdown file as turned into a bookmark so it is
// excluded from future AI generation sources. The file's content hash is
// stored alongside the bookmark it produced: if the file is later edited its
// hash changes and it is offered as a source again. Best effort — if the file
// cannot be read (e.g. deleted between generation and save) no record is made
// and the file is offered again later.
func recordSourceFile(tx *sql.Tx, fileName string, bookmarkID int64, createdAt string) error {
	// Same guard as AIService.GenerateBookmark: only bare file names from the
	// source folder are accepted.
	if strings.ContainsAny(fileName, `/\`) || strings.Contains(fileName, "..") {
		return fmt.Errorf("invalid source file name")
	}
	hash, err := fileHash(filepath.Join(markdownDir(), fileName))
	if err != nil {
		return nil
	}
	_, err = tx.Exec(`
		INSERT INTO source_files (file_name, content_hash, bookmark_id, created_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(file_name) DO UPDATE SET
			content_hash = excluded.content_hash,
			bookmark_id  = excluded.bookmark_id,
			created_at   = excluded.created_at`,
		fileName, hash, bookmarkID, createdAt,
	)
	return err
}

// fileHash returns the hex-encoded SHA-256 hash of a file's contents.
func fileHash(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(content)
	return hex.EncodeToString(hash[:]), nil
}

// sourceFileHashes returns the recorded content hash for each markdown file
// that has already been turned into a bookmark.
func (s *BookmarkService) sourceFileHashes() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT file_name, content_hash FROM source_files`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hashes := make(map[string]string)
	for rows.Next() {
		var name, hash string
		if err := rows.Scan(&name, &hash); err != nil {
			return nil, err
		}
		hashes[name] = hash
	}
	return hashes, rows.Err()
}

// CreateCollection adds a new (empty) collection. Names are unique,
// case-insensitively; "Unsorted" is built in and cannot be created.
func (s *BookmarkService) CreateCollection(name string) (*Collection, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("a collection name is required")
	}
	if strings.EqualFold(name, "Unsorted") {
		return nil, fmt.Errorf("%q is built in and cannot be created", name)
	}
	if _, err := s.db.Exec(`INSERT INTO collections (name) VALUES (?)`, name); err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, fmt.Errorf("a collection named %q already exists", name)
		}
		return nil, err
	}
	return &Collection{Name: name, Count: 0}, nil
}

// ListCollections returns the user-created collections with their bookmark
// counts, alphabetically. "Unsorted" is implicit and not listed.
func (s *BookmarkService) ListCollections() ([]*Collection, error) {
	rows, err := s.db.Query(`
		SELECT c.name, COUNT(b.id)
		FROM collections c
		LEFT JOIN bookmarks b ON b.collection = c.name
		GROUP BY c.name
		ORDER BY c.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	collections := []*Collection{}
	for rows.Next() {
		var c Collection
		if err := rows.Scan(&c.Name, &c.Count); err != nil {
			return nil, err
		}
		collections = append(collections, &c)
	}
	return collections, rows.Err()
}

// ImportCSV imports bookmarks from a CSV file at the given path (~ is
// expanded). The header row is matched by column name, so column order
// doesn't matter; only "url" is required. Bookmarks whose URL is already
// stored are skipped, and non-empty "folder" values are created as
// collections so imported bookmarks land in the sidebar.
func (s *BookmarkService) ImportCSV(path string) (*ImportResult, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("a file path is required")
	}
	if strings.HasPrefix(path, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(home, path[1:])
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()

	records, err := csv.NewReader(file).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if len(records) < 1 {
		return nil, fmt.Errorf("%s has no header row", path)
	}

	// Map header names to column indexes (case-insensitive).
	index := make(map[string]int, len(records[0]))
	for i, name := range records[0] {
		index[strings.ToLower(strings.TrimSpace(name))] = i
	}
	lookup := func(record []string, names ...string) string {
		for _, name := range names {
			if i, ok := index[name]; ok && i < len(record) {
				return strings.TrimSpace(record[i])
			}
		}
		return ""
	}

	result := &ImportResult{Total: int64(len(records) - 1)}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	for _, record := range records[1:] {
		rawURL := lookup(record, "url")
		if rawURL == "" {
			result.Skipped++
			continue
		}
		if !strings.Contains(rawURL, "://") {
			rawURL = "https://" + rawURL
		}
		if _, err := url.Parse(rawURL); err != nil {
			result.Skipped++
			continue
		}

		// Skip bookmarks that are already stored (URLs are the identity).
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(1) FROM bookmarks WHERE url = ?`, rawURL).Scan(&exists); err != nil {
			return nil, err
		}
		if exists > 0 {
			result.Skipped++
			continue
		}

		title := lookup(record, "title")
		if title == "" {
			title = domainOf(rawURL)
		}
		collection := lookup(record, "folder", "collection")
		if collection == "" {
			collection = "Unsorted"
		}
		createdAt := lookup(record, "created", "created_at", "added")
		timestamp := time.Now()
		if parsed, err := time.Parse(time.RFC3339, createdAt); err == nil {
			timestamp = parsed
		}

		// Make sure the folder exists as a collection so it shows in the
		// sidebar ("Unsorted" is implicit).
		if !strings.EqualFold(collection, "Unsorted") {
			if _, err := tx.Exec(
				`INSERT INTO collections (name) VALUES (?) ON CONFLICT (name) DO NOTHING`, collection,
			); err != nil {
				return nil, err
			}
		}

		res, err := tx.Exec(
			`INSERT INTO bookmarks (title, url, description, note, cover_url, highlights, favorite, collection, created_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			title, rawURL, lookup(record, "excerpt", "description"), lookup(record, "note"),
			lookup(record, "cover", "cover_url", "coverimage"), lookup(record, "highlights"),
			strings.EqualFold(lookup(record, "favorite"), "true"), collection,
			timestamp.UTC().Format(time.RFC3339),
		)
		if err != nil {
			return nil, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		for _, tag := range normalizeTags(strings.Split(lookup(record, "tags"), ",")) {
			tagID, err := ensureTag(tx, tag)
			if err != nil {
				return nil, err
			}
			if _, err := tx.Exec(
				`INSERT INTO bookmark_tags (bookmark_id, tag_id) VALUES (?, ?) ON CONFLICT DO NOTHING`,
				id, tagID,
			); err != nil {
				return nil, err
			}
		}
		result.Imported++
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

// seedIfEmpty inserts a first-run sample set so the app isn't empty on launch.
func (s *BookmarkService) seedIfEmpty() error {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(1) FROM bookmarks`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	seeds := []struct {
		title       string
		url         string
		description string
		cover       string
		collection  string
		tags        []string
		age         time.Duration
	}{
		{
			title:       "gopgext — PostgreSQL extensions in Go",
			url:         "https://jespino.github.io/gopgext/",
			description: "Build PostgreSQL extensions from plain Go code, using TinyGo: functions marked with //gopgext:function become SQL functions.",
			cover:       "",
			collection:  "Unsorted",
			tags:        []string{"go", "postgresql", "golang", "database", "extensions", "pgx", "gopgext"},
			age:         3 * 24 * time.Hour,
		},
		{
			title:      "An Overview of Go's Tooling: Version 2 - Alex Edwards",
			url:        "https://alexedwards.net/blog/an-overview-of-go-tooling",
			cover:      "",
			collection: "Unsorted",
			tags:       []string{"go"},
			age:        3 * 24 * time.Hour,
		},
		{
			title:       "Kagi Mail is here (Public Beta)",
			description: "A private email and calendar with a @kagimail.com address, or with your own domains.",
			url:         "https://blog.kagi.com/kagi-mail",
			cover:       "",
			collection:  "Unsorted",
			age:         7 * 24 * time.Hour,
		},
		{
			title:       "Agent Harness Tutorial: Build a Coding Agent in Go",
			description: "Build an agent harness from scratch in Go: a chat loop, an agent loop, file and shell tools, and guardrails, running against any LLM provider.",
			url:         "https://threedots.tech/post/agent-harness-in-go/",
			collection:  "Unsorted",
			tags:        []string{"go", "ai", "agents"},
			age:         10 * 24 * time.Hour,
		},
		{
			title:       "Effective Go",
			description: "The canonical document on writing idiomatic Go: formatting, naming, control flow, and the philosophy behind the language.",
			url:         "https://go.dev/doc/effective_go",
			collection:  "docs",
			tags:        []string{"go", "docs"},
			age:         13 * 24 * time.Hour,
		},
		{
			title:       "Learn Go with Tests",
			description: "Learn Go test-driven development: write a failing test, make it pass, and refactor — covering fundamentals through to concurrency.",
			url:         "https://quii.gitbook.io/learn-go-with-tests/",
			collection:  "tutorials",
			tags:        []string{"go", "tutorials", "testing"},
			age:         16 * 24 * time.Hour,
		},
		{
			title:       "Deno 2.0 release notes",
			description: "Deno 2 is backwards compatible with Node.js and npm, adds workspaces, and stabilizes JSR — the new TypeScript-first registry.",
			url:         "https://deno.com/blog/deno-2",
			collection:  "deno",
			tags:        []string{"deno", "javascript"},
			age:         19 * 24 * time.Hour,
		},
		{
			title:       "Cloudflare Workers AI",
			description: "Run machine learning models on the edge with Workers AI: serverless GPU inference close to your users.",
			url:         "https://developers.cloudflare.com/workers-ai/",
			collection:  "ai tools",
			tags:        []string{"ai", "cloudflare", "serverless"},
			age:         21 * 24 * time.Hour,
		},
		{
			title:       "Go Proverbs",
			description: "Simple, poetic, and pithy sayings by Rob Pike that capture the design philosophy of Go.",
			url:         "https://go-proverbs.github.io/",
			collection:  "Unsorted",
			tags:        []string{"go", "golang"},
			age:         23 * 24 * time.Hour,
		},
		{
			title:       "wailsapp/wails: Build beautiful applications using Go",
			description: "Wails lets you build desktop apps with Go backends and web frontends, with bindings generated straight from your Go code.",
			url:         "https://github.com/wailsapp/wails",
			collection:  "github repos",
			tags:        []string{"go", "desktop", "framework"},
			age:         26 * 24 * time.Hour,
		},
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, seed := range seeds {
		createdAt := time.Now().Add(-seed.age).UTC().Format(time.RFC3339)
		result, err := tx.Exec(
			`INSERT INTO bookmarks (title, url, description, note, cover_url, highlights, favorite, collection, created_at)
			 VALUES (?, ?, ?, '', ?, '', 0, ?, ?)`,
			seed.title, seed.url, seed.description, seed.cover, seed.collection, createdAt,
		)
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		for _, tag := range normalizeTags(seed.tags) {
			tagID, err := ensureTag(tx, tag)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(
				`INSERT INTO bookmark_tags (bookmark_id, tag_id) VALUES (?, ?) ON CONFLICT DO NOTHING`,
				id, tagID,
			); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// derefString returns the pointed-at string (trimmed) or "" for nil, so the
// optional AddBookmarkOptions fields can be stored as plain text columns.
func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

// ensureColumns adds columns introduced after the first schema release to
// databases created by older versions of the app (CREATE TABLE IF NOT EXISTS
// does not alter existing tables).
func ensureColumns(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(bookmarks)`)
	if err != nil {
		return err
	}
	existing := make(map[string]bool)
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		existing[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	migrations := []struct{ column, ddl string }{
		{"note", `ALTER TABLE bookmarks ADD COLUMN note TEXT NOT NULL DEFAULT ''`},
		{"cover_url", `ALTER TABLE bookmarks ADD COLUMN cover_url TEXT NOT NULL DEFAULT ''`},
		{"highlights", `ALTER TABLE bookmarks ADD COLUMN highlights TEXT NOT NULL DEFAULT ''`},
		{"favorite", `ALTER TABLE bookmarks ADD COLUMN favorite NUMERIC NOT NULL DEFAULT 0`},
	}
	for _, m := range migrations {
		if existing[m.column] {
			continue
		}
		if _, err := db.Exec(m.ddl); err != nil {
			return err
		}
	}
	return nil
}

// ensureTag returns the id of the tag with the given name, creating it if needed.
func ensureTag(tx *sql.Tx, name string) (int64, error) {
	if _, err := tx.Exec(`INSERT INTO tags (name) VALUES (?) ON CONFLICT (name) DO NOTHING`, name); err != nil {
		return 0, err
	}
	var id int64
	if err := tx.QueryRow(`SELECT id FROM tags WHERE name = ?`, name).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

// normalizeTags trims, lowercases, de-duplicates and slugifies tag names.
func normalizeTags(tags []string) []string {
	seen := make(map[string]struct{}, len(tags))
	normalized := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		tag = strings.TrimPrefix(tag, "#")
		// Defensive: collapse any inner whitespace into dashes so tag names
		// stay space-free (ListBookmarks splits the GROUP_CONCAT on spaces).
		tag = strings.Join(strings.Fields(tag), "-")
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		normalized = append(normalized, tag)
	}
	return normalized
}

// domainOf extracts a display hostname (www. stripped) from a URL string.
func domainOf(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return rawURL
	}
	return strings.TrimPrefix(parsed.Host, "www.")
}

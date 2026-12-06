package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// BookmarkSuggestion is AI-generated bookmark content for the user to review
// and edit before saving.
type BookmarkSuggestion struct {
	Title       string   `json:"title"`
	URL         string   `json:"url"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Collection  string   `json:"collection"`
}

// Message is a single chat message.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	// Reasoning is populated by thinking models in responses; harmless in
	// requests (the server ignores unknown fields).
	Reasoning string `json:"reasoning,omitempty"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type chatRequest struct {
	Model          string          `json:"model"`
	Messages       []Message       `json:"messages"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message Message `json:"message"`
	} `json:"choices"`
}

// modelTimeout is how long to wait for the model server. Local models can be
// slow — especially while loading into memory — so this is generous; override
// it with HARNESS_TIMEOUT_SECONDS.
func modelTimeout() time.Duration {
	if seconds, err := strconv.Atoi(os.Getenv("HARNESS_TIMEOUT_SECONDS")); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	return 10 * time.Minute
}

var httpClient = &http.Client{Timeout: modelTimeout()}

const bookmarkSystemPrompt = `You are a bookmark metadata extractor. You receive the text of a saved markdown document and must describe it as a web bookmark.

Respond with ONLY a JSON object — no markdown fences, no commentary — using exactly these keys:
{
  "title": string,
  "url": string,
  "description": string,
  "tags": [string],
  "collection": string
}

Field rules:
- "title": the document's title, concise, without a trailing site name.
- "url": the canonical source URL if the document contains one (front matter, header or inline references), otherwise an empty string.
- "description": a one or two sentence summary shown under the bookmark title.
- "tags": 3 to 7 short lowercase tags; single words or hyphenated words, no spaces, no leading '#'. Tags are the most important field: pick words the user would realistically search for later to find this resource again (topic, language, technology, purpose).
- "collection": the best matching collection from the list provided in the request, or "Unsorted" if none fit.

Use only what the document actually contains; do not invent facts. If extra instructions are provided, follow them as long as they don't conflict with the rules above.`

// AIService generates bookmark content from markdown documents using an
// OpenAI-compatible model server (defaults to a local Ollama instance). It is
// separate from BookmarkService so the provider can be swapped without
// touching the storage layer.
type AIService struct {
	// bookmarks is used to exclude files that have already been turned into
	// bookmarks from the generation source list. May be nil.
	bookmarks *BookmarkService
}

// markdownDir is the folder scanned for source markdown documents.
func markdownDir() string {
	return env("BOOKMARKS_MD_DIR", "/Users/aodhanhamilton/Documents/test")
}

// env returns the environment variable value, falling back when unset/empty.
func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// ListSourceFiles returns the names of the markdown documents available as
// generation sources, sorted alphabetically. Files that have already been
// turned into a bookmark are excluded; a file edited after bookmarking has a
// different content hash and is offered again.
func (a *AIService) ListSourceFiles() ([]string, error) {
	dir := markdownDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}

	recorded := map[string]string{}
	if a.bookmarks != nil {
		recorded, err = a.bookmarks.sourceFileHashes()
		if err != nil {
			return nil, err
		}
	}

	names := []string{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
			continue
		}
		if hash, ok := recorded[entry.Name()]; ok {
			if current, err := fileHash(filepath.Join(dir, entry.Name())); err == nil && current == hash {
				continue
			}
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names, nil
}

// GenerateBookmark reads the chosen markdown document, sends it to the model
// together with a system prompt and any extra instructions, and returns the
// generated fields as a structured suggestion for the user to review.
func (a *AIService) GenerateBookmark(sourceFile string, instructions string, collections []string) (*BookmarkSuggestion, error) {
	sourceFile = strings.TrimSpace(sourceFile)
	if sourceFile == "" {
		return nil, fmt.Errorf("choose a markdown file to generate from")
	}
	// The frontend sends a bare file name; refuse anything that could escape
	// the source directory.
	if strings.ContainsAny(sourceFile, `/\`) || strings.Contains(sourceFile, "..") {
		return nil, fmt.Errorf("invalid file name")
	}

	content, err := os.ReadFile(filepath.Join(markdownDir(), sourceFile))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", sourceFile, err)
	}

	userParts := []string{
		"Turn the following markdown document into bookmark fields.",
		"--- DOCUMENT START ---",
		strings.TrimSpace(string(content)),
		"--- DOCUMENT END ---",
		// Small local models drift back to prose; repeat the output format
		// at the end of the prompt where it carries the most weight.
		"Respond with only the JSON object described in the system prompt — no markdown fences, no commentary.",
	}
	if trimmed := strings.Join(collections, ", "); trimmed != "" {
		userParts = append(userParts, "Available collections: "+trimmed+".")
	}
	if instructions = strings.TrimSpace(instructions); instructions != "" {
		userParts = append(userParts, "Extra instructions: "+instructions)
	}

	reply, err := chat([]Message{
		{Role: "system", Content: bookmarkSystemPrompt},
		{Role: "user", Content: strings.Join(userParts, "\n")},
	})
	if err != nil {
		return nil, err
	}
	suggestion, err := parseSuggestion(reply.Content, reply.Reasoning)
	if err != nil {
		return nil, err
	}
	if len(suggestion.Tags) == 0 {
		// The model skipped the tags field (common in plain-text replies);
		// derive search keywords from the document so tag search still works.
		suggestion.Tags = deriveTags(string(content), 5)
	}
	return suggestion, nil
}

// chat sends a chat completion request to the configured model server and
// returns the reply message.
func chat(messages []Message) (Message, error) {
	body, err := json.Marshal(chatRequest{
		Model:          env("HARNESS_MODEL", "gemma4:e4b"),
		Messages:       messages,
		ResponseFormat: &responseFormat{Type: "json_object"},
	})
	if err != nil {
		return Message{}, err
	}

	endpoint := env("HARNESS_BASE_URL", "http://localhost:11434/v1") + "/chat/completions"
	req, err := http.NewRequest("POST", endpoint, bytes.NewReader(body))
	if err != nil {
		return Message{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key := os.Getenv("HARNESS_API_KEY"); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) && urlErr.Timeout() {
			return Message{}, fmt.Errorf(
				"the model server did not respond within %s — it may be busy or still loading the model (tune with HARNESS_TIMEOUT_SECONDS)",
				modelTimeout(),
			)
		}
		return Message{}, fmt.Errorf("reach the model server: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Message{}, fmt.Errorf("model server returned %s", resp.Status)
	}

	var out chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return Message{}, err
	}
	if len(out.Choices) == 0 {
		return Message{}, fmt.Errorf("model returned no choices")
	}

	return out.Choices[0].Message, nil
}

// parseSuggestion decodes the model reply into a suggestion. Thinking models
// sometimes answer in the reasoning field instead of the content, or wrap the
// JSON in fences/prose — so both fields are tried and any embedded JSON object
// is accepted. On failure the raw reply is included in the error so the
// model's actual output can be debugged.
func parseSuggestion(content string, reasoning string) (*BookmarkSuggestion, error) {
	var firstErr error
	for _, candidate := range []string{content, reasoning} {
		suggestion, err := extractSuggestion(candidate)
		if err != nil {
			// Some models ignore the JSON instruction and answer in plain
			// text ("Title\nhttps://…\nSummary") or as a loose single-line
			// mix (title, "url", "description"); accept both shapes.
			if fallback := parsePlainTextSuggestion(candidate); fallback != nil {
				return sanitizeSuggestion(fallback), nil
			}
			if fallback := parseLooseSuggestion(candidate); fallback != nil {
				return sanitizeSuggestion(fallback), nil
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if suggestion.Title == "" && suggestion.URL == "" {
			// An empty object isn't a useful suggestion; try the next
			// candidate before giving up.
			if firstErr == nil {
				firstErr = fmt.Errorf("the model returned no usable fields")
			}
			continue
		}
		return sanitizeSuggestion(suggestion), nil
	}
	if firstErr == nil {
		firstErr = fmt.Errorf("empty reply")
	}
	return nil, fmt.Errorf(
		"could not parse the model's reply (content %q, reasoning %q): %w",
		preview(content), preview(reasoning), firstErr,
	)
}

// extractSuggestion pulls the first JSON object out of a piece of text,
// tolerating inline reasoning and markdown fences around it.
func extractSuggestion(text string) (*BookmarkSuggestion, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, fmt.Errorf("empty reply")
	}
	// Thinking models may wrap the answer in <think…</think; drop it.
	if open := strings.Index(text, "<think"); open != -1 {
		if end := strings.Index(text, "</think"); end != -1 {
			text = strings.TrimSpace(text[:open] + text[end+len("</think")+1:])
		}
	}
	if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(text, "```json")
		text = strings.TrimPrefix(text, "```")
		text = strings.TrimSpace(text)
		text = strings.TrimSuffix(text, "```")
		text = strings.TrimSpace(text)
	}

	var suggestion BookmarkSuggestion
	if err := json.Unmarshal([]byte(text), &suggestion); err == nil {
		return &suggestion, nil
	}
	// Prose around a JSON object is fine: decode the first JSON value from the
	// first '{' onwards, ignoring whatever comes before or after it.
	start := strings.Index(text, "{")
	if start == -1 {
		return nil, fmt.Errorf("no JSON object in reply")
	}
	if err := json.NewDecoder(strings.NewReader(text[start:])).Decode(&suggestion); err != nil {
		return nil, err
	}
	return &suggestion, nil
}

// parsePlainTextSuggestion is a last-resort parser for models that ignore the
// JSON instruction and answer in plain text, e.g.:
//
//	awesome-go: A curated list of awesome Go frameworks
//	https://github.com/avelino/awesome-go
//	A curated list of awesome Go frameworks, libraries and software.
//
// It requires a URL line; the first non-empty line above it becomes the title
// and the remaining non-empty lines below it the description. It returns nil
// when the text doesn't match that shape.
func parsePlainTextSuggestion(text string) *BookmarkSuggestion {
	lines := strings.Split(text, "\n")
	url, urlLine := "", -1
	for i, line := range lines {
		if u := findURL(line); u != "" {
			url, urlLine = u, i
			break
		}
	}
	if urlLine == -1 {
		return nil
	}
	title := ""
	for _, line := range lines[:urlLine] {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			title = trimmed
			break
		}
	}
	if title == "" {
		return nil
	}
	var description []string
	var tags []string
	for _, line := range lines[urlLine+1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		// Some models append a "Tags: a, b, c" line to plain-text replies.
		if lineTags := parseTagLine(trimmed); lineTags != nil {
			tags = append(tags, lineTags...)
			continue
		}
		description = append(description, trimmed)
	}
	return &BookmarkSuggestion{
		Title:       title,
		URL:         url,
		Description: strings.Join(description, " "),
		Tags:        normalizeTags(tags),
	}
}

// parseTagLine recognises a "Tags: a, b, c" line some models add to
// plain-text replies, returning the tags or nil when the line isn't one.
func parseTagLine(line string) []string {
	rest, found := strings.CutPrefix(strings.ToLower(line), "tags:")
	if !found || strings.TrimSpace(rest) == "" {
		return nil
	}
	var tags []string
	for _, tag := range strings.Split(rest, ",") {
		tags = append(tags, tag)
	}
	return tags
}

// deriveTags picks the most frequent meaningful words in a document as
// lowercase tags, so bookmarks always have something to search by even when
// the model omits the tags field.
func deriveTags(content string, limit int) []string {
	frequencies := make(map[string]int)
	for _, field := range strings.Fields(content) {
		word := strings.Trim(strings.ToLower(field), ".,;:!?()[]{}\"'*`_—–|#<>/\\")
		word = strings.Trim(word, "-")
		if len(word) < 3 || !strings.ContainsFunc(word, func(r rune) bool { return r >= 'a' && r <= 'z' }) {
			continue
		}
		if _, isStop := stopwords[strings.TrimSuffix(word, "s")]; isStop {
			continue
		}
		if _, isStop := stopwords[word]; isStop {
			continue
		}
		frequencies[word]++
	}
	words := make([]string, 0, len(frequencies))
	for word := range frequencies {
		words = append(words, word)
	}
	sort.Slice(words, func(i, j int) bool {
		if frequencies[words[i]] != frequencies[words[j]] {
			return frequencies[words[i]] > frequencies[words[j]]
		}
		return words[i] < words[j]
	})
	if len(words) > limit {
		words = words[:limit]
	}
	return normalizeTags(words)
}

// stopwords holds common English words excluded from derived tags.
var stopwords = map[string]struct{}{
	"a": {}, "an": {}, "the": {}, "and": {}, "or": {}, "but": {},
	"for": {}, "from": {}, "with": {}, "without": {}, "into": {}, "onto": {},
	"about": {}, "above": {}, "under": {}, "over": {}, "out": {}, "off": {},
	"are": {}, "was": {}, "were": {}, "been": {}, "being": {}, "have": {},
	"has": {}, "had": {}, "having": {}, "does": {}, "did": {}, "doing": {},
	"will": {}, "would": {}, "shall": {}, "should": {}, "may": {}, "might": {},
	"must": {}, "can": {}, "could": {}, "not": {}, "nor": {}, "so": {},
	"too": {}, "very": {}, "just": {}, "than": {}, "then": {}, "there": {},
	"here": {}, "when": {}, "where": {}, "why": {}, "how": {}, "what": {},
	"which": {}, "who": {}, "whom": {}, "whose": {}, "this": {}, "that": {},
	"these": {}, "those": {}, "you": {}, "your": {}, "its": {}, "their": {},
	"our": {}, "his": {}, "her": {}, "him": {}, "she": {}, "he": {}, "they": {},
	"them": {}, "we": {}, "us": {}, "all": {}, "any": {}, "both": {},
	"each": {}, "few": {}, "more": {}, "most": {}, "other": {}, "some": {},
	"such": {}, "only": {}, "own": {}, "same": {}, "also": {}, "because": {},
	"while": {}, "during": {}, "before": {}, "after": {}, "between": {},
	"through": {}, "against": {}, "one": {}, "two": {}, "use": {}, "used": {},
	"using": {}, "via": {}, "per": {}, "new": {}, "get": {}, "set": {},
}

// urlPattern matches http(s) URLs, www. hosts, and bare domains with a
// common TLD, optionally followed by a path. Quotes and whitespace end the
// match, so URLs embedded in prose or JSON-ish replies are isolated cleanly.
var urlPattern = regexp.MustCompile(`(?i)https?://[^\s"'<>)]+|www\.[^\s"'<>)]+|[a-z0-9][a-z0-9.-]*\.(?:com|org|net|io|dev|app|ai|co|edu|gov|info|me|sh)(?:/[^\s"'<>)]*)?`)

// findURL returns the first URL in text in normalized (scheme-qualified)
// form, or "" when there is none. Bare domains like "github.com/x/y" get an
// https:// prefix so the bookmark URL is directly usable.
func findURL(text string) string {
	match := urlPattern.FindString(text)
	if match == "" {
		return ""
	}
	match = strings.TrimRight(match, ".,;:")
	if strings.HasPrefix(match, "http://") || strings.HasPrefix(match, "https://") {
		return match
	}
	return "https://" + strings.TrimPrefix(match, "www.")
}

// parseLooseSuggestion is the last-resort parser for replies that mention the
// URL inline instead of on its own line, e.g.:
//
//	awesome-go: A curated list of Go frameworks, "github.com/avelino/awesome-go", "A comprehensive list…"
//
// Everything before the URL becomes the title and everything after it the
// description, after stripping quotes, commas and JSON-ish field labels. It
// also recovers truncated JSON replies, where the title and URL are complete
// but the object was cut off before the closing brace. It returns nil when
// there is no URL or no title text.
func parseLooseSuggestion(text string) *BookmarkSuggestion {
	raw := urlPattern.FindString(text)
	if raw == "" {
		return nil
	}
	idx := strings.Index(text, raw)
	title := cleanLooseField(text[:idx])
	if title == "" {
		return nil
	}
	return &BookmarkSuggestion{
		Title:       title,
		URL:         findURL(raw),
		Description: cleanLooseField(text[idx+len(raw):]),
	}
}

// looseLabelPattern strips leading field labels such as {"title":, "url": or
// description: that models mix into otherwise plain-text replies.
var looseLabelPattern = regexp.MustCompile(`(?i)^"?(?:title|url|description|tags|collection)"?\s*:\s*`)

// cleanLooseField normalizes a chunk of a loose reply into a single-line
// field value: whitespace collapsed, surrounding quotes/braces/punctuation
// removed, and a leading field label dropped.
func cleanLooseField(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	text = strings.Trim(text, "\"' \t,;:{}()")
	text = looseLabelPattern.ReplaceAllString(text, "")
	return strings.Trim(text, "\"' \t,;:{}()")
}

// sanitizeSuggestion normalizes the generated fields the same way stored
// bookmarks are normalized.
func sanitizeSuggestion(suggestion *BookmarkSuggestion) *BookmarkSuggestion {
	suggestion.Title = strings.TrimSpace(suggestion.Title)
	suggestion.URL = strings.TrimSpace(suggestion.URL)
	suggestion.Description = strings.TrimSpace(suggestion.Description)
	suggestion.Collection = strings.TrimSpace(suggestion.Collection)
	suggestion.Tags = normalizeTags(suggestion.Tags)
	return suggestion
}

// preview shortens a model reply for inclusion in error messages.
func preview(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return "<empty>"
	}
	if len(text) > 200 {
		text = text[:200] + "…"
	}
	return text
}

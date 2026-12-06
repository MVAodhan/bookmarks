# Project Outline

A local-first bookmark manager desktop app built with **Wails v3** (Go backend + React/TypeScript frontend). Bookmarks are stored in a SQLite database under `~/.bookmark`, and an integrated AI feature turns markdown documents into ready-to-review bookmarks using a model served locally (Ollama by default).

## Architecture

```
┌─────────────────────────────┐
│ Frontend (React + TS, Vite) │
│  frontend/src/…             │
└──────────────┬──────────────┘
               │ Wails bindings (generated TS in frontend/bindings/)
┌──────────────┴──────────────┐
│ Go backend (package main)   │
│  BookmarkService  AIService │
└─────────────────────────────┘
```

- `main.go` — app entry point. Opens the database, registers `BookmarkService` and `AIService` as Wails services (their public methods become the frontend API), creates the window, and emits a `time` event every second.
- `bookmarkservice.go` — storage layer. CRUD for bookmarks, collections, favorites, tag normalization, full-text-ish search, and CSV import/export. SQLite database lives under `~/.bookmark`.
- `aiservice.go` — AI generation layer. Reads a markdown file from the source folder, sends it to an OpenAI-compatible chat endpoint with a system prompt, and parses the reply into a `BookmarkSuggestion` (title, url, description, tags, collection).
- `bookmarks.csv` — sample/import data.

## Backend services

### BookmarkService (`bookmarkservice.go`)

- `Bookmark` record: id, title, url, description, note, cover, highlights, favorite, domain, tags, collection, createdAt.
- Add / update / delete bookmarks, list collections with counts, tag search, CSV import (`ImportResult`) and export.
- Tags are normalized (lowercase, `#` stripped, whitespace collapsed to dashes) so tag search stays reliable.

### AIService (`aiservice.go`)

Flow: **Add bookmark with AI** → pick a markdown file → `GenerateBookmark` reads it, builds the prompt (system prompt + document + collections + extra instructions), calls the model, and returns a suggestion the user reviews and edits before saving.

- Source folder: `BOOKMARKS_MD_DIR` (default `/Users/aodhanhamilton/Documents/test`); only top-level `.md` files are offered.
- Model server: `HARNESS_BASE_URL` (default `http://localhost:11434/v1`, i.e. Ollama), model `HARNESS_MODEL` (default `gemma4:e4b`), optional `HARNESS_API_KEY`, timeout `HARNESS_TIMEOUT_SECONDS` (default 10 min).
- Reply parsing is deliberately defensive, because small local models often ignore the JSON instruction. The chain is:
  1. Raw JSON object (with `response_format: json_object` requested).
  2. JSON wrapped in markdown fences.
  3. JSON wrapped in ` CWE-THINK-OPEN … CWE-THINK-CLOSE reasoning tags (stripped first).
  4. Plain-text reply with the URL on its own line (`Title\nhttps://…\nSummary`, optional `Tags: a, b, c` line).
  5. Loose single-line replies with the URL inline and no scheme (`title, "github.com/x/y", "description"`) — also recovers truncated JSON.
- If the model returns no tags, `deriveTags` extracts the most frequent meaningful words from the document so the tags field is never empty (tags power later search).

### Source file tracking

Markdown documents used for AI generation are recorded in the `source_files` table: one row per file, holding its name, the SHA-256 hash of its contents at bookmark time, and the bookmark it produced (`ON DELETE CASCADE`). When a bookmark generated from a document is saved, `AddBookmark` stores the file and its current hash; `ListSourceFiles` then skips any file whose recorded hash still matches its contents, so it no longer appears as a generation option. Editing a file changes its hash and re-offers it; deleting the source bookmark removes the record and re-offers the file too. The frontend tracks which document produced the current field values and passes it to `AddBookmark` as `sourceFile` only when generation actually happened.

## Frontend (`frontend/src/`)

- `App.tsx` / `main.tsx` — app shell and entry.
- `components/` — `Sidebar`, `BookmarkList`, `BookmarkCard`, `BookmarkDetail`, `SearchBar`, `ListHeader`, `NavItem`, `EmptyState`, `icons`, and the dialogs: `AddBookmarkDialog` (normal + `aiMode` with "Generate fields with AI"), `AddCollectionDialog`, `ImportCsvDialog`, `AboutDialog`.
- `AboutDialog` — opened from the "About" item at the bottom of the `SearchBar` "More ways to add" dropdown. Shows the app icon and credits the icon artwork (Maria Letta, Free Gophers Pack, CC0 1.0), with a link that opens the GitHub repo via the runtime's `Browser.OpenURL`. The icon image lives at `frontend/public/app-icon.png` (a copy of `build/appicon.png`).
- `bindings/` — auto-generated TypeScript bindings for the Go services (do not edit by hand).
- `styles/`, `data/`, `lib/` — styling, seed data, helpers.

## Development workflow

```sh
task dev      # run in development mode (hot reload, no build needed)
task build    # production build for the host OS
task package  # packaged production build
```

Always verify changes with `task dev` before building.

## TODO

- [x] **Exclude already-bookmarked markdown files from AI sources.** Add a table (e.g. `source_files` or a `source_path` column on bookmarks) recording which markdown files from `BOOKMARKS_MD_DIR` have already been turned into bookmarks, and have `ListSourceFiles` filter those out so they no longer appear as generation options. Consider matching on file name + size or a content hash so edits to a file can re-offer it, and clean up entries when the matching bookmark is deleted.
  - Done: see [Source file tracking](#source-file-tracking). A `source_files` table keyed on file name stores a SHA-256 content hash and the producing bookmark; `ListSourceFiles` excludes files whose recorded hash matches the current contents (edited files are re-offered), and deleting the bookmark removes the record via foreign-key cascade.

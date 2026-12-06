# Gollama

A local-first bookmark manager for macOS, built with [Wails v3](https://v3.wails.io/) — a Go backend and a React/TypeScript frontend.

Bookmarks live in a SQLite database under `~/.bookmark`, so everything stays on your machine. On top of normal bookmark management (collections, favourites, tags, search, CSV import/export) there's an AI feature that reads a markdown document and turns it into a ready-to-review bookmark suggestion, using a model served locally — [Ollama](https://ollama.com) by default.

## Features

- Add, edit, delete and search bookmarks, with normalised tags and collections
- Favourites, per-bookmark notes and highlights
- CSV import and export
- **AI bookmark generation**: pick a markdown file and let a local model draft the title, URL, description, tags and collection for you to review before saving
- Documents already turned into bookmarks are tracked by content hash, so they stop appearing as generation sources (edit the file and it's offered again)

## Requirements

- **Go** 1.26 or newer
- **Node.js** and npm (builds the React frontend)
- **Wails v3 CLI** — `wails3 version` should report 3.1.0
- **Xcode Command Line Tools** — needed for cgo (SQLite) and code signing

The AI feature additionally needs a running OpenAI-compatible model server (see [Configuration](#configuration)).

## Running in development

```sh
wails3 dev
```

This starts the app with hot reload for both the Go backend and the frontend. Frontend dependencies are installed automatically on the first run.

## Building and packaging

Build a production binary:

```sh
wails3 build GOOS=darwin
```

Package it as a macOS `.app` bundle:

```sh
wails3 package GOOS=darwin
```

## Configuration

The AI service reads these environment variables, all optional:

| Variable | Default | Purpose |
| --- | --- | --- |
| `BOOKMARKS_MD_DIR` | `/Users/aodhanhamilton/Documents/test` | Folder scanned for top-level `.md` files to generate bookmarks from. The fallback is a hardcoded absolute path in `aiservice.go`, so set this explicitly on any other machine |
| `HARNESS_BASE_URL` | `http://localhost:11434/v1` | OpenAI-compatible chat endpoint (Ollama's) |
| `HARNESS_MODEL` | `gemma4:e4b` | Model to use |
| `HARNESS_API_KEY` | — | Sent as a bearer token if set |
| `HARNESS_TIMEOUT_SECONDS` | `600` | How long to wait for the model; local models can be slow to load |

## Project layout

```
main.go              app entry point, window and service registration
bookmarkservice.go   SQLite storage: bookmarks, collections, tags, CSV import/export
aiservice.go         markdown → bookmark suggestion via a local model
build/               Wails build assets, icons and per-platform build files
frontend/            React + TypeScript UI (Vite); bindings/ is generated
PROJECT.md           detailed architecture notes
```

See [PROJECT.md](PROJECT.md) for a deeper look at the architecture, the AI parsing fallbacks and source-file tracking.

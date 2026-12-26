# PRD — Neon Markdown Notes (TUI with an AI agent)

## 1. Overview

Neon Markdown Notes is a terminal application for writing and browsing Markdown notes.
It stores notes in a PostgreSQL database and shows them in a text user interface.
It also includes an AI agent that can read and write files and run commands in the
project folder.

Users can:

- list all notes
- search notes by title or content
- open a note and read it as rendered Markdown
- switch between rendered and raw Markdown
- export a note to a `.md` file
- ask the AI agent to help with the project

## 2. Goals

- Let users keep notes in one place with fast keyboard navigation.
- Show Markdown nicely inside the terminal.
- Give the AI agent limited, local access to the project files.
- Keep the build simple: one Go program, one command to start.

## 3. Non-goals

- No web interface.
- No user accounts or login.
- No notes stored outside PostgreSQL.
- No automatic backup or sync.

## 4. Users and scenarios

1. Note reader: opens the app, sees a list of notes, opens one, reads it, goes back.
2. Searcher: uses `/` to find a note by title or content.
3. Note exporter: presses `e` on a note to save it as a local `.md` file.
4. Developer: asks the AI agent to read, write, or check project files.

## 5. Functional requirements

### 5.1 Startup

1. The app reads `DATABASE_URL` from `.env` (in the parent folder or the current folder).
2. On start it connects to PostgreSQL and loads the note list.
3. If the connection fails, the app shows the error and keeps running.
4. If `DATABASE_URL` is empty, the app shows "not connected to database".

### 5.2 Notes list

1. Show note id, title, and the last updated time.
2. Support up/down or `j`/`k` to move the selection.
3. Press `Enter` to open the selected note.
4. Press `r` to reload the list.
5. Press `q` or `Ctrl+C` to quit.

### 5.3 Search

1. Press `/` to start search. The input is cleared when it opens.
2. Typing filters the list locally as the user types (title or content, case-insensitive).
3. Press `Enter` to run a search on the server with the typed text.
4. Press `Esc` to clear the filter and show the full list.
5. Empty search shows all notes.

### 5.4 Note detail

1. Show the note title, id, and last updated time.
2. Show the note body rendered as Markdown (using glamour).
3. Press `r` to toggle between rendered and raw Markdown.
4. Press `Esc` or `Backspace` to go back to the list.
5. Press `e` to export the note to a file named after the title (unsafe characters
   are replaced with `_`, and a `.md` extension is added).
6. The note body scrolls with the arrow keys or `j`/`k`.

### 5.5 AI agent

1. The agent can use these tools: `read_file`, `write_file`, `list_files`,
   `run_command`, and `get_project_info`.
2. Tool paths must stay inside the workspace folder. A path outside the workspace
   is rejected.
3. `run_command` runs in the workspace with a 120 second timeout. Its output is
   capped at 6000 characters.
4. The agent stops after 12 tool rounds and returns what it has so far.
5. A failing tool returns an error message to the model instead of crashing.
6. The agent needs an OpenRouter API key and a model name to work.

### 5.6 Data

Notes live in a PostgreSQL table `public.markdown` with columns:
`id`, `title`, `content`, `created_at`, `updated_at`.

The app supports:

- listing all notes, newest first
- getting one note by id
- searching notes where the title or content contains the search text (case-insensitive)

## 6. Non-functional requirements

- Keyboard-only use; mouse support is optional.
- The UI must stay responsive while a database query or AI call runs (show "loading...").
- All file writes from the AI must be limited to the workspace folder.
- Build and run with Go. The project uses Go modules.
- The app must start with `./run.sh` or `go run .`.

## 7. Current implementation notes

- `main.go` starts the Bubble Tea program with an alternate screen.
- `internal/config` reads the environment.
- `internal/db` connects to PostgreSQL and runs list, get, and search queries.
- `internal/tui` has the list view, detail view, search, export, and key handling.
- `internal/ai` has the OpenRouter client, the agent loop, and the five tools.
- `internal/ai/tools_test.go` covers file tools, command running, and tool schemas.
- `internal/tui/probe.go` is a helper that builds the tea program; `main.go` does the same.
  Keep one entry point and remove the duplicate when convenient.

## 8. Known gaps and next work

1. The AI tool package still references `run_command` with an unused `exec` import path
   and a zeroed environment variable; clean this up before shipping.
2. `main.go` builds the tea program directly while `probe.go` also has a helper. Choose one.
3. Add a schema or migration file that creates `public.markdown` if it does not exist.
4. Add a way to create and edit notes inside the app (today export writes a file, but
   there is no save-to-database flow).
5. Add a test that starts the app with a fake database or a mock client.
6. Decide on a default AI model and document how to set it.

## 9. Acceptance criteria

- The app builds with `go build ./...`.
- The tool tests pass with `go test ./...`.
- The list shows notes when the database has rows.
- Search filters the list locally and searches on the server when confirmed.
- The detail view shows rendered Markdown and toggles to raw with `r`.
- Export writes a valid `.md` file next to the app.
- Path escapes from the workspace are blocked.
- The agent stops cleanly after 12 tool rounds.
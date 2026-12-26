# PRD — Neon Markdown Notes (TUI with an AI agent)

## 1. Overview

Neon Markdown Notes is a terminal application for writing and browsing Markdown notes.
It stores notes in a PostgreSQL database and shows them in a text user interface.
It also includes an AI agent that can read and write files and run commands in the
project folder, with an in-app picker for free OpenRouter models.

Users can:

- list all notes
- search notes by title or content
- open a note and read it as rendered Markdown
- switch between rendered and raw Markdown
- create and edit notes in-app (saved to PostgreSQL)
- export a note to a `.md` file
- ask the AI agent to help with the project
- run a PRD stored in a PostgreSQL note row directly with the AI agent (optionally saving it to `./PRD.md`)
- choose from free OpenRouter models inside the app

## 2. Goals

- Let users keep notes in one place with fast keyboard navigation.
- Show Markdown nicely inside the terminal.
- Give the AI agent limited, local access to the project files.
- Default to free OpenRouter models and allow switching models inside the app.
- Keep the build simple: one Go program, one command to start.

## 3. Non-goals

- No web interface.
- No user accounts or login.
- No notes stored outside PostgreSQL.
- No automatic backup or sync.

## 4. Users and scenarios

1. Note reader: opens the app, sees a list of notes, opens one, reads it, goes back.
2. Searcher: uses `/` to find a note by title or content.
3. Note author: creates a new note (`n`) or edits an existing note (`i`) and saves it to PostgreSQL (`Ctrl+S`).
4. Note exporter: presses `e` on a note to save it as a local `.md` file.
5. Developer: asks the AI agent to read, write, or check project files.
6. Model switcher: opens the free OpenRouter model picker (`m`, `Ctrl+K`, or `/model`), filters models, and switches the active model at runtime.
7. PRD executor: selects a database note containing a PRD, presses `p`, optionally saves it to `./PRD.md` and adds extra instructions, and runs it via the AI agent.

## 5. Functional requirements

### 5.1 Startup

1. The app reads `.env` from the current folder first, then the parent folder (process environment variables take precedence).
2. On start it connects to PostgreSQL and loads the note list.
3. If the connection fails, the app shows the error and keeps running.
4. If `DATABASE_URL` is empty, the app shows `"not connected to database"`.

### 5.2 Notes list

1. Show note id, title, and the last updated time.
2. Support up/down or `j`/`k` to move the selection (`g`/`G` jump to top/bottom).
3. Press `Enter` to open the selected note.
4. Press `r` to reload the list.
5. Press `n` to create a new note.
6. Press `p` to run the selected database note as a PRD with the AI agent.
7. Press `m` to open the free OpenRouter model picker.
8. Press `a` to open the AI agent.
9. Press `q` or `Ctrl+C` to quit.

### 5.3 Search

1. Press `/` to start search. The input is cleared when it opens.
2. Typing filters the list locally as the user types (title or content, case-insensitive).
3. Press `Enter` to run a search on the server with the typed text.
4. Press `Esc` to clear the filter and show the full list.
5. Empty search shows all notes.

### 5.4 Note detail

1. Show the note title, id, and last updated time.
2. Show the note body rendered as Markdown (using Glamour).
3. Press `r` to toggle between rendered and raw Markdown.
4. Press `Esc` or `Backspace` to go back to the list.
5. Press `e` to export the note to a file named after the title (unsafe characters
   are replaced with `_`, and a `.md` extension is added).
6. Press `i` to edit the note in-app (`Tab` switches between title and content,
   `Ctrl+S` saves to PostgreSQL, `Esc` cancels).
7. Press `p` to run this note as a PRD with the AI agent, `m` to open the free OpenRouter model picker, or `a` to open the AI agent.
8. The note body scrolls with the arrow keys or `j`/`k` (`pgup`/`pgdown`/`u`/`d`/`g`/`G` also supported).

### 5.5 Note editor (create & edit)

1. `n` in the list opens a blank editor to create a note; `i` in the detail view opens
   the current note for editing.
2. `Tab` switches focus between Title and Content.
3. `Ctrl+S` saves the note to PostgreSQL (`Create` or `Update`) asynchronously and
   opens the saved note in the detail view.
4. Title cannot be empty.
5. `Esc` cancels and returns to the previous view.

### 5.6 AI agent, free OpenRouter model picker, and Run PRD

1. The agent can use these tools: `read_file`, `write_file`, `list_files`,
   `run_command`, and `get_project_info`.
2. Tool paths must stay inside the workspace folder. Traversal (`..`), outside
   absolute paths, sibling prefix paths, and symlinks pointing outside the workspace
   are rejected.
3. `run_command` runs in the workspace with `os.Environ()`, a 120 second timeout, and
   output capped at 6000 characters.
4. The agent stops after 12 tool rounds and returns what it has so far.
5. A failing tool returns an error message to the model instead of crashing.
6. The agent uses `OPENROUTER_API_KEY` and `OPENROUTER_MODEL` (or `AI_MODEL`),
   defaulting to `openrouter/free`.
7. Users can open the free model picker via `m` (from list/detail), `Ctrl+K`, or
   typing `/model` (or `/models`) in the AI agent view:
   - Fetches free models live from OpenRouter `GET <baseURL>/models`, keeping models
     with zero prompt/completion pricing, `:free` suffix, or `openrouter/free`
     (pinning `openrouter/free` first).
   - Falls back to a built-in `DefaultFreeModels` list with a status notice if live
     fetching fails or is offline.
   - Supports live filtering by model ID or name, `↑`/`↓` navigation, `Enter` to
     switch the active model at runtime (`agent.SetModel`), `Ctrl+R` to refresh from
     OpenRouter, and `Esc` to cancel.
   - Displays model ID, name, context length, and marks the active model.
8. Users can run a PRD obtained from any row in `public.markdown` by pressing `p` in
   the notes list or detail view:
   - Loads the latest note content from PostgreSQL (when connected) and opens a Run PRD
     confirmation screen showing note ID, title, line/char count, preview, and active model.
   - `Tab` toggles saving the note content to `workspace/PRD.md` inside the workspace folder before
     execution (default: off so existing `PRD.md` files are not overwritten silently).
   - The `workspace/` folder is created automatically if it does not exist yet
     (overrideable via `WORKSPACE_DIR`).
   - All AI agent outputs, exported `.md` notes, and saved `PRD.md` files are written inside `workspace/`.
   - Accepts optional extra user instructions and allows switching the free model via `Ctrl+K`.
   - `Enter` starts a fresh AI agent session with a structured PRD execution prompt and
     switches to the AI agent view (`loading...` while running). `Esc` cancels.

### 5.7 Data

Notes live in a PostgreSQL table `public.markdown` with columns:
`id`, `title`, `content`, `created_at`, `updated_at`.

Schema migration is provided in `migrations/001_create_markdown.sql`
(`CREATE TABLE IF NOT EXISTS public.markdown` plus index on `(updated_at DESC, id DESC)`).

The app supports:

- listing all notes, newest first
- getting one note by id
- searching notes where the title or content contains the search text (case-insensitive)
- creating a new note
- updating an existing note

## 6. Non-functional requirements

- Keyboard-only use; mouse support is optional.
- The UI must stay responsive while a database query, model fetch, or AI call runs (show `"loading..."`).
- All file writes from the AI must be limited to the workspace folder.
- Build and run with Go. The project uses Go modules.
- The app must start with `./run.sh` or `go run .`.

## 7. Current implementation notes

- `main.go`: single entry point that loads config, connects to PostgreSQL (keeping the
  app running on empty URL or connection error), initializes the workspace toolbox,
  OpenRouter client, and agent, and starts the Bubble Tea program with an alternate screen.
- `internal/config`: loads `.env` from current and parent directories plus environment
  variables, defaulting `OPENROUTER_MODEL` to `openrouter/free` and `OPENROUTER_BASE_URL`
  to `https://openrouter.ai/api/v1`.
- `internal/db`: defines the `Store` interface and PostgreSQL implementation (`pgxpool`)
  with `List`, `Get`, `Search`, `Create`, and `Update` on `public.markdown`.
- `internal/tui`: Bubble Tea model with list view, detail view (Glamour + raw toggle),
  note editor, search, `.md` export sanitization, AI agent view, free OpenRouter
  model picker, and Run PRD confirmation view (`prd.go`).
- `internal/ai`:
  - `client.go`: OpenRouter chat completions client (`ChatClient` interface).
  - `models.go`: live free model listing (`ModelLister` interface) and `DefaultFreeModels` fallback.
  - `agent.go`: thread-safe agent loop (`MaxToolRounds = 12`, runtime `Model()`/`SetModel()`).
  - `tools.go`: five workspace-confined tools with `os/exec` (`os.Environ()`), 120s timeout, and 6000-char output cap.
- `migrations/001_create_markdown.sql`: creates `public.markdown` if it does not exist.
- `run.sh`: starts the app via `exec go run . "$@"`.
- `README.md`: setup, environment variables, migration instructions, and keyboard shortcuts.
- Tests:
  - `internal/ai/tools_test.go`: tool schemas, workspace boundary/symlink escape blocking, `run_command` output cap, project info, 12-round stop, and failing tool handling.
  - `internal/ai/models_test.go`: free model filtering/sorting and runtime `SetModel`.
  - `internal/config/config_test.go`: `.env` precedence and `openrouter/free` default fallback.
  - `internal/tui/model_test.go`: empty DB URL notice, list/search/detail/raw/export flow, filename sanitization, and model picker filtering/switching with fake/mock clients.
  - `internal/tui/prd_test.go`: PRD prompt building, saving `./PRD.md`, running a PRD from a selected database note, and blocking runs without `OPENROUTER_API_KEY`.

## 8. Completed gaps and future work

Completed:

1. Cleaned up `run_command` to use `os/exec` with `os.Environ()`, 120s timeout, and 6000-char cap.
2. Consolidated to a single entry point in `main.go` (no duplicate `probe.go`).
3. Added `migrations/001_create_markdown.sql` to create `public.markdown` if missing.
4. Added in-app note create (`n`) and edit (`i` / `Ctrl+S`) flows backed by PostgreSQL.
5. Added unit tests using fake `db.Store`, fake `ai.ModelLister`, and mock `ai.ChatClient`.
6. Set default AI model to `openrouter/free`, documented configuration in `README.md`,
   and added an in-app picker for free OpenRouter models.

Potential next work:

1. Add a delete-note flow with confirmation.
2. Persist the selected OpenRouter model across restarts.
3. Add integration tests for `internal/db` against a test PostgreSQL database.

## 9. Acceptance criteria

- The app builds with `go build ./...`.
- All tests pass with `go test ./...`.
- The list shows notes when the database has rows.
- Search filters the list locally and searches on the server when confirmed.
- The detail view shows rendered Markdown and toggles to raw with `r`.
- Users can create and edit notes in-app and save them to PostgreSQL.
- Export writes a valid `.md` file next to the app with a sanitized filename.
- Users can open the free OpenRouter model picker, filter models, and switch models at runtime.
- Users can select a database note and run it as a PRD with the AI agent (with optional `./PRD.md` export).
- Path escapes from the workspace (including symlinks and sibling prefixes) are blocked.
- The agent stops cleanly after 12 tool rounds.

# Neon Markdown Notes

Terminal UI (TUI) for browsing, searching, creating, editing, and exporting Markdown notes stored in PostgreSQL, with an embedded workspace-scoped AI agent.

## Quick start

```sh
./run.sh
# or
go run .
```

## Configuration

The app reads `.env` from the current directory first, then the parent directory (process environment variables always take precedence).

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `DATABASE_URL` | For notes | *(empty)* | PostgreSQL connection string. If empty, the app starts and shows `not connected to database`. |
| `OPENROUTER_API_KEY` | For AI agent | *(empty)* | OpenRouter API key used by the embedded AI agent. |
| `OPENROUTER_MODEL` | No | `openrouter/free` | OpenRouter model identifier (also accepts `AI_MODEL`). Can be changed in-app from the free model picker (`m` or `Ctrl+K` / `/model`). |
| `OPENROUTER_BASE_URL` | No | `https://openrouter.ai/api/v1` | Override the OpenRouter API base URL. |
| `WORKSPACE_DIR` | No | `./workspace` | Root folder for AI agent outputs, exported `.md` notes, and saved `PRD.md` (created automatically if missing). |

## Database schema

Apply the migration to create `public.markdown` if it does not exist:

```sh
psql "$DATABASE_URL" -f migrations/001_create_markdown.sql
```

## Keyboard shortcuts

### Notes list
- `↑`/`↓` or `j`/`k`: move selection
- `Enter`: open note
- `/`: start search (live local filter; `Enter` runs server search; `Esc` clears)
- `r`: reload notes from PostgreSQL
- `n`: create a new note
- `p`: run selected database note as `PRD.md` with the AI agent
- `m`: choose a free OpenRouter AI model
- `a`: open the AI agent
- `q` or `Ctrl+C`: quit

### Note detail
- `↑`/`↓` or `j`/`k`: scroll note body
- `r`: toggle rendered (Glamour) / raw Markdown
- `e`: export note to `<sanitized_title>.md`
- `i`: edit note in-app (`Tab` switch field, `Ctrl+S` save, `Esc` cancel)
- `p`: run this note as `PRD.md` with the AI agent
- `m`: choose a free OpenRouter AI model
- `a`: open the AI agent
- `Esc` or `Backspace`: return to notes list

### Run PRD from database note
- `Enter`: execute the selected note's PRD with the AI agent (starts a fresh agent session; outputs go inside `workspace/`, created automatically if missing)
- `Tab`: toggle saving the note content to `workspace/PRD.md` before running (default: off)
- Type optional extra instructions for the agent
- `Ctrl+K`: choose a free OpenRouter AI model
- `Esc`: cancel

### AI agent
- `Enter`: send prompt (up to 12 tool rounds per turn)
- `Ctrl+K` or `/model`: open the free OpenRouter model picker
- `PgUp`/`PgDown`: scroll conversation
- `Esc`: return to previous view

### OpenRouter free model picker
- Type to filter free models by ID or name
- `↑`/`↓`: move selection
- `Enter`: switch active AI model
- `Ctrl+R`: refresh the free model list from OpenRouter
- `Esc`: cancel

## Development

```sh
go build ./...
go test ./...
```

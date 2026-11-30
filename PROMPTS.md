# AI Usage

This project was built with **Claude Code** (CLI) as an AI pair programmer.

## How I worked

- **One session per phase:** backend, frontend, and Docker/docs. A shared `CLAUDE.md` at the repo root gave each session the project context, conventions, and current status.
- **AI-assisted TDD:** for each unit, the agent wrote the tests first. The production code was written outside the agent sessions, then reviewed and adjusted by me until the tests passed.
- **Delegated to the agent:** the CSS, doc comments, Dockerfiles and docker-compose, the CI workflow, and the README draft.
- **Code reviews:** the agent reviewed both the backend and the frontend. I decided which findings to apply (with regression tests) and which to defer to the README's *Possible improvements* section.

## Transcripts

The full session transcripts are in [`docs/ai-sessions/`](docs/ai-sessions/):

- `01-backend.txt`
- `02-frontend.txt`
- `03-docker-docs.txt`
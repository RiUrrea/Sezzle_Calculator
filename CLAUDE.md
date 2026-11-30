# Sezzle take-home: full-stack calculator

## Goal
Calculator app: React (TypeScript) frontend consuming a Go REST microservice.
Operations: add, subtract, multiply, divide, plus power, square root, percentage.
Priorities: correctness, clarity, maintainability, tests. Time budget 2-4 hours.

## Structure
- backend/  Go service, standard library only unless a dependency is clearly justified
- frontend/ React + TypeScript (Vite), tests with Vitest + Testing Library
- docs/ai-sessions/ exported AI transcripts

## Conventions
- Idiomatic Go: small packages, explicit error handling, table-driven tests
- Domain logic separated from HTTP so it can be tested on its own
- Errors returned as JSON with a stable error code
- Do not commit or push; the developer reviews and commits every change

## Status
- [ ] Backend
- [ ] Frontend
- [ ] Docker, README, PROMPTS.md
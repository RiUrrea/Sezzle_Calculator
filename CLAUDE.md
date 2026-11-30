# Sezzle take-home: full-stack calculator

## Goal
Calculator app: React (TypeScript) frontend consuming a Go REST microservice.
Operations: add, subtract, multiply, divide, plus power, square root, percentage.
Priorities: correctness, clarity, maintainability, tests. Time budget 2-4 hours.

## Structure
- backend/  Go service, standard library only unless a dependency is clearly justified
- frontend/ React + TypeScript (Vite), tests with Vitest + Testing Library
- docs/ai-sessions/ exported AI transcripts

## How we work (AI-assisted TDD)
- The developer writes all production code (Go domain and handlers, React components and API client).
- The AI's role: challenge designs, write tests from the developer's spec, explain Go/TypeScript concepts, review code, and generate boilerplate (scaffolding, Docker, CI, README drafts).
- Never write or modify production code unless explicitly asked. When the developer is stuck, give hints or explain the concept before offering a solution.
- Tests must not be weakened to make them pass.
- Do not commit or push; the developer reviews and commits every change.

## Conventions
- Idiomatic Go: small packages, explicit error handling, table-driven tests
- Domain logic separated from HTTP so it can be tested on its own
- Errors returned as JSON with a stable error code

## Status
- [ ] Backend
- [ ] Frontend
- [ ] Docker, README, PROMPTS.md
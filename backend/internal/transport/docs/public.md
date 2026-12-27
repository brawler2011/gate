Public HTTP API for Gate automation, CLI tools, bots, and MCP integrations.

### Authentication
Pass your personal or organization API key in the `Authorization` header:
```http
Authorization: Bearer gate_<prefix>_<secret>
```

### Scopes
- `contests:read` — read contests, scoreboards, members, teams, announcements, clarifications, and `/ws/contests`
- `contests:write` — create/update contests, problems in contests, announcements, clarification answers, invitations, teams
- `contests:moderate` — block/unblock problems for users, update submissions, rejudge contests, manage contest members
- `submissions:read` — list/read contest submissions, download outputs, and `/ws/submissions`
- `submissions:import` — import participant submissions into organization contests (organization API keys only)
- `problems:read` — browse problems, packages, languages, and system library
- `problems:write` — create/edit/build problem drafts, preview statements, and `/ws/imports`
- `organizations:read` — read organizations, members, folders, and teams

`GET /api/users/me` is available to any valid API key.

### WebSocket
Connect to `/ws/contests?contestId=<uuid>`, `/ws/submissions?contestId=<uuid>`, or `/ws/imports?importId=<uuid>` with the same `Authorization: Bearer gate_...` header.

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
- `submissions:write` — organization keys only. POST to `/submissions` or `/submissions/outputs` with `user_id` set to the participant UUID. The contest must belong to the organization. Normal participant rules apply, and Gate records the key ID for audit.
- `submissions:read` — list/read contest submissions, download outputs, and `/ws/submissions`
- `problems:read` — browse problems, packages, languages, and system library
- `problems:write` — create/edit/build problem drafts, preview statements, and `/ws/imports`
- `organizations:read` — read organizations, members, folders, and teams

`GET /api/users/me` is available to any valid API key.

### WebSocket
Connect to `/ws/contests?contestId=<uuid>`, `/ws/submissions?contestId=<uuid>`, or `/ws/imports?importId=<uuid>` with the same `Authorization: Bearer gate_...` header.

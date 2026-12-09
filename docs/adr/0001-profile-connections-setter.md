# 1. Profile receives connections through a setter

Status: accepted, 2026-12-09

## Context

Every dependency of a module arrives through `New` (AGENTS.md, "Module, New, Register"). Profile breaks that rule once: `internal/server` builds profile, then connections with profile as an argument, then calls `profileModule.SetConnectionsService(connectionsModule)`.

The cycle is real. Connections depends on profile: it reads `Summaries` and `Photos` and calls `RemoveFollowsBetween`. Profile depends on connections: `PATCH /profile/me` accepts `birthDate`, `openTo` and `intent`, and saves them through `connections.UpdateConnectionPreferences` in the same transaction that writes `gender`.

That transaction matters. Dating needs a birth date, an adult age and a gender (`internal/connections/preferences.go`, the `ModeDating` check). A client that sends `gender` and `openTo: ["dating"]` in one PATCH expects both to be saved or neither. If profile wrote gender and then called connections after commit, a failing dating check would leave a saved gender and an error. If connections read gender before profile wrote it, the dating check would reject a valid request.

## Decision

Keep the setter. Profile declares the small `connectionService` interface, connections satisfies it, and the server wires it after both modules exist. No other module may add a setter.

## Consequences

- Profile's zero value and its tests work without connections: the PATCH fields that need it are simply never sent in those tests.
- The setter can be removed only by deprecating `birthDate`, `openTo` and `intent` on `PATCH /profile/me` in favour of `PATCH /connections/me`, and moving the gender-and-dating rule to one place. That is a client-visible change, tracked in Linear as UNI-363.

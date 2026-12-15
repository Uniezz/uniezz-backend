# Plan: AI moderation of chat messages

Screen chat messages for harassment, hate and threats with OpenAI's `omni-moderation` model, in the background. Remove messages that cross a threshold, count a strike against the author, and ban automatically on the third strike, with every automatic ban going to a moderator for review. Swearing on its own is allowed, so the word blocklist is removed from chat.

Status: proposal, agreed in outline (option B below). Open questions at the end must be settled before code.

## Goals

- Students are not harassed, threatened or targeted for their nationality, politics, religion, gender or orientation in chats ("бандерівець" used as a slur is in scope).
- Swearing that is not aimed at anyone is fine. The blocklist in `internal/text/blocklist` goes from chat.
- Sending stays as fast and as reliable as today. A short delay before a bad message disappears (one to two minutes) is acceptable.
- No automatic ban is final: a moderator sees each one and can undo it.

Out of scope for this plan: posts, comments, profiles, study content, images. The design leaves room for them (see "Later").

## Why `omni-moderation`

| | `omni-moderation` | Gemini Decisions API | Word list | Self-hosted model |
|---|---|---|---|---|
| Cost | free | about $0.10 per 1M input tokens | free | servers and RAM |
| Setup | one `POST /v1/moderations` | prompt design per question | none | Python service or ONNX |
| Catches insults without swear words | yes | yes | no | yes |
| Training on our data | no (API data is not used for training) | free tier may be | n/a | n/a |
| Custom questions | no, fixed categories | yes | n/a | no |

We need fixed, popular categories (harassment, hate, threats), not custom questions, so `omni-moderation` is the simplest fit. Ukrainian is not in OpenAI's list of strongest languages, which is why the rollout starts in shadow mode.

Data note: OpenAI does not train on API data but may keep it for up to 30 days for abuse monitoring. Chat messages therefore go to a third-party processor, and the privacy policy must say so before enforcement is switched on.

## Options considered

**A. Chat enqueues one job per message.** Chat would call OpenAI and remove the message, but strikes and bans belong to `moderation`, which is built after `chat` and already depends on it. Reaching back would need a callback wired after construction, which `AGENTS.md` forbids.

**B. Moderation pulls unscreened messages on a schedule (chosen).** `moderation` already depends on `chat`, so it can call chat's exported methods. Chat's send path does not change, and an OpenAI outage only delays screening.

## How it works

```mermaid
flowchart LR
    S[Student sends message] --> C[chat: store message<br/>screened_at = NULL]
    C --> D[(chat_messages)]
    C --> R[Recipients get it live]

    T[[Every minute:<br/>moderation-screen-chat]] --> P[chat.PendingScreening<br/>oldest 100 unscreened]
    D -.-> P
    P --> O{{OpenAI<br/>/v1/moderations<br/>one batch request}}
    O --> E{Score over threshold<br/>in a counted category?}

    E -- no --> M[chat.MarkScreened]
    E -- "yes, shadow mode" --> L[Record scores only] --> M
    E -- "yes, enforce mode" --> X[chat.RemoveMessage<br/>tombstone + live update]
    X --> F[Classifier report<br/>with snapshot and scores]
    F --> K{Strikes in<br/>last 30 days >= 3?}
    K -- no --> M
    K -- yes --> B[auth.Ban<br/>+ auto-ban report at top of queue]
    B --> M

    F --> Q[(Moderator queue)]
    B --> Q
    Q --> V{Moderator review}
    V -- dismiss --> U[Strike removed;<br/>unban if it was the auto-ban]
    V -- confirm --> W[Stays removed / banned]
```

```mermaid
sequenceDiagram
    autonumber
    participant J as moderation job
    participant C as chat module
    participant O as OpenAI
    participant A as auth module

    J->>C: PendingScreening(limit 100)
    C-->>J: messages (id, author, body)
    J->>O: POST /v1/moderations (input: [bodies])
    O-->>J: category scores per message
    loop each flagged message (enforce mode)
        J->>C: RemoveMessage(id)
        J->>J: create classifier report, count strikes
        alt third strike in 30 days
            J->>A: Ban(author)
            J->>J: create auto-ban report for review
        end
    end
    J->>C: MarkScreened(all ids in batch)
```

### Step by step

1. **Send.** Chat stores the message as today, with a new `screened_at` column left `NULL`. Nothing about sending changes for clients except that `content_not_allowed` is no longer returned.
2. **Pull.** A scheduled job in `moderation` runs every minute and asks chat for the oldest unscreened text messages (`chat.PendingScreening`). A flag column rather than a `(created_at, id)` cursor is deliberate: transactions commit out of order, and a cursor would skip a message that commits after a later one.
3. **Classify.** One `POST /v1/moderations` call per batch, with every body in `input`. The job keeps the per-category scores, not just `flagged`.
4. **Decide.** A message counts when any counted category is over its threshold (see open question 1). Thresholds are named consts in `moderation`.
5. **Act (enforce mode).** In one transaction per message: remove the message through `chat.RemoveMessage` (the existing tombstone path with no owner, so members see it disappear live), create a report with `source = 'classifier'`, the message snapshot and the scores, log a `remove_message` action with no actor, and count the author's strikes.
6. **Ban.** On the third counted strike within 30 days, call `auth.Ban` (staff are skipped, as today) and create an auto-ban report on the user, placed first in the queue.
7. **Mark.** `chat.MarkScreened` sets `screened_at` for the whole batch, including messages that were not flagged.
8. **Review.** Moderators see classifier reports in the existing queue. Dismissing one removes the strike; dismissing an auto-ban report also unbans. Removed messages are not restored.

### Failure handling

- OpenAI down or slow: the job returns an error and the runner retries with backoff. Messages stay unscreened and are picked up on a later run. Chat keeps working.
- OpenAI rate limit: same as above. Batches of 100 keep the request count low.
- No `OPENAI_API_KEY` (local development, tests): screening is off and the job does nothing.
- Message deleted by its sender before screening: skipped and marked screened.
- Two runs overlapping: strike counting and the ban run under a lock on the author (`docs/CONVENTIONS.md`, row locks), so two strikes at once still produce exactly one ban.

## Rollout

| Mode | `MODERATION_SCREENING` | What happens |
|---|---|---|
| Off | `off` | Job does nothing. Default. |
| Shadow | `shadow` | Scores are recorded; no removals, strikes or bans. Run for one to two weeks, then set thresholds from real messages. |
| Enforce | `enforce` | Full flow above. |

## Changes by module

### `chat`

- Migration: `chat_messages.screened_at TIMESTAMPTZ`, existing rows backfilled to `NOW()` so history is not screened, and a partial index `idx_chat_messages_unscreened ON (created_at, id) WHERE screened_at IS NULL AND deleted_at IS NULL`.
- Exported, for `moderation` only: `PendingScreening(ctx, limit)`, `MarkScreened(ctx, ids)`, `RemoveMessage(ctx, id)`.
- Remove the `text.Allowed` call from chat and its `content_not_allowed` error and tests.

### `moderation`

- `screen_chat_task.go`: the scheduled job.
- A small client for `/v1/moderations` behind an unexported interface, so tests use a fake.
- Migration on `reports`: `source TEXT NOT NULL DEFAULT 'student' CHECK (source IN ('student', 'classifier'))`, `scores JSONB`, and a unique index on `(target_type, target_id) WHERE source = 'classifier'` so a retried job does not create a second report. The existing unique constraint does not cover this because `reporter_id` is `NULL` for classifier reports.
- Migration on `moderation_actions`: add `remove_message` to the type `CHECK`.
- Shadow-mode scores: a `screening_scores` table (message id, author id, scores, time) with a cleanup job, since it only grows.
- Queue responses gain `source` and `scores` (additive, not breaking).

### `config` and `server`

- `OPENAI_API_KEY`, `MODERATION_SCREENING` (`off` / `shadow` / `enforce`).
- Pass the client into `moderation.New`.

## Later

- Posts, comments, profile fields and study text: each owner adds the same three methods and the job pulls from each in turn. Until then those modules keep the blocklist.
- Images: `omni-moderation` accepts images in the same request.

## Open questions

1. **Counted categories.** Proposed: `harassment`, `harassment/threatening`, `hate`, `hate/threatening`, `violence`, `sexual/minors`. Not counted: `self-harm` (a student in crisis needs help, not a ban; maybe alert a moderator), `sexual` between adults in private chats.
2. **Strike window.** Proposed 30 days.
3. **Dismissed report.** Proposed: the strike is removed, the message stays removed.
4. **Message kinds.** Text only, or also poll questions and event captions?
5. **What members see.** The same tombstone as a sender's delete, or a distinct "removed by moderation" marker (a client-visible field)?
6. **Privacy policy.** Who updates it before enforce mode is switched on?

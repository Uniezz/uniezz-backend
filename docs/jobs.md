# Background jobs

`internal/jobs` runs durable tasks inside the API process. Jobs live in the `jobs` table; the database is the source of truth, and the in-process wakeup only shortens pickup time.

## Words

- **Task**: a named operation with a typed payload. The args struct names it through `Kind()`, e.g. `ImportAvatarArgs` is `profile.import-avatar.v1`.
- **Handler**: the function that performs a task.
- **Job**: one row in `jobs`, i.e. one request to run a task with a payload.
- **Worker**: a goroutine that claims jobs and runs their handlers. `JOB_WORKERS` (default 1) sets how many run at once.

## Adding a task

Everything lives in the module that owns the work, in `<task>_task.go`:

```go
type SendDigestArgs struct {
    UserID uuid.UUID `json:"userId"`
}

func (SendDigestArgs) Kind() string { return "feed.send-digest.v1" }

func (m Module) sendDigest(ctx context.Context, args SendDigestArgs) error {
    // Return nil on success, an error to retry, jobs.Permanent(err) to give up.
}
```

Register the handler in the module's `New`; registering the same task twice fails startup:

```go
err := jobs.Register(runner, m.sendDigest, jobs.Options{Timeout: 30 * time.Second, MaxAttempts: 5})
```

Enqueue inside the transaction that makes the job necessary. `Enqueue` joins the transaction carried by `ctx` (see [conventions](CONVENTIONS.md#dependencies-and-transactions)), and its insert also sends `NOTIFY jobs`. PostgreSQL delivers the notification only when the transaction commits, and drops it on rollback, so there is nothing to call after the commit:

```go
err := m.tx.WithTx(ctx, func(ctx context.Context) error {
    // ... your writes ...
    return runner.Enqueue(ctx, SendDigestArgs{UserID: id})
})
```

`Register` takes the args type from the handler, so a handler with the wrong argument type does not compile. Changing the payload in a way old rows cannot decode needs a new task name (`.v2`).

Handlers must be safe to run twice (delivery is at least once): a worker can finish the work and crash before it records success.

## Scheduling

Run a task on a fixed interval by registering it, then scheduling it in the module's `New`:

```go
err := jobs.Schedule(runner, "media-cleanup", CleanupArgs{}, time.Hour)
```

Every poll interval the runner computes the current slot (`now` truncated to the interval) and inserts one job with `unique_key = <name>@<slot>`. The unique index makes the insert a no-op when the slot already has a job, so the task runs once per slot however many API instances run, and a restart does not repeat it. The job then goes through the normal queue: retries, leases and error reports apply. A slot can start up to one poll interval late.

The name is a lowercase slug of at most 50 characters, unique per schedule. One task can have several schedules with different args. A set of targets that changes at runtime gets one schedule whose task enqueues a job per target, as `study-import-professors` does for every university with a POL-on institution.

## How the runner works

```mermaid
flowchart LR
    P[Producer: Enqueue in tx, commit] -- NOTIFY jobs --> N[Listener: LISTEN jobs]
    N --> C[(wake channel, buffer 1)]
    T[Ticker, every JOB_POLL_INTERVAL] --> L
    C --> L{Worker loop}
    L -- drain --> Q[(jobs table)]
    Q -- claimed job --> H[Handler with timeout]
    H -- nil --> OK[succeeded]
    H -- error --> R[pending, available_at = now + backoff]
    H -- Permanent / last attempt / panic --> F[failed]
```

`Runner.Run(ctx)` starts `JOB_WORKERS` goroutines and a listener, and waits for all of them to stop. The listener holds one connection of its own with `LISTEN jobs` and turns every notification into a wakeup. Every API instance listens, so a job enqueued by one instance wakes the others too. When the connection drops, the listener reports the error, waits 5 s and reconnects, and it wakes the workers once after each connect to pick up anything committed while it was away. Each worker repeats:

1. **Drain**: claim and run jobs one by one until none is due. This also runs right after startup, so jobs committed before a restart are picked up without a wakeup.
2. **Wait** for whichever comes first:
   - the context is cancelled (shutdown): return;
   - a value on the wake channel: drain again;
   - the ticker fires (every `JOB_POLL_INTERVAL`, default 30 s): drain again. This catches due retries and expired leases, and any notification lost while the listener reconnected.

Each poll touches the database, so a short interval keeps a scale-to-zero database (Neon) awake. Set a longer `JOB_POLL_INTERVAL` (e.g. `5m`) where idle cost matters more than pickup delay; notifications still start new jobs immediately. The listener keeps one connection open at all times, and `LISTEN` needs a direct or session-mode connection: it does not work through a transaction-mode pooler.

The wake channel has a buffer of one, and a wakeup never blocks: if one is already waiting, another adds nothing. A wakeup only means "look at the table"; the job itself is always read from PostgreSQL. A worker that claims a job also wakes the channel, so an idle second worker joins in when there is more work.

### Claiming

One statement picks the oldest due job of a registered kind and marks it running:

- `FOR UPDATE SKIP LOCKED` makes concurrent workers skip a row another worker is claiming, so two workers never get the same job.
- `attempts` is incremented, `locked_until` is set to now + lease (the longest task timeout + 30 s), and a fresh `execution_token` is written.
- A job is due when it is `pending` with `available_at <= now`, or `running` with an expired lease (its worker died).

The claim commits before the handler runs, so no transaction stays open during network or storage I/O.

### Finishing

The handler runs with the task's timeout. Then the worker records the result, always with `WHERE id = $1 AND execution_token = $2`. If the lease expired and another worker re-claimed the job, the token no longer matches and the stale result is ignored.

| Outcome | New state |
|---------|-----------|
| `nil` | `succeeded` |
| error, attempts left | `pending`, `available_at` = now + backoff: 10 s doubling up to 10 min, randomised to between half and the full delay |
| `jobs.Permanent(err)`, last attempt, panic, payload that does not decode | `failed`, reported to Telegram and PostHog |
| lease expired and no attempts left | `failed` without running |

A retry does not block the worker: it moves on to other due jobs.

### Shutdown

On SIGTERM, `main` stops the HTTP server first, then cancels the runner's context. Workers stop claiming; a running handler sees its context cancelled, and its job goes back to `pending` for the next start (or fails if that was its last attempt). `main` waits for the workers within the shutdown timeout.

## Observability

Every finished attempt is logged with `job_kind`, `job_id` and `attempt`. Retries are `WARN`; final failures go through `telemetry.ReportError`, which posts to the Telegram alerts topic and creates a PostHog exception. Pending jobs of a kind with no registered handler are reported once at startup.

Every finished attempt also records two OpenTelemetry metrics tagged with `kind`: `jobs.finished` (a counter, tagged `status` = `succeeded`, `retried` or `failed`) and `jobs.duration` (a histogram in milliseconds).

## Tasks

| Kind | Owner | What it does |
|------|-------|--------------|
| `profile.import-avatar.v1` | profile | Copies the USOS photo of a new account into our storage and sets it as the avatar, unless the student already chose one. |
| `media.cleanup.v1` (hourly) | media | Marks uploads still `pending` after an hour as `deleting`, then deletes the object and row of every `deleting` media. Failures stay `deleting` for the next run. |
| `feed.prune-request-keys.v1` (daily) | feed | Deletes idempotency keys older than 24 hours, so a key is honoured for 24 to 48 hours. |
| `jobs.prune.v1` (daily) | jobs | Deletes `succeeded` jobs older than 7 days and `failed` jobs older than 30 days. |
| `moderation.prune-actions.v1` (daily) | moderation | Deletes moderation log entries older than 365 days. |
| `moderation.send-statement.v1` | moderation | Emails a student the statement of reasons (DSA Article 17), with the ground and the moderator's note, after a moderator bans them or removes their post, comment, file, course, course comment, professor review, dorm review or chat message, and tells them when a ban is lifted. Queued once per ban and per lifted ban, together with a moderation push; a student without an email is skipped. |
| `study.import-all-programmes.v1` (monthly) | study | Enqueues `study.import-programmes.v1` for every university with a POL-on institution. |
| `study.import-programmes.v1` | study | Reads the programmes (kierunki) of one university from the POL-on courses API, keeps those it runs or is closing, stores one per level and name with the faculty POL-on names, and hides the ones POL-on dropped. Refuses to hide more than 30% at once. |
| `housing.import-google-place.v1` | housing | Reads a dorm's Google Maps link through the Apify Actor `compass/crawler-google-places` (at most 20 photos, the 30 newest reviews, no reviewer data, Apify stops a run at $0.50, the lowest cap it accepts). Fills only the address and location a moderator left empty, refreshes the Google rating, saves reviews with text without their authors, and copies up to 30 place and review photos as pending candidates. Queued when a dorm gets a new link and by `POST /housing/dorms/{id}/google-import`. Two attempts, because every run costs Apify credit, and none after Apify refuses the run; without `APIFY_TOKEN` it does nothing. |
| `housing.announce-photos.v1` | housing | Posts to the moderation topic of the team Telegram chat how many new dorm photos wait for approval and how many are pending in total. Queued once per student proposal and once per Google Maps import that adds photos. |
| `campaigns.start-due.v1` (every minute) | campaigns | Marks scheduled campaigns whose time has come as sent, writes one delivery per student and channel, and enqueues `campaigns.send-batch.v1` for every 100 of them. |
| `campaigns.send-batch.v1` | campaigns | Sends one campaign on one channel to up to 100 students: a push with an entry in the notification list, or a Resend batch to those who still agree to news by email. A retry skips sent deliveries, and Resend ignores a repeated batch. |
| `campaigns.nudge.v1` (hourly) | campaigns | Sends one push, once ever, to students who finished onboarding 24 to 48 hours ago and have not messaged, followed, swiped, added a programme, rated, liked or commented. |
| `chat.fetch-link-preview.v1` | chat | Fetches the first https link of a new message through `safehttp` (public addresses on port 443 only, 3 redirects, 3 s, 512 KiB of HTML), stores title, description, site name and a copy of the image, then publishes `message.updated`. A refused or empty page is stored as `failed` and not retried for a day. |
| `chat.prune-link-previews.v1` (daily) | chat | Deletes `failed` previews older than a day and previews older than 30 days that no live message shows, with their images. |
| `chat.finish-live-locations.v1` (every 5 minutes) | chat | Ends up to 200 expired live locations per run: copies the last position into the message, deletes the live row and publishes `message.updated`. The next run takes the rest. |
| `chat.join-meetup-chat.v1` | chat | Adds a student who joined a meetup to its group chat, creating the chat with the meetup's goal as its name on the first join, and writes a member_joined message. |
| `chat.leave-meetup-chat.v1` | chat | Takes a student who left a meetup out of its group chat and writes a member_left message; a chat that is gone or already left is skipped. |
| `chat.archive-meetup-chat.v1` | chat | Takes every member out of a meetup's group chat, so it leaves their lists and nobody can write; the messages stay for reports. |
| `meetups.remind-requests.v1` (every 5 minutes) | meetups | Sends the author one push per meetup when requests sent earlier still wait 2 hours before the start and there is a free place. |
| `meetups.archive-chats.v1` (every 15 minutes) | meetups | Enqueues `chat.archive-meetup-chat.v1` for up to 200 meetups that ended or were canceled 48 hours ago. |
| `meetups.announce-meetup.v1` | meetups | Posts a new student meetup (goal, place, time, places) to the moderation topic of the team Telegram chat. Official meetups are not posted. |
| `meetups.nearby.v1` (hourly) | meetups | At 18:00 Warsaw time tells verified adults how many meetups were created in their city in the last day that they can still join, without those by students they follow, which had their own push. It counts as the one push a day that calls a student back. |
| `study.new-reviews.v1` (hourly) | study | At 12:00 Warsaw time tells students who rated or reviewed a professor that someone else wrote a review in the last day, without saying who: one push per student, about the professor reviewed last. |
| `housing.new-reviews.v1` (hourly) | housing | The same for dorms. |

## Operations

Failed jobs stay in the table with `last_error`. Inspect them:

```sql
SELECT id, kind, attempts, last_error, finished_at
FROM jobs
WHERE status = 'failed'
ORDER BY finished_at DESC;
```

After fixing the cause, retry one deliberately:

```sql
UPDATE jobs
SET status = 'pending', attempts = 0, available_at = NOW(), finished_at = NULL
WHERE id = '<job id>' AND status = 'failed';
```

Check backlog age before raising `JOB_WORKERS`:

```sql
SELECT kind, count(*), min(available_at)
FROM jobs
WHERE status = 'pending' AND available_at <= NOW()
GROUP BY kind;
```

# Observability

The API reports to PostHog, the same EU project as the web and mobile apps: logs, traces and metrics over OpenTelemetry (OTLP/HTTP), and errors as `$exception` events through `posthog-go`. Unexpected errors also go to the Telegram alerts topic. Everything is written to stdout as JSON too, so `docker logs` keeps working when PostHog is unreachable.

Only production reports to PostHog. Staging, local runs and tests have none of the variables below: logs go to stdout only, nothing is exported, and staging errors reach the team only through Telegram, if its alerts topic is listed.

## What goes where

| Signal | Where it comes from | stdout | PostHog |
| ------ | ------------------- | ------ | ------- |
| Request log | `telemetry.Middleware`: one record per request with `method`, `route` (the pattern, not the path), `status`, `duration_ms`, `client_ip`, `request_id`, `trace_id`, `span_id`. 5xx is `ERROR`, 4xx `WARN`, the rest `INFO`. `/healthz/*` is not logged. | yes | Logs, if `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` is set |
| Other logs | `slog`, with `service`, `env` and `version` on every record | yes | Logs |
| Traces | `otelhttp` server span per request, named `GET /route`; `otelpgx` child span per query. `/healthz/*` is not traced. | — | Traces, if `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` is set |
| Metrics | `telemetry.RecordCount`, `RecordGauge` and `RecordDuration` (jobs, chat streams, study imports), plus the HTTP server metrics of `otelhttp` | — | Metrics (open alpha), if `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` is set |
| Errors | `telemetry.ReportError` for unexpected failures (5xx responses, USOS login failures, failed background jobs) and recovered panics | `ERROR` record | Error tracking, if `POSTHOG_PROJECT_TOKEN` is set |

4xx responses are expected and never create exceptions. Error-level logs stay logs; only `ReportError` and panics create exceptions, so each failure is captured once.

An exception's title is the operation passed to `ReportError` (`panic` for panics), and its description is the scrubbed error text. It carries `operation`, `route`, `request_id`, `trace_id`, `span_id`, `environment`, `version` and the extra attributes given to `ReportError` as properties, so a search by `trace_id` or `request_id` finds its trace and logs. Its distinct ID is the student's ID when the request is signed in and `anonymous` otherwise; it never creates or updates a person profile.

Every response carries `X-Request-ID`: the incoming one if it is 1–64 characters of `A-Z a-z 0-9 . _ -`, a new UUID otherwise. CORS exposes it to the web app.

### Linking to session replay

When the web app sends `X-PostHog-Session-Id` (posthog-js does this for the API host listed in its `tracing_headers` option), an exception from that request carries it as `$session_id` and opens next to the student's replay. The header is taken only if it is 1–64 characters of `A-Z a-z 0-9 . _ -`; anything else is ignored. CORS allows it and `X-PostHog-Distinct-Id`. The distinct ID header is not used: the student comes from the session, never from a header.

`service.name`, `service.version` (the build SHA) and `deployment.environment.name` are the same on logs, traces and metrics; exceptions carry the same values as `environment` and `version`.

## Scheduled jobs

There are no cron monitors. A scheduled job that fails on its last attempt is reported like any other failed job: Telegram alert and PostHog exception. A job that never runs is not detected; `jobs.finished` by `kind` shows it in PostHog Metrics.

## What is never sent

Tokens, OTP and login codes, cookies, `Authorization` headers, USOS consumer secrets, OAuth tokens and verifiers, request and response bodies, raw paths and query strings, and SQL bind values. This holds for stdout, exported logs, trace attributes and PostHog exceptions:

- Log attributes with a sensitive key (`token`, `secret`, `authorization`, `cookie`, `verifier`, `otp`, `code`, …) are replaced with `[REDACTED]`. Messages, errors and panic values are scrubbed for `oauth_verifier=…`, `Bearer …`, `"token":"…"`, passwords in URLs and similar.
- Spans carry the route instead of the raw path (`url.path` is overwritten), and no query string. Queries are traced without bind values; all SQL in this repository is parameterized.
- Exceptions carry no request data, headers, cookies or bodies. Their text and properties go through the same scrubbing and key redaction as logs, and GeoIP is off.

The tests in `internal/telemetry` check each output against a set of representative secrets.

## Configuration (Doppler `prd`)

All values use the PostHog project token (`phc_…`), the public key from **Project settings → General**. It is not a personal API key.

| Variable | Value |
| -------- | ----- |
| `POSTHOG_PROJECT_TOKEN` | `phc_…` |
| `POSTHOG_HOST` | Leave unset: it defaults to `https://eu.i.posthog.com` |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | `https://eu.i.posthog.com/i/v1/traces` |
| `OTEL_EXPORTER_OTLP_TRACES_HEADERS` | `Authorization=Bearer phc_…` |
| `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` | `https://eu.i.posthog.com/i/v1/logs` |
| `OTEL_EXPORTER_OTLP_LOGS_HEADERS` | `Authorization=Bearer phc_…` |
| `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` | `https://eu.i.posthog.com/i/v1/metrics` |
| `OTEL_EXPORTER_OTLP_METRICS_HEADERS` | `Authorization=Bearer phc_…` |
| `OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE` | `delta`: PostHog sums deltas as they come, so a restart or a second API instance never breaks a series |
| `OTEL_SERVICE_NAME` | `uniezz-api` |
| `OTEL_TRACES_SAMPLER` | `parentbased_traceidratio` |
| `OTEL_TRACES_SAMPLER_ARG` | `1.0`, then see [Sampling](#sampling-and-quotas) |

`POSTHOG_PERSONAL_API_KEY` (`phx_…`, scopes `query:read` and `logs:read`, this project only) lets the admin panel read who was active from the request log and which features the app's users open from its events. Without it `GET /stats/activity` and `GET /stats/features` answer 502 and the rest works. `POSTHOG_PROJECT_ID` defaults to the production project.

Remove `SENTRY_DSN`, `SENTRY_ENVIRONMENT`, `SENTRY_RELEASE` and the old Sentry OTLP values from `stg` and `prd`. The deploy job writes the whole config to the server's `.env`, so the next deploy picks the values up. To apply a change without new code, re-run the latest **Deploy production** workflow.

## Sampling and quotas

Only traces are sampled. Request logs, metrics and errors are never sampled.

The server ignores the sampling decision in an incoming `traceparent` (each request starts a new trace and only links the client's), so clients cannot force sampling. `/healthz/*` is neither traced nor logged, and pool-acquire spans are off. Health checks run every 10 s from Docker and Traefik and would otherwise dominate the quota.

Logs and traces share one quota: 10 GB a month free, then $0.25/GB, kept for 14 days. Errors have their own: 100k exceptions a month free. A request log record is about 300 bytes, and a trace is about 1 server span plus one span per query, usually 2–6 spans. Set a billing limit on Logs & Tracing in **Billing** so a traffic spike cannot run up a bill; past the limit PostHog drops new data until the month resets. Lower `OTEL_TRACES_SAMPLER_ARG` once traffic gets close to it.

Metrics are in open alpha: PostHog keeps them for 30 days and may change the setup before general availability.

## PostHog setup (no code)

- **Error alerts:** **Error tracking → Configuration → Alerting → New notification**, on issue created or reopened, to Slack, Discord or a webhook. Telegram already gets every error from the API, so this is optional.
- **Billing limit:** **Billing → Logs & Tracing**, see above.

## Telegram alerts

Production posts unexpected errors to the alerts topic of the team Telegram chat. Deploy results go to the deploys topic from the deploy workflows. Students who finish onboarding, and a daily chart of how many there are, go to the newcomers topic. Dorm photos waiting for approval go to the moderation topic.

- **What alerts:** every `ReportError` and every recovered panic: 5xx responses, USOS login failures and failed background jobs. 4xx responses never alert.
- **What a message holds:** environment, operation, route, version and request ID. The error text is scrubbed like PostHog exceptions and cut to 300 characters; search the request ID in PostHog or `docker logs` for the rest.
- **Noise limits:**
  - one message per operation and route every 10 minutes; the next message says how many were held back;
  - at most 20 messages an hour;
  - alerts that do not fit in the queue are counted and dropped, so a request never waits for Telegram.
- **Configuration:** `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID` and `TELEGRAM_THREAD_ID` in Doppler. `TELEGRAM_THREAD_ID` lists topics as `name:id` pairs, e.g. `alerts:825,deploys:825,newcomers:825,moderation:825`. The API posts only to the `alerts`, `newcomers` and `moderation` topics that are listed, so staging lists only `deploys` and its API posts nothing.

## Server load alerts

Netdata on the production server (`deploy/monitoring`) sends its alerts to the same alerts topic. Besides the stock alerts, which already warn at 90% RAM and 90% disk space, `health.d/uniezz.conf` warns when the CPU averages more than 90% over 5 minutes and turns critical above 97%. That is the signal that the API, and the chat streams of the big automatic groups above all, are more than the server can handle.

- **Configuration:** `NETDATA_TELEGRAM_BOT_TOKEN` and `NETDATA_TELEGRAM_RECIPIENT` in `deploy/monitoring/.env` on the server. The recipient is `chatID:topicID`, e.g. `-1001234567890:825`. Without them Netdata sends nothing.
- **Testing:** `docker compose exec netdata /usr/libexec/netdata/plugins.d/alarm-notify.sh test` posts a test alert in each state.

## Newcomers

- **On onboarding:** the first `PUT /profile/onboarding` of a student queues the `profile.announce-newcomer.v1` job, which posts `👋 New student: Anna Kowalska · UMCS · #142` to the newcomers topic. The number is the student's place among onboarded students who are not deleted or banned. A student deleted before the job runs is not announced; delivery is at least once, so a rare duplicate is possible.
- **Daily chart:** `.github/workflows/daily-stats.yaml` runs `scripts/daily-stats/daily_stats.py` at 20:00 Warsaw time with the `production` environment's Doppler token. It counts onboarded students per day straight from the production database and posts the running total as a chart. The curve is built from current rows, so deleted accounts drop out of past days too. Run it by hand from the Actions tab, or locally with `--out chart.png` to only draw the chart.

## Verifying on production

1. Set the variables above with `OTEL_TRACES_SAMPLER_ARG=1.0` and deploy.
2. Call the API a few times, for example `GET /auth/universities`.
3. In **Logs**, each request has one record with the fields above; filter by `service.name = uniezz-api`.
4. In **Traces**, the request shows a server span with its database query spans.
5. In **Metrics**, `jobs.finished` appears within a minute of a background job.
6. An unexpected error creates one issue in **Error tracking** with `trace_id` and `request_id` properties, and one Telegram alert. To induce one without code, start a login at a university whose USOS key is wrong: `/auth/usos/start` fails upstream, the browser is redirected with `error=provider_unavailable`, and the failure is reported. Panics are covered by the tests in `internal/telemetry`.
7. `docker logs uniezz-prd-api-1` on the server still shows JSON lines.

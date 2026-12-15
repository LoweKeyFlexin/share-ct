# Share CT

The online side of **Controller Tester FGC** (iOS, iPadOS, macOS). Opt-in, beta.

Ships in this order:

1. **Reaction leaderboard**: best reaction-test scores by input source (touch, pad, keyboard, mouse, other).
2. Shared controller layouts.
3. Shared combos.

## Shape

- One small Go binary, one container, one SQLite file. Runs as a non-root user on a
  read-only filesystem, listens on 8080, writes only under `/data` and `/tmp`, logs to stdout.
- Built for `linux/arm64` by GitHub Actions on every push to `main`; the image is public on GHCR.
- Hosted by a friend on a Raspberry Pi. **It may go down.** The app says so.

## What it stores

A random per-device player id, a separate random public `player_ref`, the display name
the player typed, scores with the attempt timings, the app version and device model.
A player report stores the reporter, target, reason and review state. No player email, account,
ads or tracking. Players can rename or erase their data from the app.

## Status

M0 scoring API: players (register, rename, erase), score submission with a server-side
recompute, the board, and a front page that renders it. M1: the board ranks the fastest
single attempt by default and each row carries the winning submission's `device_label` and
`created_at`; erase answers `404` for a player already gone; a score body with an
undeclared field is refused. The app repo is private; this one
is public so the server's behaviour is inspectable and the image builds for free.

## Run

One static binary, configured by environment variables only. No secrets, no config files.

| Variable | Required | Default | Meaning |
| --- | --- | --- | --- |
| `DATABASE_PATH` | yes | — | SQLite file, e.g. `/data/leaderboard.db`. The `-wal` and `-shm` files sit beside it, so the directory must exist and be writable. Unset → exit 2 with a `fatal` log line. |
| `LISTEN_ADDR` | no | `0.0.0.0:8080` | Bind address. |
| `LOG_LEVEL` | no | `info` | `debug`, `info`, `warn` or `error`. |

Logs are JSON lines on stdout, one object per line. Every boot prints, in order:

```
{"msg":"starting","version":"…","commit":"…","go":"go1.23.x","database_path":"/data/leaderboard.db","listen_addr":"0.0.0.0:8080"}
{"msg":"migrations","applied":6,"from":0,"to":6}     ← applied is 0 on every later boot
{"msg":"listening","addr":"[::]:8080"}               ← Linux reports the 0.0.0.0 wildcard as the dual-stack [::]
```

Per request: method, path, status, bytes, ms. Never a query string, header, body or token.
`/healthz` requests are logged at `debug` so the container's own probe stays out of the log viewer.
Startup writes nothing outside the database's directory and `/tmp`; the server never creates
directories. `SIGTERM` drains in-flight requests (8 s) and exits 0.

The compose entry Will runs (image path lowercase, as GHCR requires):

```yaml
  leaderboard:
    image: ghcr.io/lowekeyflexin/share-ct:latest
    container_name: leaderboard
    user: "2000:2000"
    read_only: true
    tmpfs:
      - /tmp
    volumes:
      - /srv/aaronapp/data:/data
    ports:
      - "8080:8080"
    mem_limit: 768m
    cpus: 1.0
    pids_limit: 256
    restart: unless-stopped
    labels:
      - "aaron.visible=true"
    environment:
      - DATABASE_PATH=/data/leaderboard.db
```

**Healthcheck.** The image declares `HEALTHCHECK CMD ["/sharect", "-healthcheck"]` (30 s interval,
3 s timeout): the binary GETs its own `/healthz` and exits 0 on `ok`, because the distroless
runtime has no curl. Compose needs nothing extra.

**Running it yourself** (any machine with Docker; this is the command the CI smoke job uses):

```sh
mkdir -p data && sudo chown 2000:2000 data
docker run -d --name sharect --platform linux/arm64 --user 2000:2000 --read-only --tmpfs /tmp \
  -v "$PWD/data:/data" -p 8080:8080 -e DATABASE_PATH=/data/leaderboard.db \
  ghcr.io/lowekeyflexin/share-ct:latest
curl localhost:8080/healthz   # ok
```

Without Docker: `DATABASE_PATH=/tmp/sharect.db go run ./cmd/sharect`.

**Image tags.** Every push to `main` publishes `:latest` and `:sha-<short>`; pull requests build
the same image and smoke it without pushing.

## API

Every body is JSON, capped at 4 KB. Errors are `{"error":"<code>"}`; a body that parsed
but broke a rule is `422 {"error":"invalid","reason":"<rule>"}`; a bad query is
`400 {"error":"bad_request","reason":"<param>"}`; over a limit is `429` with `Retry-After`
in seconds. `POST /v1/scores` is decoded strictly: a key it does not declare is
`422 {"error":"invalid","reason":"unknown_field"}`, never silently dropped. Authenticated
routes take `Authorization: Bearer <token>`: `401` without a valid token, `403` for another
player's id.

| Route | Auth | Response |
| --- | --- | --- |
| `GET /healthz` | – | `200` `ok` after `SELECT 1`; `503` otherwise. |
| `GET /` | – | The board page: one HTML document, inline CSS, one inline script (CSP hash-pinned) that fetches `/v1/board`. |
| `POST /v1/players` | – | `201 {player_id, token}` |
| `GET /v1/players/{id}` | – | `200 {player_id, player_short, display_name, platform, best:{touch,pad,keyboard,mouse?,other?}, submissions, created_at}` |
| `PATCH /v1/players/{id}` | bearer, own id | `200 {player_id, player_short, display_name, platform}` |
| `PUT /v1/players/{id}/avatar` | bearer, own id | body `{"avatar": "<descriptor>" \| null}`; `200 {avatar}` with what was stored. The descriptor is ids only, never an image: `1:<fighter>:<outfit 1-9>:<color 0-9>[:<gear>[,<gear>…]]`, ids `[a-z0-9-]{1,32}`, at most 4 gear, at most 64 bytes. Anything else is stored as null, never an error. Board rows (`GET /v1/board`, `/v1/recent`, `/v1/drills/board`) carry the player's current `avatar` or null. |
| `DELETE /v1/players/{id}` | bearer, own id | `204`, the player and every submission erased; `404` when the id is unknown, an already-erased player included, which the app treats as finished too |
| `POST /v1/scores` | bearer | `201 {submission_id, rank, board_size, reaction_crown_earned}`; `200` with the original row on a repeated `client_id`; `422 reason unknown_field` on any key outside the twelve declared |
| `GET /v1/board` | – | `200 {source, window, entries:[{rank, player_ref, player_short, display_name, score, best_ms, avg_ms, accuracy, tier, platform, device_label, created_at}]}`; `?sort=fastest` (default) or `score`, see below |
| `GET /v1/recent` | – | `200 {source:"recent", window:"all", entries:[...]}`; every entry also has `player_ref`. |
| `POST /v1/reports` | bearer | `201 {report_id}` after a new report is stored; `202 {report_id}` for an identical earlier report |
| anything else | – | `404 {"error":"not_found"}` |

### Register a player

The device mints nothing itself: it sends a display name and gets an opaque id and a
bearer token back. Only `sha256(token)` is stored; a lost token means a new player.
Display names follow the app's username rules: trimmed, 3–20 characters, letters, marks, numbers
and spaces, reserved handles (`ADMIN`, `NO NAME`, `CT`, …) refused. Names matching the
versioned ASCII content policy are also refused. Ten registrations a
day per IP.

```sh
curl -sS -X POST https://ct.bond-haus.com/v1/players \
  -H 'Content-Type: application/json' \
  -d '{"display_name":"Aaron","platform":"ios"}'
# {"player_id":"6f1a2b3c-4d5e-4f60-8a7b-9c0d1e2f3a4b","token":"…43 chars…"}
```

`reason` on 422: `name_too_short`, `name_too_long`, `name_invalid_characters`, `name_reserved`,
`name_inappropriate`, `platform`
(`ios`, `mac`, `windows` or `android`).

The content-policy refusal is the same on registration and rename:
`422 {"error":"invalid","reason":"name_inappropriate"}`. It never echoes the
submitted name. An empty or whitespace-only name is still accepted as anonymous.
The embedded policy has format `CT-NAME-FILTER` v1, normalization
`ASCII_UPPER_SPACE_V1`, and matching revision `ASCII_NAME_CANDIDATES_V3`; its
SHA-256 is `847845bbcd6cd4044d85021573d192a648d05b489fba783e95312aacfe2f0b5a`.
The startup log prints this revision hash so an operator can identify the deployed
policy. The digest asset contains no plaintext reviewed terms. It must be updated
together with the app's `tools/name-filter/blocked-names-v1.sha256` and parity tests.
The reviewed source's `I` and `L` positions have bounded `1`-substitution
variants generated into the digest asset offline (`IL_TO_ONE_ALL_SUBSETS_V1`,
at most four positions per reviewed term). At request time the matcher
leaves `1` literal and folds only `0/3/4/5/7/8` to their reviewed letter
lookalikes, so mixed `I/L` substitutions have a fixed matching cost.

The existing name validator continues to admit Unicode letters, marks and numbers.
This first portable digest policy intentionally checks **ASCII names only**; it
does not claim Unicode confusable coverage. A reviewed, separately versioned
Unicode policy and cross-platform vectors are required before treating the
online name filter as complete. Hashes of short terms are recoverable by guessing,
so the digest asset provides obscurity from casual source inspection, not secrecy.

The policy gates registration and rename only; a name stored before it is shown
unchanged (hiding an existing name is a deferred review action).

### Rename, erase, look up

```sh
curl -sS -X PATCH https://ct.bond-haus.com/v1/players/$PLAYER \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"display_name":"Aaron L"}'

curl -sS -X DELETE https://ct.bond-haus.com/v1/players/$PLAYER \
  -H "Authorization: Bearer $TOKEN"          # 204: "delete my data"; 404 once it is gone

curl -sS https://ct.bond-haus.com/v1/players/$PLAYER
# {"player_id":"…","player_short":"3A4B","display_name":"Aaron","platform":"ios",
#  "best":{"touch":{"score":2100,"best_ms":200,"avg_ms":205,"accuracy":1,"tier":"DIAMOND","platform":"ios","created_at":1800000000},
#          "pad":null,"keyboard":null},"submissions":1,"created_at":1800000000}
```

`DELETE` answers `204` when the player and every submission were erased, and `404` when the
id names no player, an already-erased one included. The app runs the erase as a job it
retries until it hears one of those two and treats both as finished: the token dies with
the row, so a retry after a lost `204` arrives without valid credentials, and a `401` there
would keep it retrying forever with credentials kept for a player that no longer exists. A
live player's id still needs its own token: `401` without a valid one, `403` with another
player's, never `404`, so a wrong token is never mistaken for "nothing to delete".

### Submit a score

The app sends the trial as it scored it. The server **recomputes** `best_ms`, `avg_ms`,
`accuracy` and `score` from `attempts_ms` and `misfires` with the app's own `scoreTrial`
(ported from `CTCore/Formulas.swift` and proven against the app's parity fixture) and
ranks only its own numbers; the client's four are kept in `client_*` columns for audit.

```sh
curl -sS -X POST https://ct.bond-haus.com/v1/scores \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"client_id":"3B2F…","source":"touch",
       "best_ms":200,"avg_ms":205,"accuracy":1,"score":2100,
       "attempts_ms":[200,205,210],"misfires":0,
       "app_build":"2214","platform":"ios","device_model":"iPhone17,2","device_label":"Touch"}'
# 201 {"submission_id":17,"rank":1,"board_size":12}
```

The body is exactly these twelve keys: `client_id`, `source`, `best_ms`, `avg_ms`,
`accuracy`, `score`, `attempts_ms`, `misfires`, `app_build`, `platform`, `device_model`,
`device_label`. Any other key is `422 {"error":"invalid","reason":"unknown_field"}`: the
app's disclosure sheet promises its users exactly what leaves the phone, and refusing an
undeclared key is what keeps the two sides from drifting quietly. `rank` and `board_size`
in the reply are on the source's all-time board in its default `fastest` order, so they
match what a bare `GET /v1/board` shows.

Bounds, each a 422 `reason`:

| reason | rule |
| --- | --- |
| `attempts` | `len(attempts_ms) + misfires == 3`, at least one hit, `misfires >= 0` |
| `implausible` | every sample in `[100, 3000]` ms (the app discards anything else before it is a sample); `min(attempts_ms)` inside the app's high-score band, 10–200 frames (`166.7`–`3333.3` ms), under which the app itself writes no PB |
| `best_ms_mismatch` | `best_ms` is not `min(attempts_ms)` |
| `score_mismatch` | `score` is not what `scoreTrial` gives for these attempts |
| `client_id`, `source`, `platform`, `app_build`, `device` | missing, unknown or too long (`source` is `touch`, `pad`, `keyboard`, `mouse`, `pencil` or `other`) |

`client_id` is the app's `RTScore.id`: resubmitting it answers `200` with the original
row, so a retry after a dropped connection never double-posts. Limits: 10 submits a
minute per player, 60 a minute per IP (`CF-Connecting-IP` behind the tunnel).

### Read the board

```sh
curl -sS 'https://ct.bond-haus.com/v1/board?source=pad&window=30d&sort=fastest&limit=10'
# {"source":"pad","window":"30d","entries":[
#   {"rank":1,"player_short":"3A4B","display_name":"Aaron","score":2220,"best_ms":170,"avg_ms":175,
#    "accuracy":1,"tier":"LEGEND","platform":"ios",
#    "device_label":"DualSense Wireless Controller","created_at":"2026-09-11T03:00:00Z"}]}
```

`source` defaults to `touch`, `window` (`all` or `30d`) to `all`, `sort` to `fastest`,
`limit` to 50 (max 100). One row per player, their winning submission under the sort. Use `source=all` to mix inputs. Mouse ranks separately. Apple Pencil ranks under Other while retaining its input kind. Each individual board has a separate rolling 30-day fastest Lightning Crown. Accepted scores identify the board in `reaction_crown_source`. Authenticated board reads include earned receipts in `reaction_crowns` keyed by board. The mixed board has no separate award. `entries` is always an array.

| `sort` | order |
| --- | --- |
| `fastest` (default) | `best_ms` ascending; ties to the higher `score`, then the earlier submission |
| `score` | `score` descending; ties to the lower `best_ms`, then the earlier submission |

The default is `fastest` because that is how the app ranks its own local board (the fastest
single attempt), and a bare `/v1/board` must agree with the app about who is first. An
unknown `sort` is `400 {"error":"bad_request","reason":"sort"}`, never a fallback: a typo
that quietly returned a different order would be indistinguishable from the board being
wrong. Migration `005` adds `ix_sub_fastest ON submissions(source, best_ms ASC, score DESC,
created_at)`, the fastest order's index; `ix_sub_board` still serves `sort=score`.

`device_label` and `created_at` (RFC 3339, UTC, stamped by the server on arrival) belong
to the **winning submission**, the row the entry is ranked by, not to the player's latest:
a player whose best was set on a pad and who later played a worse trial on touch is listed
with the pad. Under `sort=score` the winning row is the highest-scoring one, so the label
and time can differ between the two sorts. `device_label` is `""` when the submission
carried none.

### Report a player

Every board and recent row includes `player_ref`, 32 lowercase hex characters backed by
128 cryptographically random bits. Migration 007 backfills old players inside its own
transaction; a new registration mints a fresh ref. The ref stays the same when the player
renames or submits scores. It is public, separate from both the bearer token and player id,
and is never accepted as authentication. Erasing the player removes it.

`POST /v1/reports` accepts exactly `{ "target_player_ref": "…", "reason": "spam" }`
with `spam`, `harassment`, or `inappropriate` as the only reasons. A bearer token is
required. Errors are `401 {"error":"unauthorized"}` for missing or invalid auth,
`404 {"error":"not_found"}` for a well-formed ref whose player is gone,
`422 {"error":"invalid","reason":"target_player_ref"|"reason"|"self_report"|"unknown_field"}`,
`429 {"error":"rate_limited"}` with `Retry-After`, or `500 {"error":"internal"}`.
There is no player-owned route on this endpoint, so `403` is not applicable. The client
must claim success only on 201 or 202. A report never changes board visibility by itself.

The reporter can create five distinct reports in a rolling 24 hours. An identical
reporter/target/reason tuple returns the same ID only while the newest case is pending
and less than 24 hours old. A dismissed or upheld case can be reported again immediately;
an older pending case can be reported again after the window.
The rolling quota is stored in SQLite, so a restart cannot reset it. A report and its

A report is storage only: it sends no alert, has no side effect, and never acts on the
reported player automatically. A storage failure cannot yield 201. Both reporter and
target have `ON DELETE CASCADE`, so erasing either player removes every report involving
them. Each report keeps a `state` (`pending`, `dismissed`, `upheld`) so later review
tooling needs no migration. None exists yet.

### Admin: the private reports page

`GET /admin` is a read-only list of player reports (newest first, at most 500) for the
board's owner. It is reachable only through Cloudflare Access on the `/admin` path. The team domain and AUD
tag are `internal/admin/admin.go`'s `AccessTeamDomain` and `AccessAudience`. Any request
without a valid Access login token gets `404`, exactly like an unknown path. The token (`Cf-Access-Jwt-Assertion`) is verified, never trusted:
it must be RS256-signed by the team's published keys, carry the application's AUD tag and
the team issuer, and be unexpired. Neither setting is a secret. The page is `no-store`,
scriptless, HTML-escaped, and never shows who is signed in. It changes nothing.

### Endless Drills

Each drill has an independent all-time high-score board at 100% speed with three lives.
One point counts a successful active reaction; a correct hold, ignored poke or feint earns
no point and costs no life. Reaction routes and ranking remain unchanged.

`POST /v1/drills/scores` requires the existing bearer identity and exactly these keys:
`client_id`, `drill_id`, `score`, `misses`, `source`, `app_build`, `platform`, `device_model`,
`device_label`. Drill IDs: `whiff-punish`, `hit-confirm`, `anti-air`, `crosscut`, `drive-impact`, `mental-stack`.
Ranked Mental Stack uses all five encounters at 100% speed; custom subsets remain
local practice. Practice requires all five drills unlocked; ranked Endless requires
all five original Level 4 clears plus completion of each new curriculum (full Tutorial or an earned Arcade clear). The client enforces this eligibility before submission; the aggregate
API does not receive an encounter trace or a custom selection. The new category uses
the existing payload, sharing scope, retention and consent contract.
`score` must be an integer in 0–1,000,000; `misses` must equal 3 (natural game over).
Source is `touch`, `pad`, or `keyboard`; metadata follows Reaction length/platform bounds.
Unknown fields return 422. These aggregate counts are validated, not independently
recomputed from input events. There are no per-reaction traces.

A new run returns `201 {submission_id, rank, board_size}`. The last 100 accepted run
receipts per player return 200 for an identical retry and 422 `client_id_conflict` if
its id is reused with a different body. Once a receipt ages out, a replay still cannot
create a second board row, lower a best, or change the date of an equal score.
At most one best is stored per player/drill. Submission quotas are 10/minute/player
and 60/minute/IP. Player erasure cascades through both bests and retry receipts.

`GET /v1/drills/board?drill_id=whiff-punish&limit=50` returns
`{drill_id, entries:[], own:null, board_size}`. Limits default to 50 and cap at 100;
invalid drill/limit queries return 400. One row per player, highest score first,
ties to the earliest achievement. Rows include rank, public `player_ref`, player short,
display name, score, source, platform, controller name and server timestamp. A valid
optional bearer adds `own` even outside the requested top entries; an invalid bearer
returns 401. Public references support existing reports and local app blocks.

The website offers a separate selector for each drill. The app builds neither a board
read nor a score request until enrollment and acceptance of the expanded disclosure.
It never uploads earlier local Endless runs on enrollment alone.

## Endless Drills Recent Scores

`POST /v1/drills/scores` keeps its original **best-only** contract. Older apps and
already-queued best-only submissions never enter the new public feed. Clients must
obtain renewed consent before automatically sending newly completed runs to
`POST /v1/drills/runs`. That route accepts the identical strict score body and
transactionally appends one run, updates the personal best only if higher, and
stores its retry receipt. A repeated client ID/body/route returns the original
receipt; a different body or sharing route conflicts rather than changing intent.
Lower, tied and zero-point completed runs enter Recent without replacing a higher
personal best. Historical best rows are not backfilled into Recent.

`GET /v1/drills/board?drill_id=anti-air` retains its existing all-time ranking and
response shape. `&sort=recent` returns `sort:"recent"` and the newest accepted run
rows for that drill, ordered by server arrival then row ID **before** the requested
limit (default and maximum 50). Feed entries carry `rank:0`, never a date-index
standing, and an opaque stable `run_ref` derived from the public player reference
and random per-run client ID. No private player ID or token is exposed. `own` and
`board_size` retain the actual all-time standing. Unknown sorts are rejected.
The same name, platform and input-device metadata and local blocking/reporting
identity remain available on each run. The page's Recent switch shows this stream
when a drill is selected and refreshes every 15 seconds while visible.

`&window=30d` limits either view to the last 30 days and adds `window:"30d"` to the
response. Top ranks each player's best score set in the window, drawn from published
runs and from personal bests set in the window; Recent shows only runs from the window;
`own` and `board_size` are the window's standing. `window=all` (or no `window`) is the
all-time board in its existing shape. Unknown windows are rejected.

Storage is bounded to the latest **200 run rows per player across all drills** and
**90 days**, whichever expires first. Runs are removed on new submissions, Recent
reads, at startup, and by an hourly worker tied to process shutdown; expired rows
are excluded from reads while awaiting routine deletion. All-time bests remain
independent. Retry receipts remain capped at 100/player; retained run rows also
preserve retry proof after that ring rolls over. `DELETE /v1/players/{id}` cascades
through the feed, bests, receipts and reports. Authentication against an erased
identity cannot recreate its data. Reaction tables and endpoints are unchanged.

## Board avatars (website)

Board rows carry the player's avatar descriptor (`1:<fighter>:<outfit>:<color>[:<gear>,…]` or
`2:<fighter>:<outfit>:<color>:<gear,…>:<look>`, at most 64 bytes; anything else is stored and
served as null). Profiles and scoreboards draw avatars from
`internal/server/static/board-avatars.json`. The asset stores each fighter's palette and
cropped SVG paths, including Outfit 2, accessories, permanent colors, and named gear colors.
Each portrait uses frame zero of the stock idle with the selected fighter, outfit, and
gear. Lunch Break draws in front of the avatar. The page fetches the asset once from a
content-addressed `/assets/board-avatars-<hash>.json` and caches it immutably.

Regenerate the asset when the app's roster, colours, gear, or
fighter-engine-kit pin changes. The source repositories are private. The generated asset
contains only SVG paths and numeric colors.

```sh
go run ./cmd/avatarbake -kit "$CT_KIT" -fgc "$CT_FGC" -refgear "$CT_REF_GEAR"
python3 tools/avatar-cosmetics.py --fgc "$CT_FGC"
go test ./internal/avatarart   # with CT_KIT, CT_FGC and CT_REF_GEAR exported
```

The second step uses Python Pillow and `rsvg-convert` (librsvg) to derive SVG masks that
keep gear recoloring clear of the face. It discards its temporary raster data. Recipes
use the existing v3 descriptor.

This bake uses app revision `d7fb57f17` and fighter-engine-kit
`1df8e933292cf96eab710173ca5097d9cf1ab829`. Set `CT_REF_GEAR` to
`Sources/CTDrillsDiagnostic/ReferenceGear` from app revision `37fb35b44` to reproduce
the accessory artwork, including the static vector Lava Lamp.
The build 2448 portrait fit adjustment lowers Mushroom Mode by 2 in bone-local Y and
Witching Hour by 4, including their accessory layers. Champ’s Mushroom Mode is also
shifted by +1 in bone-local X on both outfits. The web bake keeps the existing portrait art.

The charcoal shoulder cat uses the existing gear descriptor (`charcoal-cat`) with fixed charcoal/green paint. Its static frame-zero paths are baked behind the full body, independently of head/back gear paints, on both outfits. There is no web animation clock, sprite sheet, extra request or ownership decision. The asset's optional `shoulder` catalog holds only generated vectors. This addition uses native companion geometry from app revision `351cf2587`; the pinned kit `fc1cfc20fc867fc23973b965e3c0865506abd512` has identical presentation resources to the `7007df2e70ae26c1e2ca0f0e6416582f3240717a` checkout used for the bake.

The crop constants live in one place, `internal/avatarart/bake.go`.


## Arcade Drills boards

The five atomic drill IDs also have separate **Arcade** rankings. Mental Stack
remains Endless only. Existing requests with no `mode` retain their Endless
meaning; no historical results are inferred or backfilled. Every drill board
now echoes `mode:"endless"` or `mode:"arcade"`. Clients requesting Arcade must
verify this echo: older servers may ignore the query and return an Endless board.

Use the existing opt-in routes with `mode:"arcade"`:

- `POST /v1/drills/scores`: personal best only.
- `POST /v1/drills/runs`: explicitly publishes the newly completed attempt to Recent.
- `GET /v1/drills/board?drill_id=anti-air&mode=arcade`: Arcade personal bests.
- Add `sort=recent` or `window=30d` with the existing semantics.

An Arcade submission adds `enemies_defeated`, `total_opponents`, `completed`,
`elapsed_ms`, `perfect_opponents` and `hits` to the usual aggregate score body.
`misses` is the actual nonnegative mistake count, rather than the Endless fixed
three. Only whole defeated opponents count; boss phases do not add enemies.
The original drills have 12 or 13 opponents after player exclusions. The six new curricula (`whiff-punish-ii`, `hit-confirm-ii`, `anti-air-ii`, `crosscut-ii`, `drive-impact-ii`, and `parry`) have independent Arcade and Endless boards and finite ladders of 13 or 14 opponents. Original records and IDs stay separate; migration 013 preserves all existing bests, run rows, receipts, and sequence high-water values.
`completed` must agree with `enemies_defeated == total_opponents`. Elapsed time
is positive and capped at one day; perfect opponents cannot exceed defeated
opponents, and hits cannot be below defeated opponents. Device/platform/source
validation and authenticated submission limits are unchanged.

The server verifies `score` using:

```
consistency_bonus = 5 * perfect_opponents + 10 * floor(enemies_defeated / 3)
time_bonus = completed ? max(0, 300 - floor(elapsed_ms / 1000)) : 0
score = hits + consistency_bonus + time_bonus
```

Optional nonzero submitted `consistency_bonus` or `time_bonus` must match these
calculations; they never override them. Board rows always return every raw
Arcade fact and both computed bonuses, including zero values, alongside the
existing identity, avatar, device and timestamp fields.

Cleared runs rank ahead of partial attempts. Clears rank by elapsed time
ascending, then score descending. Partial attempts rank by enemies defeated
descending, then score descending, then elapsed time ascending. Remaining ties
keep the earlier result. The identical ordering selects each player's personal
best. Raw clear time is compared across 12- and 13-opponent ladders; each row
shows its total for context. Arcade and Endless never share ranks or PBs.

Migration `012` creates separate Arcade best, run and retry-receipt stores with
player-erasure cascades. Recent retains at most 200 rows/player across all drills and both modes, and
90 days; each mode retains at most 100 retry receipts/player. Best-only results
never enter Recent. Retained bests and runs preserve exact retry intent beyond
the receipt ring, and a changed body or cross-route retry conflicts. Legacy
Endless request hashes are unchanged. No attempt/input history is stored.

### Website Recent across score types

The leaderboard dropdown’s **Recent** option calls `GET /v1/activity?limit=50` (default50, accepted1…50). It combines the public Reaction feed and explicitly published Drills run feeds, newest first. Entries retain their existing public score fields, with `activity_type` (`reaction` or `drill`) and, for drills, `drill_id`/`mode`. This is chronology, not ranking. Best-only Drills submissions never enter it; retention, erasure and publication consent remain unchanged. Apps do not use this endpoint.

### Reaction leader achievement receipt

The existing authenticated Reaction submit response also returns
`reaction_crown_earned` (boolean). It certifies that this authenticated player held
#1 on their input source's qualified rolling-30-day FASTEST board when the score
was admitted. It is independent of `rank`, which remains the all-time standing.
A previously certified achievement is also returned on later accepted runs so
a deferred client write interrupted by termination can recover. The same ranking
SQL and tie ordering select the winner; names and short suffixes
are never identity evidence. Touch, pad and keyboard are independent boards.

This is derived by the service, never a request key or a new public board field.
Migration017 retains the bit on the existing submission inside its insertion
transaction. A lost-response retry returns an already-earned true bit after rank
or window changes. Player deletion erases the bit with the submission. No extra
submitted data, endpoint, score history, logs, tracking or public identity is added.
Older apps ignore it; apps talking to an older service default to false. Clients
may permanently grant the earned cosmetic, but must defer ownership persistence
until outside active Reaction timing. No test scores are sent to production.

Authenticated `GET /v1/board` replies may include a private `reaction_crown`
receipt (`submission_id`, `client_id`) for the requesting account. Anonymous board
reads remain public and omit it. The receipt certifies an existing leader of any
qualified source-specific rolling-30-day fastest board, irrespective of the visible
filter, or restores a previously earned receipt. It marks an existing submission;
it creates no score, identity, request key, or separate achievement history. Private
replies use `Cache-Control: private, no-store` and `Vary: Authorization`. Invalid
bearer credentials receive401; older clients ignore the optional response field.

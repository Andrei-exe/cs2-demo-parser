# CS2 Demo Parser

[![CI](https://github.com/Andrei-exe/cs2-demo-parser/actions/workflows/ci.yml/badge.svg)](https://github.com/Andrei-exe/cs2-demo-parser/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![Vue](https://img.shields.io/badge/Vue-3-42b883?logo=vue.js&logoColor=white)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

> **Work in Progress:** Project is under development.

A Counter-Strike 2 demo parser written in Go and built on [`demoinfocs-golang`](https://github.com/markus-wa/demoinfocs-golang) by markus-wa. It reads `.dem` files, extracts match and player statistics, and shows them in the terminal or on a web page.

The project has three parts:

- **cli** (Go) parses one demo, or a whole folder in parallel, from the command line.
- **api** (Go, Fiber) takes demo uploads, parses them in the background, streams the progress live and keeps every match in PostgreSQL.
- **frontend** (Vue + Tailwind) uploads a demo and shows the scoreboard, the list of stored matches and a profile for every player.

## How it works

```mermaid
flowchart LR
    A[Browser<br/>Vue] -->|POST /api/upload| B[api<br/>Go]
    A -->|GET /api/jobs/:id/events| B
    A -->|GET /api/matches, /api/players| B
    B -->|SHA-256| C[(storage<br/>demos + results)]
    B -->|job queue| D[worker pool]
    D -->|ParseDemo| E[parser<br/>analyzers]
    B -->|matches + players| G[(PostgreSQL)]
    F[cli<br/>Go] -->|batch.Run| E
```

- **parser:**
  - Each statistic is computed by its own analyzer, which hooks into the demo's events and writes its numbers at the end:

    ```go
    type Analyzer interface {
        Register(p dem.Parser)
        Finalize(m *models.MatchStats)
    }
    ```

    Analyzers can also implement optional hooks (`OnRoundStart`, `OnRoundEnd`, `OnMatchStart`). Adding a new statistic means adding a new analyzer, and nothing else in the parser changes.
  - Every round is recorded with its winner, its opening duel, who played it (with their side and whether they survived) and a raw kill log: time since the end of freeze time, killer and victim with their sides, assister, flash assist, headshot and weapon. Teamkills, suicides and world deaths are kept in the log; each statistic decides what counts.
  - Most advanced stats don't listen to demo events at all. They are computed at the end from the recorded rounds, by small pure functions that are tested without a demo.
  - Basic stats per player: kills, deaths, assists, total damage, headshots and HS%, utility damage, enemies flashed, rounds played, and every `[ALL]` and `[TEAM]` chat message.
  - Advanced stats per player:

    | Stat | What it counts |
    | --- | --- |
    | ADR | Damage per round of the match, like the in-game scoreboard (a player who left early is penalized) |
    | Opening duels | First kill and first death of each round, and the share of opening duels won |
    | Multi-kills | Rounds with exactly 1, 2, 3, 4 or 5 enemy kills (more than 5, in casual, counts as 5) |
    | Trades | Trade kills (killing the enemy who killed a teammate within 5 seconds) and traded deaths |
    | KAST | Share of rounds played with a Kill, an Assist, a Survival or a Traded death |
    | Clutches | 1v1 to 1v5 situations played and won: the last player alive on a team, won if the team wins the round |
    | Rating | HLTV 2.0-style rating (see below) |

  - The rating uses the community's approximation of HLTV Rating 2.0, which HLTV never published. 1.00 is an average player. It is computed per round played from KAST, kills, deaths, assists and damage per round:

    ```text
    Rating ≈ 0.0073·KAST + 0.3591·KPR − 0.5329·DPR + 0.2372·Impact + 0.0032·ADR + 0.1587
    Impact ≈ 2.13·KPR + 0.42·APR − 0.41
    ```

  - The scoreboard is split into CT and T, with the team names and the final score.
  - Warmup, knife rounds and anything before the match restart are left out: when the match goes live, the stats collected so far are reset.
  - `parser.Version` describes the shape of the results. Bumping it makes every cached result out of date.
- **api:**
  - `POST /api/upload` accepts a `.dem` file (up to 500 MB) and answers right away with `202` and a `job_id`. The parse runs in the background.
  - The upload is written to disk and hashed with SHA-256 in one pass (`io.MultiWriter`), first into a temporary file, then renamed to `demos/<hash>.dem`. The same demo uploaded twice is stored once.
  - Before parsing, the hash is claimed in the job store (`CreateOrGet`). If the same demo is already queued or being parsed, the new upload follows that job instead of starting a second parse. If a result for that hash is already cached, it is served at once.
  - Jobs go into a buffered channel read by a fixed pool of workers. Every parse gets its own `context.WithTimeout`. If the queue is full, the upload is refused with `503` and a `Retry-After` header.
  - A finished result is saved to `results/v<parser.Version>/<hash>.json` before the hash is released, so there is never a moment where a finished demo is neither in progress nor cached.
  - `GET /api/jobs/:id/events` streams the job over Server-Sent Events: `progress` events while it runs, then `done` (with the full result) or `failed` (with the error).
  - The job store is guarded by a `sync.RWMutex`, and a janitor removes finished jobs after a while (30 minutes by default).
  - On `Ctrl+C` or `SIGTERM` it stops accepting uploads, waits for the running parses to finish (30 seconds by default) and aborts the ones that take longer.
- **database** (optional, PostgreSQL through `pgx`):
  - With `DATABASE_URL` set, every parsed match is stored in PostgreSQL. Without it, the API works exactly as before and only the disk cache is used.
  - The schema is created and upgraded at startup by `goose` migrations embedded in the binary (`internal/db/migrations`).
  - `matches` has one row per demo, keyed by its SHA-256, with the map, the score and the whole result as `jsonb`. `match_players` has one row per player per match with the raw counters (kills, damage, KAST rounds, clutches, ...), indexed by Steam ID.
  - A match is written in one transaction (an upsert of the match, then its players). Parsing the same demo again, for example after a `parser.Version` bump, replaces it and keeps the date it was first added.
  - Saving is best effort: if the database is down, the upload still succeeds and the error is logged. Results served from the disk cache are saved too, so demos parsed before the database existed fill it in on their next upload.
  - A player's profile is summed in SQL over every stored match, then K/D, ADR, KAST, HS% and the rating are recomputed from the totals by the same code the CLI uses (`aggregate.FillRatios`), so both give the same numbers.
  - A player's match history takes each line straight from the stored match, so it shows exactly what that match's scoreboard showed.
- **cli:**
  - One demo prints its full stats as JSON.
  - A folder, or several demos, are parsed in parallel with `errgroup` and `SetLimit`, then printed as per-player totals across all matches, best rating first. The table shows maps, rounds, K/D/A, K/D, ADR, HS%, opening duels, utility damage and enemies flashed; `-json` adds everything else (KAST, rating, multi-kills, trades, clutches).
  - Players are grouped by SteamID, so a name change doesn't split a player in two. Ratios like K/D, ADR, HS%, KAST and the rating are recalculated from the totals, not averaged per match. Across matches, ADR and the rating use the rounds each player actually played, so leaving one match early doesn't drag a profile down.
  - A corrupt demo doesn't stop the batch: each demo is parsed with its own `recover`, the failure is printed, and the totals still cover the rest.
  - It can write CPU and allocation profiles for `pprof`.
- **frontend** (Vue Router, three pages with their own URLs):
  - **`/`:** upload a `.dem` file and watch a progress bar for the upload, the queue and the parse. Below, the most recent stored matches (map, teams, score, rounds, date added), with "Load more".
  - **`/matches/:hash`:** the scoreboard split by team, in two tabs that both teams share. A finished upload opens this page, so every match has a link you can share.
    - **Overview:** K, D, A, +/–, ADR, KAST and the rating (green above 1.10, red below 0.90).
    - **Advanced:** HS%, opening duels, multi-kills, trades, clutches, damage, utility damage and enemies flashed.
    - Every column can be sorted, and each tab remembers its own sort. Players who missed rounds get a "6/20 rounds played" note under their name. Every name links to the player's profile.
  - **`/players/:steamid`:** totals over every stored match (rating, K/D, ADR, KAST, HS%, opening duels, trades, damage), rounds with 1 to 5 kills, clutches won and played from 1v1 to 1v5, and the match history with the result and the player's line in each match.
  - Without a database, uploading still works and shows the scoreboard; the match list and the profiles explain that they need `DATABASE_URL`.
  - Steam IDs are bigger than the numbers JavaScript can hold exactly, so the frontend always handles them as strings.

## Quick start

### With Docker

The fastest way to run the web interface. You only need [Docker](https://docs.docker.com/get-docker/) with Compose.

```bash
git clone https://github.com/Andrei-exe/cs2-demo-parser.git
cd cs2-demo-parser
cp .env.example .env    # then set POSTGRES_PASSWORD (letters and digits only)
docker compose up -d --build
```

Open <http://localhost:8080> and upload a demo.

Three containers run:

- **api:** the Go server as a static binary in a distroless image (about 26 MB), running as a non-root user. It starts once the database reports healthy.
- **web:** nginx (the unprivileged image, also non-root) serving the built frontend and forwarding `/api` to the `api` container. Uploads are streamed straight through, and the SSE route has buffering turned off so the progress arrives live.
- **db:** PostgreSQL 18 (Alpine), started directly as the `postgres` user, with a `pg_isready` healthcheck. The user and database default to `demo-parser-dev` and `cs2-demo-parser`, and can be changed with `POSTGRES_USER` and `POSTGRES_DB` in `.env`. For local development its port is published on `127.0.0.1:5433`.

Demos and cached results are kept in the `storage` volume and the database in the `pgdata` volume, so both survive restarts and rebuilds. The password, user and database name are only applied when `pgdata` is first created: changing them later in `.env` needs an `ALTER USER` or a fresh `pgdata` volume. `GOMEMLIMIT` is set a bit under the container's 2 GB memory limit, so the garbage collector works harder before the container gets close to being killed. `docker compose stop` sends `SIGTERM`, and the API shuts down the same way as with `Ctrl+C`.

The containers are locked down a bit:

- The port is bound to `127.0.0.1` only, so the app isn't reachable from the network. Remove `127.0.0.1:` from `ports` in `docker-compose.yml` to open it.
- All containers drop all Linux capabilities and run with `no-new-privileges`.
- CPU, memory and process limits: the API gets 4 CPUs and 2 GB, nginx 1 CPU and 512 MB, PostgreSQL 2 CPUs and 512 MB. Go sets `GOMAXPROCS` from the CPU limit.
- Logs rotate at 10 MB, 3 files per container.
- nginx doesn't send its version (`server_tokens off`).

```bash
docker compose logs -f api    # follow the API logs
docker compose exec db psql -U demo-parser-dev -d cs2-demo-parser   # SQL console
docker compose stop           # stop, keep the data
docker compose down -v        # remove the containers and both volumes (demos and database)
```

To change the API flags, edit `command` in `docker-compose.yml`.

### From source

You need [Go](https://go.dev/dl/) 1.27+ and, for the web interface, [Node.js](https://nodejs.org/) 22.18+ or 24.12+.

```bash
git clone https://github.com/Andrei-exe/cs2-demo-parser.git
cd cs2-demo-parser
go mod download
```

### Command line

Put your demos in a `demos` folder (ignored by git), then:

```bash
go run ./cmd/cli ./demos/match.dem              # one demo: full stats as JSON
go run ./cmd/cli ./demos                        # folder: per-player totals as a table
go run ./cmd/cli -json ./demos > totals.json    # folder: per-match summary + player totals as JSON
```

### Web interface

Start the API (port `3000`):

```bash
go run ./cmd/api
```

That runs without a database: uploads work, but nothing is kept beyond the disk cache. To store matches and get profiles, start only the database container and point the API at it:

```bash
docker compose up -d db
DATABASE_URL="postgres://demo-parser-dev:<password>@127.0.0.1:5433/cs2-demo-parser?sslmode=disable" go run ./cmd/api
```

Then, in another terminal:

```bash
cd frontend
npm install
npm run dev
```

Open the URL Vite prints and upload a demo. The Vite dev server forwards `/api` to `localhost:3000`, so the frontend only uses relative URLs, the same as behind nginx in Docker.

### API only

With Docker, use port `8080` instead of `3000`.

```bash
curl -F "demo=@match.dem" http://localhost:3000/api/upload
# {"job_id":"3f2b..."}

curl -N http://localhost:3000/api/jobs/3f2b.../events
# event: progress   data: {"status":"running","progress":0.42}
# event: done       data: {...the full job, with the result...}
```

A job goes through `queued`, `running`, then `done` or `failed`.

## Configuration

### API flags

| Flag | Default | Description |
| --- | --- | --- |
| `-workers` | `2` | Parses that run at the same time |
| `-queue` | `10` | Jobs that can wait in the queue; past that, uploads get `503` |
| `-timeout` | `2m` | Maximum time for one parse |
| `-shutdown-timeout` | `30s` | How long shutdown waits for running parses |
| `-job-ttl` | `30m` | How long finished jobs stay in memory |
| `-storage` | `./storage` | Where demos and cached results are kept |
| `-db` | `$DATABASE_URL` | PostgreSQL URL; empty runs without a database |

### CLI flags

Flags must come before the paths.

| Flag | Default | Description |
| --- | --- | --- |
| `-workers N` | 4, or fewer if the CPU has fewer cores | Demos parsed at the same time |
| `-json` | `false` | Print JSON instead of a table |
| `-cpuprofile file` | empty | Write a CPU profile |
| `-memprofile file` | empty | Write an allocation profile when done |

## Endpoints

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/api/upload` | Upload a demo (multipart field `demo`). Answers `202` with `job_id`, and `cached: true` when the result came from the cache |
| `GET` | `/api/jobs/:id` | The job's current state, with the result once it is done |
| `GET` | `/api/jobs/:id/events` | Live updates over Server-Sent Events |
| `GET` | `/api/matches?limit=20&offset=0` | Stored matches, newest first, without the full stats: `{"matches": [...]}` |
| `GET` | `/api/matches/:hash` | One stored match with its full stats |
| `GET` | `/api/players/:steamid` | A player's totals over every stored match |
| `GET` | `/api/players/:steamid/matches?limit=20&offset=0` | A player's matches, newest first, each with the player's line |

The last four need the database and answer `503` without it. `limit` is capped at 100. An unknown match or player is `404`, an invalid Steam ID `400`; an unknown player's match list is just empty.

## Useful commands

| Task | Command |
| --- | --- |
| Start everything with Docker | `docker compose up -d --build` |
| Docker API logs | `docker compose logs -f api` |
| Start the API | `go run ./cmd/api` |
| Start the frontend | `cd frontend && npm run dev` |
| Parse one demo | `go run ./cmd/cli ./demos/match.dem` |
| Parse a folder | `go run ./cmd/cli -workers 4 ./demos` |
| Run the tests | `go test ./...` |
| Database tests | `CS2_TEST_DATABASE_URL=postgres://... go test ./internal/db -v` |
| Parser checks on your own demos | `CS2_BENCH_DEMOS=../../demos go test ./internal/parser -run Invariants -v` |
| Vet | `go vet ./...` |
| Benchmark on your own demos | `CS2_BENCH_DEMOS=../../demos go test ./internal/batch -run '^$' -bench . -benchtime 1x` |
| CPU profile of a batch | `go run ./cmd/cli -cpuprofile cpu.prof ./demos` |
| Open a profile | `go tool pprof -http=: cpu.prof` |

To force every demo to be parsed again (after changing an analyzer), bump `Version` in `internal/parser/version.go`. It follows `1.X.Y`: `X` goes up with each finished roadmap chapter, `Y` with each change inside one. The old results stay on disk under their own version folder and can be deleted by hand.

## Performance

Measured on 6 demos with 12 CPUs:

| Workers | Time |
| --- | --- |
| 1 | 13.2 s |
| 2 | 8.2 s |
| 4 | 5.4 s |
| 8 | 5.0 s |

Past 4 workers the gain is small. The profile shows why: almost all the CPU time is spent inside `demoinfocs` (bit reading, send tables, protobuf), and the analyzers barely show up. Parsing the 6 demos allocates about 12 GB, so the garbage collector has a lot of work, and that is where the ceiling comes from.

## Development

Run the tests with `go test ./...`. Every package under `internal/` has tests. In `internal/parser`, the logic of each advanced stat (trades, KAST, clutches, multi-kills) is tested on hand-made rounds, so no demo is needed.

The tests in `internal/db` that need PostgreSQL are skipped unless `CS2_TEST_DATABASE_URL` is set (a separate variable from `DATABASE_URL`, so tests never write to a database by accident). They run the migrations, then check saving, re-saving, rolling back a failed save, paging, and that a profile summed in SQL matches `aggregate.Players` on the same matches. Each test deletes the rows it wrote, so they can run against a development database.

There is also a check on real demos, skipped unless `CS2_BENCH_DEMOS` points at a folder of `.dem` files. It parses each demo and verifies properties that must hold for any match: the score adds up to the number of rounds, nobody dies twice in a round, kills are in time order, nobody has more KAST rounds than rounds played, the multi-kill buckets add up to the kill log, the rating matches its formula, and so on. It also catches an analyzer that was written but never added to `ParseDemo`.

CI runs on every push and pull request to `main`:

- **Backend:** gofmt, `go vet`, build and tests.
- **Lint:** golangci-lint.
- **Vulnerabilities:** govulncheck.
- **Frontend:** build.
- **Docker:** builds both images (nothing is pushed).

Dependabot keeps the Go modules, npm packages, Docker base images and GitHub Actions up to date.

On Windows with `core.autocrlf=true`, `gofmt -l` lists older files because of CRLF line endings. On Linux, in CI, they are fine.

## Repository layout

```text
cmd/api/              Fiber HTTP server: uploads, jobs, SSE, read routes
cmd/cli/              command line: one demo or a batch
internal/parser/      demo parsing and the analyzers
internal/models/      data structures (MatchStats, PlayerStats, Round, PlayerTotals, MatchSummary)
internal/db/          PostgreSQL: connection, goose migrations, matches and player queries
internal/storage/     content-addressed demo storage and result cache
internal/jobs/        job store, worker pool, janitor
internal/batch/       parses several demos in parallel
internal/aggregate/   per-player totals across matches
internal/rating/      HLTV 2.0-style rating formula
frontend/             Vue + Tailwind web interface
frontend/src/views/   the three pages: home, match, player
frontend/src/api.js   every call to the API
frontend/Dockerfile   Vite build, served by nginx
frontend/nginx.conf   static files + /api proxy (uploads, SSE), unknown paths to index.html
Dockerfile            API image: multi-stage build to distroless
docker-compose.yml    api, web and db services, the storage and pgdata volumes
```

## Roadmap

- `GET /healthz` and a `-healthcheck` mode for the Docker healthcheck (the distroless image has no curl).
- Import the results already in the disk cache into the database in one go.
- Per-round view in the web interface (the rounds and their kill logs are already in the results).

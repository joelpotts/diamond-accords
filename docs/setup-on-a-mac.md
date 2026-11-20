# Setting the project up on another Mac

A step-by-step guide to getting Baseball Sim running on a Mac that has nothing installed: from a fresh machine to a season playing in your browser, and then to a long-running install on a home server you reach from your local network.

You can follow it top to bottom. Every command is meant to be pasted into the Terminal app.

- [What you are installing](#what-you-are-installing)
- [Part 1: Install the tools](#part-1-install-the-tools)
- [Part 2: Get the code](#part-2-get-the-code)
- [Part 3: Try it (development mode)](#part-3-try-it-development-mode)
- [Part 4: Run it as a home server](#part-4-run-it-as-a-home-server)
- [Part 5: Keep it running (start on boot, backups)](#part-5-keep-it-running-start-on-boot-backups)
- [Part 6: Using Docker instead](#part-6-using-docker-instead)
- [Updating, moving data, uninstalling](#updating-moving-data-uninstalling)
- [Troubleshooting](#troubleshooting)

## What you are installing

The project is one Go program (the server: it plays the games, stores them and streams them live) and one Vue web app (the pages you look at). The database is a single SQLite file, so there is no database server to install.

| Tool | Why | Needed for |
|---|---|---|
| Xcode Command Line Tools | `git`, `make` and a C toolchain | everything |
| Homebrew | installs the rest | everything |
| Go 1.23 or newer | builds and runs the server | everything |
| Node 22.18+ (or 24.12+) | builds the web app | dev mode, building the home server binary |
| `sqlite3` | looking inside the database | optional (macOS ships one) |
| Docker Desktop | running the container image | optional, only for [Part 6](#part-6-using-docker-instead) |

Nothing else: no Postgres, no Redis, no cloud account.

## Part 1: Install the tools

### 1.1 Xcode Command Line Tools

```sh
xcode-select --install
```

A dialog opens; click **Install** and wait (a few minutes). If it says the tools are already installed, carry on. Check:

```sh
git --version
make --version
```

Both should print a version. (macOS's `make` is GNU Make 3.81, which is fine for this project's Makefile.)

### 1.2 Homebrew

Homebrew is the package manager the rest of this guide uses. If `brew --version` already works, skip this.

```sh
/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
```

At the end it prints **"Next steps"**: two commands that add Homebrew to your `PATH`. **Run them.** On an Apple Silicon Mac (M1 or newer) they look like this:

```sh
echo >> ~/.zprofile
echo 'eval "$(/opt/homebrew/bin/brew shellenv)"' >> ~/.zprofile
eval "$(/opt/homebrew/bin/brew shellenv)"
```

On an Intel Mac Homebrew lives in `/usr/local` and the line is `eval "$(/usr/local/bin/brew shellenv)"`. Use whatever the installer printed. Check:

```sh
brew --version
```

### 1.3 Go

```sh
brew install go
go version
```

The project needs **Go 1.23 or newer** (`go.mod` says `go 1.23.0`). The version Homebrew installs is newer, which is fine: `go.mod` pins the *language* version, and a newer toolchain builds it. Don't install an older Go than 1.23.

The first build downloads the Go libraries the project uses into `~/go/pkg/mod`; that needs internet once.

### 1.4 Node

The web app needs **Node 22.18 or newer on the 22 line, or 24.12 or newer** (the `engines` field in `web/package.json`). CI uses Node 24. Pick one way:

**Option A: Homebrew (simplest).**

```sh
brew install node@24
echo 'export PATH="$(brew --prefix node@24)/bin:$PATH"' >> ~/.zprofile
source ~/.zprofile
node --version    # v24.x
npm --version
```

(`node@24` is "keg-only", which is why the `PATH` line is needed.)

**Option B: nvm (if you switch Node versions between projects).**

```sh
brew install nvm
mkdir -p ~/.nvm
echo 'export NVM_DIR="$HOME/.nvm"' >> ~/.zshrc
echo '[ -s "$(brew --prefix nvm)/nvm.sh" ] && . "$(brew --prefix nvm)/nvm.sh"' >> ~/.zshrc
source ~/.zshrc
nvm install 24
node --version
```

Open a **new Terminal window** after changing `~/.zprofile` or `~/.zshrc` if a command is not found.

### 1.5 Optional tools

```sh
brew install sqlite    # a recent sqlite3 CLI for `make db-shell` (macOS has an older one built in)
brew install jq        # handy for reading the JSON reports and API responses
```

## Part 2: Get the code

You need the repository on the new Mac. Pick one.

**From GitHub** (the repository is `joelpotts/i-miss-blaseball`). If it is private you need to be signed in. The easiest way:

```sh
brew install gh
gh auth login          # follow the prompts: GitHub.com, HTTPS, log in with the browser
mkdir -p ~/Projects && cd ~/Projects
gh repo clone joelpotts/i-miss-blaseball baseball-sim
cd baseball-sim
```

Or with plain git over SSH, once your SSH key is added to GitHub:

```sh
mkdir -p ~/Projects && cd ~/Projects
git clone git@github.com:joelpotts/i-miss-blaseball.git baseball-sim
cd baseball-sim
```

**Without GitHub:** copy the folder from the old Mac (AirDrop, an external drive, `rsync`). Leave out `web/node_modules`, `web/dist`, `bin/` and `data/` (they are rebuilt or are your data, see [Moving your data](#moving-your-data-from-another-machine)). If you copy it, you must have the `.git` folder too if you want to pull updates later.

Make sure you are on the main branch with the latest code:

```sh
git switch main
git pull
```

The rest of the guide runs commands **from the repository folder** (`~/Projects/baseball-sim`).

## Part 3: Try it (development mode)

This part runs everything on your Mac, for you to look at and poke at. It uses two processes: the Go server on port 8080 and the Vite dev server on port 5173 (which serves the web app and forwards `/api` requests to the Go server).

### 3.1 Install the web app's packages

```sh
npm --prefix web install
```

This takes a minute and creates `web/node_modules`. (`npm ci` also works and installs exactly what `package-lock.json` says; it is what the production build uses.)

### 3.2 Check the install with one game in the terminal

You don't need a browser or a database for this:

```sh
make sim
```

The first run compiles the Go packages (a minute or so, then fast). You should see a narrated game play out with a box score. If that works, Go is installed correctly and the engine runs.

### 3.3 Watch live games in the browser

```sh
make demo
```

This starts the server and the web app, seeds a 30-team league into its own database (`data/demo.db`) the first time, and keeps 3 live games always playing. Open **http://localhost:5173**. A game takes about 15 minutes at the default speed. Press **Ctrl-C** to stop everything; the next `make demo` picks the games up where they stopped.

Faster: `make demo DEMO_PACE=0.25` (four times as fast). More games: `make demo DEMO_GAMES=5`.

### 3.4 Run a whole season

```sh
make season
```

This creates a random league, schedules a season, starts it and runs the server and the web app. Open **http://localhost:5173** for the Live Board, Schedule, Standings and Leaders pages, and **http://localhost:5173/admin** (the admin token is `dev`) to pause it, change its speed or fast-forward. Each run makes a new league in `data/season.db`.

Useful options (see the [README](../README.md) for the full table):

```sh
make season TEAMS=10 GAMES=36 SLOT=10m PACE=0.5     # a bigger league, a game-day every 10 minutes
make season PACE=0                                  # fast mode: games finish at once
make season NEW=0                                   # carry on with the season already in data/season.db
```

If port 8080 is taken, add `PORT=8081`.

### 3.5 Run the tests (optional)

```sh
make test          # Go tests and the web unit tests; a few minutes the first time
make lint          # the same checks CI runs (downloads golangci-lint on first use)
```

For the browser tests, install Playwright's Chromium once, then:

```sh
(cd web && npx playwright install chromium)
npm --prefix web run test:e2e
```

## Part 4: Run it as a home server

Dev mode (Part 3) needs two processes and the Vite dev server, and is meant for working on the code. For a machine that just runs the simulation, build **one program that contains the web app** and run only that.

### 4.1 Build it

```sh
make build
```

This installs the web packages (`npm ci`), builds the web app, and then builds every command into `bin/`, with **`bin/server` containing the web app**. It takes a few minutes the first time. You should end up with:

```sh
ls bin/
# dbtool  export  migrate  recompute-stats  season  seed  server  simcli  sseload
```

> **If `make build` stops with a Node error**, check `node --version` against [1.4](#14-node).

### 4.2 Choose where it lives

Put the program and its data in a folder you will keep, outside the repository checkout if you like. The server needs `config/` and `content/` next to where it runs (it reads them as folders), so the simplest layout is to **run it from the repository folder**. That is what this guide does. If you'd rather have a separate install folder:

```sh
mkdir -p ~/baseball-sim-live
cp -R bin config content ~/baseball-sim-live/
```

and run from there.

### 4.3 Create a league

The server needs a league in its database before it can run a season. Choose a place for the database (here `~/baseball-sim-live/data/baseball.db`; the folder is created for you) and a secret admin token. Make up a long random token once and keep it:

```sh
export ADMIN_TOKEN="$(openssl rand -hex 24)"
echo "$ADMIN_TOKEN"        # copy this somewhere safe: it is the password for /admin
export APP_ENV=prod
export DATABASE_PATH="$HOME/baseball-sim-live/data/baseball.db"

bin/seed --seed 1 --teams 20 --leagues 2 --divisions 2     # the full 20-team league
```

(`bin/seed` and the other commands read the same environment variables as the server.) `APP_ENV=prod` is stricter than dev: it requires `ADMIN_TOKEN` and `DATABASE_PATH`, and refuses demo mode.

### 4.4 Create and start a season

```sh
bin/season --seed 1 --teams 20 --leagues 2 --divisions 2 \
  --games 114 --slot 1h --pace 1 --rest-days saturday,sunday
```

That is the "real" shape: 20 teams, 114 games each, a game-day every hour, no games on weekends, games shown live (about 15 minutes each). Adjust to taste, for example `--slot 10m --pace 0.25` for a quick season. `bin/season -h` lists every flag.

Everything is in UTC. The season's first game-day starts at the current slot (`--start now`); to start on a specific time use `--start 2026-11-23T09:00:00Z` (a time on a slot boundary).

### 4.5 Start the server

```sh
bin/server
```

You will see a "listening" line. It serves the web app, the API and the live streams from one port.

- On the same Mac: **http://localhost:8080**
- From another device on your network: **http://\<your-mac's-address\>:8080**. Find the address with `ipconfig getifaddr en0` (Wi-Fi) or `ipconfig getifaddr en1`, or use the Mac's `.local` name, e.g. **http://my-mac.local:8080** (System Settings → General → Sharing → "Local hostname").
- The admin page is **/admin**; paste the `ADMIN_TOKEN` when asked.

By default the server listens on all network interfaces (`HTTP_ADDR=:8080`), so other devices on your network can reach it. To keep it to the Mac itself, set `HTTP_ADDR=127.0.0.1:8080`.

Press **Ctrl-C** once to stop it cleanly (it flushes every game and exits in well under a second; a second Ctrl-C forces an exit). Games that were running stay in progress and **resume where they stopped** the next time you start it ([docs/ops/shutdown.md](ops/shutdown.md)).

### 4.6 Let other devices in (macOS firewall)

If the Mac's firewall is on (System Settings → Network → Firewall), the first time `bin/server` starts macOS asks **"Do you want the application 'server' to accept incoming network connections?"**. Click **Allow**. If you missed it, add the program under Firewall → Options.

The server speaks plain HTTP. That is fine on a trusted home network. Don't forward the port to the internet without a TLS proxy and the admin hardening described in [docs/ops/streaming.md](ops/streaming.md) and the backlog (E14.5).

### 4.7 Stop the Mac sleeping

A sleeping Mac stops the simulation. In System Settings → Energy (or Battery → Options) set **"Prevent automatic sleeping on power adapter when the display is off"** (a desktop Mac) or run it under `caffeinate`:

```sh
caffeinate -s bin/server       # keeps the Mac awake while the server runs
```

If the Mac is off or asleep when games are due, the scheduler catches up in fast mode on the next start, so nothing is lost, but nobody watches them live.

## Part 5: Keep it running (start on boot, backups)

### 5.1 Start the server automatically

macOS runs background programs with **launchd**. Create a launch agent that starts the server when you log in and restarts it if it crashes.

First pick the folder the server runs from (below, `/Users/YOU/Projects/baseball-sim`) and a token. Save your values in a small environment file so they are not typed into the plist:

```sh
mkdir -p ~/baseball-sim-live/data ~/baseball-sim-live/logs
cat > ~/baseball-sim-live/server.env <<EOF
APP_ENV=prod
ADMIN_TOKEN=put-your-long-token-here
DATABASE_PATH=$HOME/baseball-sim-live/data/baseball.db
HTTP_ADDR=:8080
LOG_FORMAT=json
EOF
chmod 600 ~/baseball-sim-live/server.env
```

Then a small start script that loads it:

```sh
cat > ~/baseball-sim-live/run.sh <<'EOF'
#!/bin/bash
# Runs the server with the settings in server.env.
set -a
. "$HOME/baseball-sim-live/server.env"
set +a
cd "$HOME/Projects/baseball-sim"        # where config/ and content/ are
exec bin/server
EOF
chmod +x ~/baseball-sim-live/run.sh
```

And the launch agent (replace nothing: it uses `$HOME`):

```sh
cat > ~/Library/LaunchAgents/com.baseballsim.server.plist <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>com.baseballsim.server</string>
  <key>ProgramArguments</key><array><string>$HOME/baseball-sim-live/run.sh</string></array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key><string>$HOME/baseball-sim-live/logs/server.log</string>
  <key>StandardErrorPath</key><string>$HOME/baseball-sim-live/logs/server.log</string>
  <key>ExitTimeOut</key><integer>30</integer>
</dict>
</plist>
EOF
launchctl load ~/Library/LaunchAgents/com.baseballsim.server.plist
```

(`ExitTimeOut` gives the server up to 30 seconds to shut down cleanly, matching its 25-second shutdown timeout.)

Manage it:

```sh
launchctl list | grep baseballsim                               # is it running?
tail -f ~/baseball-sim-live/logs/server.log                     # watch the log
launchctl unload ~/Library/LaunchAgents/com.baseballsim.server.plist    # stop it
launchctl load   ~/Library/LaunchAgents/com.baseballsim.server.plist    # start it
```

A launch agent runs when **you are logged in**. For a headless Mac that should start after a reboot with nobody logged in, turn on automatic login (System Settings → Users & Groups → Automatically log in as) or run it as a launch daemon in `/Library/LaunchDaemons` (needs `sudo` and a `UserName` key; the same plist otherwise).

### 5.2 Nightly backups

The database is one file. **Never copy the live file with `cp`**; use the backup script, which makes a consistent copy while the server runs ([docs/ops/backup-restore.md](ops/backup-restore.md) explains why and how to restore).

```sh
cd ~/Projects/baseball-sim
DATABASE_PATH=$HOME/baseball-sim-live/data/baseball.db \
BACKUP_DIR=$HOME/baseball-sim-live/backups \
DBTOOL=$PWD/bin/dbtool \
  deploy/scripts/backup.sh
```

It writes `baseball-<time>.db` and prunes old ones (keeps 7 days, plus Sundays for 4 weeks). Check one:

```sh
bin/dbtool check ~/baseball-sim-live/backups/baseball-*.db
```

To run it nightly at 04:30, add a launch agent:

```sh
cat > ~/Library/LaunchAgents/com.baseballsim.backup.plist <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>com.baseballsim.backup</string>
  <key>ProgramArguments</key><array><string>/bin/bash</string><string>-c</string><string>cd $HOME/Projects/baseball-sim &amp;&amp; DATABASE_PATH=$HOME/baseball-sim-live/data/baseball.db BACKUP_DIR=$HOME/baseball-sim-live/backups DBTOOL=\$PWD/bin/dbtool deploy/scripts/backup.sh</string></array>
  <key>StartCalendarInterval</key><dict><key>Hour</key><integer>4</integer><key>Minute</key><integer>30</integer></dict>
  <key>StandardOutPath</key><string>$HOME/baseball-sim-live/logs/backup.log</string>
  <key>StandardErrorPath</key><string>$HOME/baseball-sim-live/logs/backup.log</string>
</dict>
</plist>
EOF
launchctl load ~/Library/LaunchAgents/com.baseballsim.backup.plist
```

**Copy `~/baseball-sim-live/backups` somewhere else too** (an external drive, Time Machine includes it, or a cloud folder). A backup on the same disk doesn't survive that disk dying. To restore, stop the server and run `deploy/scripts/restore.sh <snapshot>`; see the backup guide.

## Part 6: Using Docker instead

Optional. Docker runs the same program in a container, so you need neither Go nor Node on the machine for this route.

### 6.1 Install Docker Desktop

```sh
brew install --cask docker
```

Open **Docker** from Applications once and accept the terms; wait until the whale icon says it is running. Check:

```sh
docker --version
docker compose version
```

### 6.2 The development stack

For trying it quickly, the repository's Compose file runs the server and the dev web server in containers:

```sh
cp deploy/.env.example deploy/.env      # optional; every setting has a default
make compose-seed                        # once: the 30-team league
make compose-up                          # the app on http://localhost:5173, the API on :8080
make compose-down                        # stop; the data stays in a Docker volume
```

### 6.3 The production image (one container, the web app inside)

```sh
docker build -f deploy/Dockerfile -t baseball-sim .
docker volume create baseball-data

# once: create the league and the season inside the volume
docker run --rm -v baseball-data:/data -e APP_ENV=prod -e ADMIN_TOKEN=x \
  --entrypoint /app/seed baseball-sim --seed 1 --teams 20 --leagues 2 --divisions 2
docker run --rm -v baseball-data:/data -e APP_ENV=prod -e ADMIN_TOKEN=x \
  --entrypoint /app/season baseball-sim --seed 1 --teams 20 --leagues 2 --divisions 2 \
  --games 114 --slot 1h --pace 1 --rest-days saturday,sunday

# run it, restarting after a reboot, with a 30-second stop grace period
docker run -d --name baseball --restart unless-stopped --stop-timeout 30 \
  -p 8080:8080 -v baseball-data:/data -e ADMIN_TOKEN="your-long-token" \
  baseball-sim
```

Open **http://localhost:8080** (or your Mac's address from another device). Logs: `docker logs -f baseball`. Stop: `docker stop baseball`. Backups from Docker: [docs/ops/backup-restore.md](ops/backup-restore.md) (it covers `dbtool` inside the container and a restore recipe). The production image is new and was not built in the environment this guide was written in, so if its build fails, the native route in Parts 4 and 5 is the tested one.

## Updating, moving data, uninstalling

### Updating to a newer version

```sh
cd ~/Projects/baseball-sim
git switch main && git pull
make build                      # rebuilds the web app and bin/server
```

Then restart the server (`launchctl unload` / `load` as in 5.1, or Ctrl-C and `bin/server`). The server applies any new database migrations itself when it starts.

**If a season is in progress**, take a backup first (5.2) and read the note on versions: games that are mid-play resume only with the engine version they started with. If you changed the simulation (`config/sim.yaml` or engine code) between versions, games in flight are marked failed. Finished games are never affected. Update between game-days, or when no game is running.

### Moving your data from another machine

To carry a league or season to the new Mac, take a snapshot **on the old Mac** with the backup script (never copy the live file), move that one `.db` file over, and restore it on the new Mac:

```sh
# on the old Mac
DATABASE_PATH=data/season.db BACKUP_DIR=~/Desktop/snap DBTOOL="go run ./cmd/dbtool" deploy/scripts/backup.sh

# on the new Mac, with the server stopped
DATABASE_PATH=$HOME/baseball-sim-live/data/baseball.db DBTOOL=$PWD/bin/dbtool \
  deploy/scripts/restore.sh ~/Desktop/snap/baseball-<time>.db
```

Run the **same version of the code** on both Macs (`git log -1` on each).

### Uninstalling

```sh
launchctl unload ~/Library/LaunchAgents/com.baseballsim.server.plist
launchctl unload ~/Library/LaunchAgents/com.baseballsim.backup.plist
rm ~/Library/LaunchAgents/com.baseballsim.*.plist
rm -r ~/baseball-sim-live            # the data and backups: only if you are sure
```

## Troubleshooting

| Symptom | Likely cause and fix |
|---|---|
| `command not found: brew` (after installing) | The installer's "Next steps" `PATH` lines weren't run. See [1.2](#12-homebrew), then open a new Terminal. |
| `command not found: go` / `node` | Open a new Terminal window; check `~/.zprofile` has the Homebrew line (and the `node@24` line); see 1.3 and 1.4. |
| `go: ... requires go >= 1.23` | Go is too old: `brew upgrade go`. |
| `npm ERR! engine` / `Unsupported engine` | Node is too old: you need 22.18+ or 24.12+. See [1.4](#14-node). |
| `make: *** No rule to make target` | You are not in the repository folder: `cd ~/Projects/baseball-sim`. |
| `bind: address already in use` | Something else uses port 8080 (or 5173). Find it with `lsof -iTCP:8080 -sTCP:LISTEN`. Use another port: `HTTP_ADDR=:8081 bin/server`, or `make season PORT=8081`. |
| `config: ADMIN_TOKEN: required` / `DATABASE_PATH: required` | `APP_ENV=prod` needs both set. Export them (4.3) or use `server.env` (5.1). |
| `config: DEMO_GAMES: must be 0 in prod` | Demo mode is dev-only; unset `DEMO_GAMES`. |
| The page loads but there is no league / no games | You haven't created a league and a season in that database: 4.3 and 4.4 (or `make season` in dev). The server and `bin/seed` must use the **same** `DATABASE_PATH`. |
| The page says the app isn't built in ("This server has no web app built in") | You ran a server built without the web app. Use `make build`, or set `SPA_DIR=web/dist` after `npm --prefix web run build-only`. |
| Other devices can't reach `http://<mac>:8080` | The firewall prompt was declined (4.6), you set `HTTP_ADDR=127.0.0.1:8080`, or you are on a different network or Wi-Fi isolation is on. |
| The live board shows no games between game-days | Expected. Nothing is due on rest days or between slots; see `/schedule`. Check the Mac wasn't asleep (4.7). |
| Games all "caught up" at once after a restart | The Mac was off or asleep when they were due; the scheduler plays late games in fast mode so none are lost. |
| First `make lint` or `make sqlc` is very slow | They compile pinned tools (golangci-lint, sqlc) the first time. Wait. |
| `database is locked` | Only one program should write the database. Stop a second server, or whatever else has the file open, before running `bin/seed` or `bin/season` against it. |
| Games marked failed after an update | The engine version changed under a game that was in flight; see "Updating". Finished games are fine. |

Where to look next: the [README](../README.md) (all the settings and the season options), [docs/ops/deploy.md](ops/deploy.md) (the single-binary build), [docs/ops/shutdown.md](ops/shutdown.md), [docs/ops/backup-restore.md](ops/backup-restore.md) and [docs/ops/streaming.md](ops/streaming.md) (running it for other people).

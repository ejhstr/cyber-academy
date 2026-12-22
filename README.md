# Cyber Academy

A self-hosted, single-user cybersecurity academy. Realism first: the labs are real services in
isolated Docker networks, with defenses that react and logs you can analyse. Around them sit a
TikTok-style flashcard trainer, a concept map, step-by-step guides, certification practice and a
vulnerability news feed that refreshes itself. It was built to run on an old 4 GB laptop.

> 🇮🇹 Interfaccia e contenuti in italiano e inglese. 🇬🇧 Interface and content in Italian and English.
> The in-lab machines belong to fictional Italian companies, so some of their pages and files are in Italian.

> ⚠️ For education only, on the bundled labs or on systems you are authorised to test. The lessons,
> labs and questions were written with the help of an AI and have not been reviewed by a certified
> expert — see [LEGAL.md](LEGAL.md).

## A look

| Home | Certifications |
|---|---|
| ![Home](docs/screenshots/home.png) | ![Certifications](docs/screenshots/certs.png) |

| Flash micro-lessons | Vulnerability news |
|---|---|
| ![Flash](docs/screenshots/flash.png) | ![News](docs/screenshots/news.png) |

## What's inside

- **56 labs** as real containers on internal Docker networks with no internet access. You work from
  a persistent **attacker box** (Kali, tmux) through a **browser terminal** that also works on a
  phone or tablet. One lab runs at a time; it pauses itself after 60 minutes idle (RAM freed,
  filesystem kept) and you can reset it anytime.
- **A school, not a game**: paths → labs → exams, over 5 levels (Base → Esperto). Each lab has a
  1–10 difficulty, and you earn points and ranks (Recluta → Elite). Progress is shown honestly,
  without trophies or confetti. **Hints stay hidden** until you spend points to unlock one; hardcore
  mode removes them. Give up on a lab and it reveals a full walkthrough.
- **Placement test** (54 questions + a hands-on lab) that measures your level per area and marks the
  modules you already know as passed.
- **Flash** — 50 swipeable decks of micro-lessons and quick challenges, phone-first, worth a modest
  number of ranking points.
- **Maps** — finishing a Flash deck lights up the concepts it covers on a concept map, so you can
  see what you have learned and what connects to what.
- **Guides** — 9 longer reference pages (methodology, nmap, Linux, web recon, passwords, privilege
  escalation, SQL injection, writing a report…).
- **Vulnerability news** — CVEs from NVD, active-exploitation flags from CISA KEV, GitHub advisories
  and public exploits, refreshed every 6 h. Each one gets a plain-language explanation built from
  148 bilingual CWE cards, the CVSS vector put into words, and its real-world status (exploited /
  public exploit / patch available).
- **Certification practice** (`content/exams/`) — original questions mapped to the public objectives
  of well-known exams: CompTIA Security+ (272), CySA+ (255), PenTest+ (270), ISC2 CC (300) and the
  hands-on eJPT (177, answered on the academy's own labs). Practice by domain with an explanation
  after every answer, or take a full exam-style simulation: domain-weighted, a clock that keeps
  running, flag-for-review and a per-domain report. Questions and options are shuffled every attempt.
  Test content is English only, like the real exams. No real exam item is reproduced.
- **Lightweight and private**: one Go binary (~25 MB RAM idle) with SQLite and an embedded Svelte UI.
  It listens only on `localhost` by default — never on the LAN. There is no login: it answers only
  programs run by your own user and, if you opt in with `ACADEMY_TAILSCALE=1` (see Install), your own
  devices over Tailscale. [SECURITY.md](SECURITY.md) says what it protects you from, and what not.

## Requirements

- Linux with **Docker** (your user in the `docker` group). Keep Docker and the kernel up to date: they
  are what holds the labs in. Note that whoever is in the `docker` group can become root.
- To build: **Go ≥ 1.26** (it fetches the exact version in `go.mod` by itself), **Node ≥ 20.19**, and
  a **C compiler** (`gcc` — for the SQLite driver).
- About **9 GB** of disk for the Docker images (the attacker box is ~3 GB, lab images are small),
  and ~1 GB of free RAM while a lab runs. `make check` verifies the build tools before building.

## Install

```bash
make build                                  # checks the tools, builds the UI and the binary
./deploy/install.sh                         # installs ~/.local/bin/academy + a systemd --user service
# or, to also reach it over Tailscale from your own devices:
ACADEMY_TAILSCALE=1 ./deploy/install.sh
```

The installer keeps these choices: the next time you run it, or `make install`, you need not repeat them.

[docs/tailscale.md](docs/tailscale.md) walks through Tailscale from scratch: installing it on the server and on your phone, finding the address, and who it lets in.

The installer prints any one-time step it cannot do itself, for example:

```bash
sudo usermod -aG docker $USER        # lets the academy manage lab containers
sudo loginctl enable-linger $USER    # starts the service at boot, before you log in
```

Then open <http://localhost:8787> (and, if you opted into Tailscale, `http://<tailscale-ip>:8787`
from your other devices). The interface opens in your browser's language; you can switch it in Settings. The first lab start
builds the attacker image (~10–20 min, once) — run `make attacker` to do it ahead of time.

## Daily use

```bash
academy status     # service, docker, RAM, active lab, rank
academy start      # start the service
academy stop       # pause the active lab, then stop the service
academy logs       # follow the log
academy url        # print the local + Tailscale URLs
academy restore F  # put a backup in the place of the database
academy version    # print the version
```

What you keep in the attacker box (`/root`) survives updates, and so does anything a lab managed to
plant there. For a clean one, with no lab running:

```bash
docker rm -f academy-attacker && docker volume rm academy-attacker-home
```

## Updating

```bash
git pull
make install       # rebuilds and restarts the service
```

Lab and attacker images are rebuilt automatically the next time you start a lab whose files changed,
so an update reaches the labs too. Your progress is kept.

## Backups and restore

Your progress (not the news, which re-downloads) is backed up to
`~/.local/share/academy/backups/` once a day, and on demand from Settings. The 14 most recent are
kept. To go back to one:

```bash
academy restore ~/.local/share/academy/backups/academy-YYYYMMDD.db
```

It stops the service for a moment and keeps the database it replaces, so you can undo it. Do not copy
the file over `academy.db` by hand: SQLite would mix it with the last changes of the old one.

## Uninstall

```bash
systemctl --user disable --now academy.service
rm ~/.config/systemd/user/academy.service ~/.local/bin/academy
docker ps -aqf label=academy=1 | xargs -r docker rm -f
docker network ls -qf label=academy=1 | xargs -r docker network rm
docker images -qf 'reference=academy*/*' | sort -u | xargs -r docker rmi -f
docker volume rm academy-attacker-home # deletes the files you kept in the attacker box
rm -rf ~/.local/share/academy          # deletes your progress too
```

## Configuration (environment variables)

| Variable | Default | |
|---|---|---|
| `ACADEMY_PORT` | `8787` | HTTP port |
| `ACADEMY_DATA` | `~/.local/share/academy` | database + daily backups |
| `ACADEMY_CONTENT` | `./content` | labs, lessons, questions, CWE cards |
| `ACADEMY_IDLE_MINUTES` | `60` | auto-pause timeout |
| `ACADEMY_NEWS_HOURS` | `6` | news refresh interval; `0` = only when you ask for it |
| `ACADEMY_TAILSCALE` | off | `1` = also answer your own devices over Tailscale; `all` = every device in your tailnet |

## Testing

```bash
make test                      # go vet + unit tests, and all content (labs, questions) loads
go run ./cmd/labtest           # build, start and flag-check every lab (its own containers)
go run ./cmd/labtest w0 rt     # only some labs; -rebuild forces a fresh build
bash scripts/smoke.sh          # build the trickiest labs and run their documented exploit
```

## Writing a lab

A lab is a folder `content/labs/<id>/` with a `lab.yaml` plus Dockerfiles. See
`content/labs/f00-orientamento` for a complete, commented example. The key fields:

```yaml
id: my-lab
level: medio          # base | facile | medio | difficile | esperto
score: 5              # 1-10
networks:
  - {name: dmz, subnet: 10.66.42.0/24, attacker: true}   # subnets must be unique per lab
hosts:
  - {name: web, build: web, ips: {dmz: 10.66.42.10}, mem_mb: 96}
flags:                # random value planted at start, regenerated on reset
  - {id: user, points: 30, host: web, path: /home/bob/user.txt, owner: "bob:bob", mode: "0600"}
questions: [...]
hints: [...]          # ordered, each with a point cost
solution: {it: "...", en: "..."}   # walkthrough, shown only after finishing or giving up
```

Unknown keys are refused, so a typo does not go unnoticed. For made-up companies use reserved names
(`something.example`) and documentation addresses (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`).

Base images are pinned by digest (`scripts/pin-base-images.sh` updates them). Lessons, guides and
Flash decks are plain YAML read at startup — add one and restart, no rebuild.

## Layout

```
cmd/academy         CLI + server entry point
cmd/labtest         builds and starts every lab to check it still works
internal/docker     minimal Docker Engine API client (unix socket)
internal/labs       lab specs, lifecycle, flags, scoring, exams, idle watcher
internal/news       feeds, CVSS explainer, CWE cards, queries
internal/placement  the placement test
internal/server     JSON API, WebSocket terminal, host guard
web/                Svelte UI (embedded in the binary)
content/            paths.yaml, labs/, decks/, guides/, exams/, cwe/, placement.yaml, images/attacker
```

## Licence and legal

- Code: [MIT](LICENSE).
- Lessons, labs and questions (`content/`): [CC BY-SA 4.0](content/LICENSE.md).
- Bundled software and fonts: [THIRD_PARTY_LICENSES.txt](THIRD_PARTY_LICENSES.txt).
- Use, trademarks and the terms of the vulnerability feeds: [LEGAL.md](LEGAL.md).

Not affiliated with, sponsored or endorsed by CompTIA, INE, ISC2 or any other certification body.
This product uses the NVD API but is not endorsed or certified by the NVD.

# Contributing

Thanks for your interest in Cyber Academy! This is a personal, educational project, and fixes and
new content are very welcome — especially corrections to the teaching material.

## Prerequisites

- **Go ≥ 1.26** (it fetches the exact version in `go.mod` by itself)
- **Node ≥ 20.19**
- A **C compiler** (`gcc`) — the SQLite driver (`go-sqlite3`) is built with CGO.

Docker is only needed to run the labs (and the lab build check below), not for the unit tests.

## Build

```bash
make build
```

This runs `make check` (which verifies the build tools), builds the Svelte UI in `web/`, and
compiles the `academy` binary into `bin/`. The UI is embedded in the binary, so it is always built
first.

## Project layout

```
cmd/academy         command line and server
cmd/labtest         builds and starts every lab to check it still works
internal/docker     minimal client for the Docker Engine API (unix socket)
internal/labs       lab format, lifecycle, flags, scoring, exams, idle watcher
internal/news       feeds, CVSS explainer, CWE cards, queries
internal/placement  the placement test
internal/server     JSON API, WebSocket terminal, access control
web/                Svelte interface (embedded in the binary)
content/            paths.yaml, labs/, decks/, guides/, exams/, cwe/, placement.yaml, images/attacker
```

## Tests

```bash
make test             # go vet + go test, and checks that all content (labs, lessons, questions) loads
go run ./cmd/labtest  # builds, boots and flag-checks every lab in its own containers (needs Docker)
```

`make test` is what runs on every push and pull request. `go run ./cmd/labtest` proves the labs
still build and start after a change to a base image, a Dockerfile or the engine; it uses a
throwaway database and its own containers, so your progress and your running lab are never touched.
It builds many images and is slow, so it runs on a weekly/manual workflow rather than per push — run
it locally when you touch a lab. You can limit it to some labs (`go run ./cmd/labtest w0`) or force a
fresh build with `-rebuild`. The trickiest labs' exploit paths are checked separately by
`bash scripts/smoke.sh`.

Building a lab, or running `labtest`, runs the code of that lab on your computer, with internet access
while the image is built. Before you try somebody else's branch, read what it changes — in a separate
clone, because images built there replace those of your own academy.

## Adding a lab

A lab is a folder `content/labs/<id>/` with a `lab.yaml` and its Dockerfiles. Start from the fully
commented example in [`content/labs/f00-orientamento`](content/labs/f00-orientamento). The key fields:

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

Unknown keys are refused, so a typo does not go unnoticed. A new lab should:

- plant its flag(s) and pass `go run ./cmd/labtest <id>`;
- use reserved names (`something.example`) and documentation addresses (`192.0.2.0/24`,
  `198.51.100.0/24`, `203.0.113.0/24`) for made-up companies;
- include a `solution:` walkthrough;
- be named in the lists of [README.md](README.md) and [README.it.md](README.it.md).

Base images are **pinned by digest** — run `scripts/pin-base-images.sh` to update the pins instead
of editing digests by hand. Lessons, guides and Flash decks are plain YAML read at startup: add one and
restart, there is nothing to build.

## Content language

Learner-facing content is **bilingual, Italian + English** (`it` / `en` fields): lessons, labs,
guides, Flash decks, hints and solutions all need both. The **one exception** is **certification
exam content** (`content/exams/`), which is **English only**, like the real exams.

## Licences

- **Code** is [MIT](LICENSE).
- **Lessons, labs and questions** (`content/`) are [CC BY-SA 4.0](content/LICENSE.md): you may reuse
  and change them, including commercially, if you credit "Cyber Academy", say what you changed, and
  share the result under the same licence. (The lab machines' own source — Dockerfiles, scripts, web
  apps — is MIT, like the rest of the project.)

By contributing, you agree to license your contribution under these same terms.

## A note on the teaching content

The lessons, labs and questions were written **by an AI** and have **not been reviewed
by a certified expert**. Mistakes are expected, and corrections are among the most useful
contributions you can make. If you spot a wrong, misleading or mistranslated item, please open a
**Content error** issue with the lab / exam id and what is wrong.

## Pull requests

Please make sure `make test` passes, keep content bilingual where it applies, and don't include any
personal data. See the [pull request template](.github/PULL_REQUEST_TEMPLATE.md) for the full
checklist.

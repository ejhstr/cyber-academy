<p align="center"><img src="docs/images/logo.svg" width="80" height="80" alt=""></p>

<h1 align="center">Cyber Academy</h1>

<p align="center">
  A free cybersecurity academy that runs on your own computer, in your browser.<br>
  56 hands-on labs, certification practice and vulnerability news, in English and Italian.
</p>

<p align="center">
  <a href="https://github.com/ejhstr/cyber-academy/actions/workflows/ci.yml"><img src="https://github.com/ejhstr/cyber-academy/actions/workflows/ci.yml/badge.svg" alt="Tests"></a>
  <a href="https://github.com/ejhstr/cyber-academy/releases/latest"><img src="https://img.shields.io/github/v/release/ejhstr/cyber-academy?label=release&color=00854a" alt="Latest release"></a>
  <a href="#licence"><img src="https://img.shields.io/badge/licence-MIT%20%2B%20CC%20BY--SA%204.0-1f6fc5" alt="Licence: MIT and CC BY-SA 4.0"></a>
</p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="#whats-inside">What's inside</a> ·
  <a href="#is-it-safe-to-run">Is it safe to run?</a> ·
  <a href="docs/manual.md">Manual</a> ·
  <a href="README.it.md">Italiano</a>
</p>

<p align="center">
  <img src="docs/images/lab.gif" width="820" alt="The first lab: start it, scan the server with nmap in the browser terminal, answer two questions.">
</p>

Each lab is a small network of machines running in Docker: an online shop with a SQL injection, a
server somebody broke into, a company domain to explore. You work on it from a Kali terminal in the
browser, answer questions and collect flags. There is no account to create and nothing to pay, and it
was built to run on an old laptop with 4 GB of memory.

> [!NOTE]
> An AI wrote the code, the labs, the lessons and the questions, and no certified expert has reviewed
> them. See [how it was made](#how-it-was-made).

> [!WARNING]
> Use what you learn only on these labs, or on systems you are authorised to test.

## Install

| You need | |
|---|---|
| Computer | A 64-bit PC (x86-64) with Linux, in a version from 2022 or later |
| Memory | 4 GB, with about 1 GB free while a lab runs |
| Disk | About 6 GB for the first lab, 10 GB if you open them all |
| Software | Docker 20.10 or later |

Tested on Ubuntu 22.04 and 24.04, Debian 12 and 13, and Kali. On Windows or macOS, use a virtual machine
with Linux. WSL 2 is untested.

**1. Install Docker**, if you do not have it. On Ubuntu, Linux Mint, Kali and Debian 13:

```bash
sudo apt update
sudo apt install docker.io docker-buildx
sudo usermod -aG docker $USER
```

On Debian 12 leave out `docker-buildx`: it has no such package and does not need it. For any other
system, follow [Docker's guide](https://docs.docker.com/engine/install/), then run the last command.

**2. Download the academy and install it:**

```bash
wget https://github.com/ejhstr/cyber-academy/releases/latest/download/cyber-academy-linux-x86_64.tar.gz
tar xzf cyber-academy-linux-x86_64.tar.gz
./cyber-academy/deploy/install.sh
```

The installer does not need `sudo`. It sets up a small service for your user, and tells you if something
is missing.

**3. Open <http://localhost:8787>** and start the first lab, *Orientation: first contact*. The first
start takes 10 to 20 minutes, because it builds the Kali box you work from. That happens once: later
starts take seconds, or a few minutes for a lab you have never opened.

To use it from your phone, see [docs/tailscale.md](docs/tailscale.md). Updates, backups, settings and
uninstalling are in the [manual](docs/manual.md).

<details>
<summary><b>Build it from source instead</b></summary>
<br>

Besides Docker you need Go 1.26 or later, Node 20.19 or later and a C compiler (`gcc`). `make check` tells
you which one is missing.

```bash
git clone https://github.com/ejhstr/cyber-academy.git
cd cyber-academy
make install
```

</details>

## What's inside

### 56 labs on 9 lines

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/lines-dark.png">
  <img src="docs/images/lines-light.png" alt="The course as a metro map: placement test, 9 foundation labs, then six lines (web, Linux privilege escalation, Active Directory, blue team, red team, binary exploitation) that meet again at the elite exam.">
</picture>

Every dot is a lab. The placement test (54 questions and a hands-on lab) shows you where to start, and
marks as passed what you already know. After the foundations you choose your line. The last stop is a
full pentest of a fictional company, with a report to write.

<details>
<summary><b>What each line covers</b></summary>
<br>

| Line | Labs | From | To |
|---|---|---|---|
| **Foundations** | first contact, shell and permissions, network reconnaissance, service enumeration, web basics, passwords and hashes, layered encodings, data hidden in files, final exam | basic | easy |
| **Web Pentest** | SQL injection, IDOR, CORS, command injection, SSRF, file upload, SSTI, stored XSS, file inclusion, XXE, JWT, insecure deserialization, and three flaws taken from the news (GeoServer, an MCP bridge, the Vite dev server) | easy | hard |
| **Linux Privilege Escalation** | sudo and capabilities, cron jobs, PATH hijacking, GTFOBins, LD_PRELOAD, wildcards with tar, a writable `/etc/passwd`, file capabilities | easy | medium |
| **Active Directory** (simulated with Samba) | first foothold, password spraying, secrets in SMB shares, lateral movement, final exam | medium | expert |
| **Blue Team** | hardening audit, phishing triage, SSH brute force, a compromised server, threat hunting, a Drupal incident, access-log analysis | easy | medium |
| **Red Team Operations** | enumeration and first access, password spraying, an exposed SSH key, pivoting across two networks, from recon to code execution | easy | medium |
| **Binary Exploitation** | stack overflow, overwriting a variable, format strings, integer overflow, ROP | easy | hard |
| **Elite exam** | a whole company, from the outside to its production database | expert | expert |

</details>

One lab runs at a time. It pauses itself after an hour without activity and keeps your work, and you can
reset it whenever you like. Hints cost points. If you give up, you get the full walkthrough.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/lab-dark.png">
  <img src="docs/images/lab-light.png" alt="A blue team lab: the line with its seven stations, the difficulty, the lesson and the flags to find.">
</picture>

Seven labs are on the defending side. In this one you get the access log of a web server that was
attacked, and you find out who did it, how, and what they took.

### Short lessons for your phone

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/phones-dark.png">
  <img src="docs/images/phones-light.png" alt="Three phone screens in Italian: a card on SQL injection, the concept map with 110 of 254 concepts unlocked, and a lab terminal.">
</picture>

The 50 Flash decks explain one topic each in a few cards, with a quick test at the end. A finished deck
lights up its concepts on a map, so you can see what you know and what it connects to. The lab terminal
works on a phone too.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/map-dark.png">
  <img src="docs/images/map-light.png" alt="The concept map of the web area, with the learned concepts lit in green and the others locked.">
</picture>

### Certification practice

<img src="docs/images/exam.png" alt="A Security+ practice question about MFA fatigue, answered wrongly: the right option, the reason and the exam objective are shown.">

The 1,274 original questions follow the public objectives of five exams: CompTIA Security+ (272),
CySA+ (255) and PenTest+ (270), ISC2 CC (300), and eJPT (177, answered on the academy's own labs).
You can practise one topic at a time, with an explanation after every answer, or take a timed simulation
that ends with a report for each domain. No question is copied from a real exam. This part is in English
only, like the exams.

### Vulnerability news

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/cve-dark.png">
  <img src="docs/images/cve-light.png" alt="A Drupal vulnerability: actively exploited, public exploit, fix available, with the flaw explained in plain words and a related lab.">
</picture>

New CVEs arrive every six hours. For each one you see what the flaw is in plain words, how to prevent it,
whether attackers are already using it and whether there is a fix. When the academy has a lab on the same
kind of flaw, there is a link to it.

There are also 9 longer guides, on topics such as nmap, web reconnaissance and how to write a report.

## Is it safe to run?

- The labs sit on closed Docker networks. They cannot reach the internet, your computer or your home network.
- The academy answers only on your own computer, unless you turn on Tailscale for your other devices.
- There is no account and no tracking. It goes online to download the vulnerability news and to build the labs.
- To start labs it needs the `docker` group, which is as powerful as root. Keep Docker and your system up to date.

[SECURITY.md](SECURITY.md) says in detail what is protected and what is not.

## How it was made

An AI, [Claude Code](https://claude.com/claude-code), wrote the code, the labs, the lessons and the
questions, directed by one person. [AI-DECLARATION.md](AI-DECLARATION.md) says who did what.

- Automatic tests run on every change. Once a week GitHub builds and starts every lab and checks that its flags are in place.
- The labs were tested by solving them.
- No certified expert has reviewed the lessons and the questions. If one disagrees with an official source, trust the source and please [report the mistake](https://github.com/ejhstr/cyber-academy/issues/new/choose).

## Documentation

- [Manual](docs/manual.md): everyday commands, updates, backups, settings, problems, uninstalling
- [Tailscale](docs/tailscale.md): open the academy from your phone or another computer
- [Contributing](CONTRIBUTING.md): tests, how to write a lab, how the project is laid out
- [Security](SECURITY.md) and [legal notice](LEGAL.md)

## Licence

- Code: [MIT](LICENSE)
- Lessons, labs and questions (`content/`): [CC BY-SA 4.0](content/LICENSE.md)
- Bundled software and fonts: [THIRD_PARTY_LICENSES.txt](THIRD_PARTY_LICENSES.txt)

Not affiliated with, sponsored or endorsed by CompTIA, INE, ISC2 or any other certification body.
This product uses the NVD API but is not endorsed or certified by the NVD.

# Manual

How to use, update, back up, configure and remove the academy once it is installed. To install it, see
the [README](../README.md#install).

- [Everyday commands](#everyday-commands)
- [Updating](#updating)
- [Backups](#backups)
- [Settings](#settings)
- [The attacker box](#the-attacker-box)
- [If something does not work](#if-something-does-not-work)
- [Checking the download](#checking-the-download)
- [Uninstalling](#uninstalling)

## Everyday commands

The academy starts by itself and runs in the background, so you rarely need these:

```bash
academy status     # is it running, free memory, active lab, rank
academy stop       # pause the active lab, then stop the academy
academy start      # start it again
academy logs       # follow the log
academy url        # print the addresses it answers on
academy version    # print the version
```

If your shell does not find `academy`, add `~/.local/bin` to your `PATH`. The installer prints the line to use.

The interface opens in the language of your browser. You can change it in Settings.

## Updating

Your progress is in `~/.local/share/academy`, not in the folder of the program, so an update keeps it.

If you installed the ready-made package, replace the folder and run the installer again. From the place
where you unpacked it:

```bash
rm -r cyber-academy cyber-academy-linux-x86_64.tar.gz
wget https://github.com/ejhstr/cyber-academy/releases/latest/download/cyber-academy-linux-x86_64.tar.gz
tar xzf cyber-academy-linux-x86_64.tar.gz
./cyber-academy/deploy/install.sh
```

If you built it from source:

```bash
git pull
make install
```

A lab whose files changed is built again the next time you start it. The same goes for the attacker box:
the first lab you start after an update that changed it can take 10 to 20 minutes more. If the box is on, it
works until the new one is ready, then its terminals close and the new one takes its place. The files you
kept in its `/root` folder are still there, while the programs you installed in it yourself are not.

## Backups

Once a day the academy saves your progress in `~/.local/share/academy/backups/` and keeps the 14 most
recent copies. You can also make one from Settings. The vulnerability news is left out, because it can be
downloaded again.

To go back to a copy:

```bash
academy restore ~/.local/share/academy/backups/academy-YYYYMMDD.db
```

This stops the academy for a moment and keeps the database it replaces, so you can undo it. Do not copy
the file over `academy.db` by hand: SQLite would mix it with the last changes of the old one.

## Settings

Set a variable while you run the installer, from the folder of the academy, and it stays set after
updates. For example, to use another port:

```bash
ACADEMY_PORT=9000 ./deploy/install.sh
```

To go back to the default, run it once with an empty value: `ACADEMY_PORT= ./deploy/install.sh`.

| Variable | Default | |
|---|---|---|
| `ACADEMY_PORT` | `8787` | port of the web page |
| `ACADEMY_TAILSCALE` | off | `1` also answers your own devices over Tailscale, `all` every device in your tailnet. See [tailscale.md](tailscale.md) |
| `ACADEMY_IDLE_MINUTES` | `60` | minutes without activity before a lab is paused |
| `ACADEMY_NEWS_HOURS` | `6` | how often the news is refreshed, in hours. `0` means only when you ask |
| `ACADEMY_DATA` | `~/.local/share/academy` | progress, news and backups |

When you start the server by hand with `academy serve`, `ACADEMY_CONTENT` is the folder with the labs and
the lessons. The default is `./content`.

## The attacker box

It is a Kali container with the tools the labs need. What you save in its `/root` folder survives updates,
and so does anything a lab managed to plant there. For a clean one, with no lab running:

```bash
docker rm -f academy-attacker && docker volume rm academy-attacker-home
```

## If something does not work

**The page opens, but the labs do not start.** Run the installer again: it lists what is missing. The usual reasons are:

- Your user is not in the `docker` group yet: `sudo usermod -aG docker $USER`, then run the installer again.
- The Docker package of Ubuntu and Linux Mint comes without the part that builds images: `sudo apt install docker-buildx`.
- Docker is installed but not running: `sudo systemctl enable --now docker`.

**The first lab takes very long.** It builds the attacker box, which downloads about 600 MB. The page shows what it is doing.

**The page does not open.** `academy status` says whether the service is running and `academy logs` why it stopped.
If another program uses port 8787, choose another one as shown in [Settings](#settings).

**The academy stops when you log out, or does not start with the computer.** Run `sudo loginctl enable-linger $USER` once.

If none of this helps, [open an issue](https://github.com/ejhstr/cyber-academy/issues/new/choose) with the
last lines of `academy logs`. Read them first and remove anything personal.

## Checking the download

GitHub builds the package from the public code. To check that a file really comes from there, use the
[GitHub command line](https://cli.github.com):

```bash
gh attestation verify cyber-academy-linux-x86_64.tar.gz --repo ejhstr/cyber-academy
```

Each release also has a `.sha256` file. With both files in the same folder, this tells you whether the
download is complete:

```bash
sha256sum -c cyber-academy-linux-x86_64.tar.gz.sha256
```

## Uninstalling

```bash
systemctl --user disable --now academy.service
rm ~/.config/systemd/user/academy.service ~/.local/bin/academy
docker ps -aqf label=academy=1 | xargs -r docker rm -f
docker network ls -qf label=academy=1 | xargs -r docker network rm
docker images -qf 'reference=academy*/*' | sort -u | xargs -r docker rmi -f
docker volume rm academy-attacker-home   # deletes the files you kept in the attacker box
docker builder prune -f                  # empties the build cache, which holds several GB
rm -r ~/.local/share/academy             # deletes your progress too
```

The build cache is shared by everything you build with Docker: if you have other projects, their next
build takes longer. At the end delete the folder of the program and the archive you downloaded.

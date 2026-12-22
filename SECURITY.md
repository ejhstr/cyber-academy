# Security policy

Cyber Academy is a single-user tool that runs on your own machine and has no login. This page says who
can use it, what holds the labs in, and what is **not** protected.

## Who can reach it

- It listens on `localhost` only, never on the LAN. It answers programs run by the same user, not other
  users of the computer, and refuses web pages of other sites that try to use your browser.
- With `ACADEMY_TAILSCALE=1` it also listens on your Tailscale address, and answers only the devices
  that belong to the same Tailscale user. Shared and tagged devices are left out;
  `ACADEMY_TAILSCALE=all` lets the whole tailnet in.
- Everybody who can use it can open a terminal in the attacker box, with your files in it.

## What holds the labs in

- Labs are vulnerable on purpose, so assume that whoever attacks one becomes root in its container.
  Each container has limits on memory, CPU and processes, and Docker's default protections.
- Lab networks are internal: no internet, no address of your computer on them. The labs cannot reach
  your computer or your LAN.
- The attacker box is on an internal network too.

## What is not protected

- While the academy is not running, another user of the computer can take its port and show a page of
  their own there. While it is running, they cannot use it, but they can keep it busy.
- Tailscale in *userspace networking* mode, started by your own user, passes on the connections of the
  whole tailnet as if your user had made them. The normal mode, with a `tailscale0` interface, does not.
- Containers share the kernel of your computer: a bug in the kernel or in Docker can let a program out
  of a lab. Keep both up to date, and do not run labs from people you do not trust.
- To start labs, the academy needs the `docker` group, which is as powerful as root. A flaw that let
  somebody run commands in the server would give them your whole computer.
- Building an image runs its Dockerfile with internet access. Read a lab before you build it.
- Containers can fill the disk: the academy pauses the lab when less than 1 GB is free, but sets no
  limit on what each one writes.
- Lab base images are pinned by digest, but the packages they install and the attacker image are not.
- Backups and the database are readable by your user only, but not encrypted.

## Reporting

A security issue worth reporting is something that could harm the person running the academy, for example:

- somebody other than the owner using the academy, or a web page doing it through the owner's browser,
- a lab container reaching the computer it runs on, or its LAN,
- a way for a lab's output to run commands on the computer (outside Docker) or in the interface,
- the web interface showing the answer key of an exam or a lab, or the flag of a running lab.

The attack techniques in the labs are the point of the project; they are meant to be used **only** on
the bundled labs or on systems you are explicitly authorised to test. That is not an issue to report.

Please open a **private** security advisory on the GitHub repository ("Security" → "Report a
vulnerability"), or a normal issue if it is not sensitive. There is no bounty — this is a personal,
educational project.

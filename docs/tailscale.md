# Reaching the academy over Tailscale

By default the academy listens only on `localhost`, so you can open it only from the
computer it runs on. Tailscale gives you a second way in: a private, encrypted network
between your own devices. Turn it on and you can open the academy from your phone or your
laptop, without exposing it to your home network or the internet, and without any port
forwarding.

## What you need

- The academy installed on the computer that will run it (the "server"). See the [README](../README.md).
- A free [Tailscale](https://tailscale.com) account. The same account goes on every device you want to use.

## Set it up

1. **Install Tailscale on the server** and sign in. On Linux:

   ```bash
   curl -fsSL https://tailscale.com/install.sh | sh
   sudo tailscale up
   ```

   Use the normal daemon install shown here, not userspace networking (see the warning at the end).

2. **Install Tailscale on the devices you want to use** (phone, tablet, another laptop) from the app
   store or <https://tailscale.com/download>, and sign in with the same account. They now share a
   private network with the server.

3. **Reinstall the academy with Tailscale turned on:**

   ```bash
   ACADEMY_TAILSCALE=1 ./deploy/install.sh
   ```

   or, if it is already installed, `ACADEMY_TAILSCALE=1 make install`. The installer remembers the
   choice, so you do not repeat it next time. The academy now also listens on the server's Tailscale
   address. It picks the address up on its own as soon as Tailscale is running, so the order of steps
   1 and 3 does not matter.

4. **Find the address:**

   ```bash
   academy url
   ```

   It prints the local URL and the Tailscale one, for example `http://100.x.y.z:8787`. With MagicDNS
   on you can use the machine's name instead: `http://<machine-name>:8787`.

5. **Open it from your other device.** Type that Tailscale URL into the browser on your phone. The
   interface is the same as on the server, and it opens in the browser's language.

## Who gets in

- `ACADEMY_TAILSCALE=1` admits only the devices that belong to your own Tailscale account. Devices
  that someone shared with you, and tagged devices, are left out. The academy checks every connection
  against the Tailscale daemon, so a device that is not yours is refused even when it can reach the
  address.
- `ACADEMY_TAILSCALE=all` admits every device on your tailnet. Use it only if you trust everyone who
  is on it.
- To go back to localhost only, reinstall with `ACADEMY_TAILSCALE=0`.

The academy never listens on `0.0.0.0`, so nobody on your home network or the wider internet can
reach it. The only way in from outside the computer is a device on your tailnet.

## If your own devices are refused

The page says that the academy "answers only its owner". Run `tailscale status` on the server: it lists
every device with its owner. Then check that:

- the device is signed in with the same Tailscale account as the server;
- neither of the two has a tag. A tagged device belongs to nobody, so it is refused, and when the
  server is the tagged one, every other device is refused. If you need tags, use
  `ACADEMY_TAILSCALE=all`.

When the Tailscale daemon does not answer, the academy refuses every Tailscale device on purpose, and
`academy logs` says so.

## One warning: do not use userspace networking

If your own user runs `tailscaled` in *userspace networking* mode, every connection from the tailnet
looks to the academy as if that user had made it on the computer. That defeats the per-device check and
lets the whole tailnet in. The normal daemon install from step 1, the one with a `tailscale0` network
interface, does not have this problem. [SECURITY.md](../SECURITY.md) lists this point and the other
things to keep in mind.

Remember that anyone who can open the academy can open a terminal in the attacker box, with your files
in it. Keep your tailnet to devices you control.

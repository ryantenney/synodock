# synodock

`docker exec`, and a Docker Engine API for the stock `docker` CLI, for containers on a
Synology NAS, with SSH left off.

Synology's Container Manager has a web API, but no exec in it, and the usual answer
is to turn on SSH (which on DSM needs an administrator account) or expose the Docker
daemon. Container Manager's own Terminal tab runs shells in containers over a
websocket, though, with nothing but a DSM login. synodock speaks that websocket, and
the same web API calls the Container Manager UI makes.

```console
$ synodock exec mycontainer -- uname -a
Linux mycontainer 4.4.302+ #86009 SMP ... x86_64 GNU/Linux
$ synodock exec -it mycontainer bash
root@mycontainer:/#
```

> **Unofficial.** Not affiliated with or endorsed by Synology. It uses undocumented
> interfaces of DSM and Container Manager, which an update can change. Tested on
> DSM 7.3.2 with Container Manager 24.0.2.

## Install

```console
$ go install github.com/ryantenney/synodock@latest
```

Go 1.26+. One static binary, no runtime to install; macOS and Linux.

## Setup

Use a DSM account that has Container Manager permission. A dedicated one is best: you
can audit, rotate or disable it on its own. Don't mistake it for a low-privilege
account, though: whoever can drive Container Manager can start a privileged container
with the NAS's `/` mounted, so treat its password and tokens like root's SSH key. An
exec runs as each container's default user, often root, the same as the Terminal tab.

Set the address and account in the environment or in `~/.config/synodock/config.toml`:

```toml
url = "https://nas.example.com:5001"
user = "docker"
```

| Setting | Environment | Config file | |
|---|---|---|---|
| DSM address | `SYNODOCK_URL` | `url` | required |
| Account | `SYNODOCK_USER` | `user` | required |
| Password | `SYNODOCK_PASSWORD` | | else `password_command`, else the macOS keychain, else a prompt |
| Password command | `SYNODOCK_PASSWORD_COMMAND` | `password_command` | prints the password |
| 2FA code command | `SYNODOCK_OTP_COMMAND` | `otp_command` | prints a current code, when DSM asks for one |
| Skip certificate check | `SYNODOCK_INSECURE` | `insecure` | `true` (or `--insecure`) connects without verifying the NAS's TLS certificate, for an expired or self-signed one on a network you trust |
| Idle exit | `SYNODOCK_IDLE_EXIT` | `idle_exit` | how long `serve` waits idle before exiting, e.g. `"30m"`; `"0"` never; default 15m when started on demand |
| Keychain service (macOS) | `SYNODOCK_KEYCHAIN` | `keychain` | default `synodock`; account = `user@host`, else the user |
| Registry | `SYNODOCK_REGISTRY` | `registry` | for `project deploy --pull` and `image pull`, e.g. `"https://registry.example.com"`; `--registry` overrides |
| Registry pull address | `SYNODOCK_REGISTRY_PULL` | `registry_pull` | where the NAS pulls from when it isn't `registry` (its loopback port, say); images are named after it; `--registry-pull` overrides |
| Registry account | `SYNODOCK_REGISTRY_USER` | `registry_user` | `--user` overrides |
| Registry password | `SYNODOCK_REGISTRY_PASSWORD` | | else `registry_password_command` |
| Registry password command | `SYNODOCK_REGISTRY_PASSWORD_COMMAND` | `registry_password_command` | prints the registry password |

On macOS, store the password in the keychain once (`-a docker@nas.example.com`
instead keeps the same account name on several NAS apart):

```console
$ security add-generic-password -s synodock -a docker -w
```

Anywhere else, or to keep it in another store, point `password_command` at it. The
commands run under `sh` and the first line they print is used:

```toml
password_command = "secret-tool lookup service synodock user docker"   # GNOME/KDE
# password_command = "pass show nas/docker"
# password_command = "op read op://Private/NAS/password"                # 1Password
```

### Two-factor authentication

The first login with a code saves a device token (in the keychain on macOS,
otherwise in `~/.config/synodock/`, mode 0600), and later logins need no code. DSM
lists it under the account's trusted devices, where you can revoke it. When DSM
asks for a code, synodock takes it from `otp_command` if set, else asks on the
terminal, else fails. Or give one directly:

```console
$ synodock login --otp 123456
```

`otp_command` lets a machine with no one at the keyboard log in the first time, or
again after the device token is revoked. The command prints the code, so the TOTP
secret stays in your store; but a store holding both the password and the secret is
a full login on its own, from anywhere, until 2FA is re-enrolled:

```toml
otp_command = "op read 'op://Private/NAS/one-time password?attribute=otp'"
# otp_command = "oathtool --totp -b \"$(security find-generic-password -s synodock-totp -w)\""
```

### Several NAS

Name each NAS in a `[nas.NAME]` section, with the same settings as the top level:

```toml
default = "home"   # what `synodock use home` writes

[nas.home]
url = "https://nas.example.com:5001"
user = "docker"

[nas.office]
url = "https://office-nas.example.com:5001"
user = "svc-docker"
password_command = "op read op://Work/office-nas/password"
```

synodock picks the NAS the way the docker CLI picks its engine, first match wins:

| synodock | like docker's |
|---|---|
| `-H https://user@nas:5001` | `-H` |
| `--nas NAME` | `--context NAME` |
| `SYNODOCK_URL` (with `SYNODOCK_USER`) | `DOCKER_HOST` |
| `SYNODOCK_NAS` | `DOCKER_CONTEXT` |
| `default =`, set by `synodock use NAME` | `docker context use` |
| `url` and `user` at the top of `config.toml` | the default socket |

A `[nas.NAME]` profile is self-contained, as a docker context is: `SYNODOCK_PASSWORD`
and the other `SYNODOCK_*` settings only apply to a NAS given by `-H` or
`SYNODOCK_URL`, or to the one at the top. `synodock use` lists them and marks the
one in use.

### An expired or self-signed certificate

DSM's own certificate is self-signed, and a Let's Encrypt one can lapse. If synodock
says `x509: certificate has expired` (or `signed by unknown authority`), the fix is
a valid certificate; until then `--insecure` skips the check for one command
(`synodock --insecure --nas home ps`), or `insecure = true` in the NAS's section does
it for every command, `serve` and the service included. It turns off what keeps
someone between you and the NAS from reading the DSM password: use it only on a
network you trust.

## Commands

Commands come in docker-style groups, `synodock container ls`, with `ps`, `logs`,
`top` and `exec` as top-level shortcuts, as docker has them. `synodock GROUP` lists a
group's commands; more groups (projects, images, networks, registries) are coming,
see `docs/roadmap.md`.

```console
$ synodock ps [-a]                          # containers
$ synodock logs NAME [-n 100]               # a container's log
$ synodock top NAME                          # its processes (Container Manager's Processes view)
$ synodock exec NAME -- COMMAND...          # exits with the command's status
$ synodock exec -it NAME bash               # interactive
$ printf 'data' | synodock exec -i NAME -- cat
$ synodock exec -d NAME -- sleep 600        # in the background; returns at once
$ synodock serve                            # Docker API on ~/.cache/synodock/docker.sock
$ synodock --nas office serve --docker-context   # office.sock, and docker context synology-office
$ synodock project ls                       # Container Manager projects
$ synodock project config NAME [-o FILE]    # a project's compose file
$ synodock project up|down|start|stop|restart NAME   # compose build/clean/start/stop/restart, streamed
$ synodock project create NAME FILE [--path DIR]     # the folders are made too
$ synodock project update NAME FILE         # stopped projects only; the old file is backed up
$ synodock project plan NAME [--image TAR]... [--pull REPO[:TAG]]... [--compose FILE]   # what deploy would do
$ synodock project deploy NAME [same flags] [-y]     # load/pull while up, then down, update, up, wait healthy
$ synodock use [NAME]                       # list the NAS, or pick the default
$ synodock --nas home service install       # serve started on demand by launchd/systemd
```

### exec

- It runs as the container's default user, often root, unless `-u USER` (a name, a uid,
  or `user:group`): the command is wrapped in whatever the image has to switch user,
  util-linux's `setpriv`, `gosu`, `su-exec`, or `su` (busybox's too, which takes names
  only, so a uid is looked up and `user:group` needs one of the others). `-u` needs the
  exec to run as root, and can't be used with `--raw`.
- By default stdout and stderr come back apart, as `docker exec` without `-t` gives them;
  with `-i`, `-t` or `--raw` they're merged, as on a terminal. Order between the two
  streams is as they arrive.
- By default the output is framed: in the container, `dd` cuts it into chunks, each
  is gzipped and hex-encoded by `od`, and `awk` sends them as records acknowledged
  one at a time, each with a checksum (the relay splits and reorders pieces of a record;
  the checksum puts them back in order). The output arrives complete, in order and
  binary-safe, slow output stays live, and the exit status is exact. That needs `sh`, `dd`, `od` and `awk` in
  the image (tested on Debian and busybox-based images); gzip is used when
  present (`--no-gzip` or `SYNODOCK_GZIP=0` turns it off).
- `-i`, `-it` and `--raw` pass output through as it arrives, and it **can arrive out
  of order**: the websocket relay on the NAS reorders output that's produced
  quickly. `--raw` runs the command without `sh` and can't report an exit status.

### Copying files and piping stdin

`synodock exec -i` with stdin piped (not a terminal) sends it through synodock-agent,
whole and in order, so binary data survives and the exit status comes back:

```console
$ synodock exec -i web -- sha256sum < backup.tar
```

`synodock cp` copies a file or directory between here and a container, as `docker cp`
does: into an existing directory under its own name, else to that path. Directories
need `tar` in the image; copying in needs the agent.

```console
$ synodock cp ./nginx.conf web:/etc/nginx/conf.d/
$ synodock cp web:/var/log/nginx ./logs
```

### synodock-agent: faster exec

`synodock-agent` is a small static binary (about 55 KB) that runs the command in place of
the shell framing script when it's in the container at `/opt/synodock/agent`. It keeps
several records in flight instead of one, so output comes back several times faster
(on the NAS: `seq 100000` in 1.3 s instead of 2.4 s, 256 KB of random data in 1.1 s
instead of 2.7 s, both including about 1 s of login), and it needs nothing in the image
(no `sh`, `dd`, `od` or `awk`). It compresses output as the script does with gzip,
unless `--no-gzip` or `SYNODOCK_GZIP=0`. A container without it works as before.

synodock carries it (`internal/agentbin`, for amd64 and arm64) and sends it with each
exec, inside the command: about 75 KB, costing about 0.05 s. The script writes it to
`/tmp`, runs it, and it removes its own file as it starts. Where it can't (no `base64`,
no writable `/tmp`, `/tmp` mounted noexec, an arch it doesn't match), the script runs
the command as before. A mounted `/opt/synodock/agent` comes first, and needs nothing
written into the container; `SYNODOCK_AGENT=mount` uses only that, `SYNODOCK_AGENT=0`
neither. The NAS's arch comes from DSM's system info (its CPU vendor).

It's in `agent-rs/`: Rust, `no_std` over libc, static with musl, built in a
`rust:alpine` container. `agent-rs/embed.sh` rebuilds the embedded copies (a test fails
when they're older than the source). `GZIP=0` leaves compression out (about 34 KB; it
then never compresses, and synodock takes that):

```console
$ agent-rs/build.sh           # build/synodock-agent-rs-{amd64,arm64}
$ GZIP=0 agent-rs/build.sh    # build/synodock-agent-rs-nogzip-{amd64,arm64}
```

The Go version in `cmd/synodock-agent` (about 2 MB, same protocol) is the fallback:

```console
$ CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o synodock-agent ./cmd/synodock-agent
```

To mount it instead (nothing written into the container), put it in a NAS folder and
mount it read-only into the services you exec into, in their compose file:

```yaml
    volumes:
      - /volume1/docker/synodock/agent:/opt/synodock/agent:ro
```

`SYNODOCK_AGENT=0` makes synodock use the script even where the agent is. The protocol is
in `internal/wire`.

### serve: the docker CLI against the NAS

```console
$ synodock serve &
$ docker context create synology --docker host=unix://$HOME/.cache/synodock/docker.sock
$ docker --context synology ps
$ docker --context synology exec -it mycontainer sh
```

`serve` for a `[nas.NAME]` listens on `~/.cache/synodock/NAME.sock`, so each NAS
gets its own; `--docker-context` creates or updates a docker context for it
(`synology`, or `synology-NAME`; `--docker-context=other` names it).

The socket is mode 0600, and nothing listens on the network. Supported: `ps`,
`inspect`, `start`, `stop`, `restart`, `kill`, `rm`, `logs` (`-f` by polling),
`stats`, `top` (PID, %CPU, %MEM, RSS, STIME and CMD; no ps options), `images`,
`image inspect`, `rmi`, `load`, `pull` (Docker Hub), `network ls`, `volume ls`,
`events` (polled every 2 s), `exec` (`-i`, `-t`, `-e`, `-w`, `-d`), `cp` (both
ways, `-a`; through exec, so the container must be running and have `stat` and `tar`,
and copying in needs synodock-agent), `version`, `info`.
Everything else answers 501. TUIs like
[lazydocker](https://github.com/jesseduffield/lazydocker) work against it, its Stats
and Top tabs included (`DOCKER_HOST=unix://$HOME/.cache/synodock/docker.sock
lazydocker`).

`docker inspect` on a container returns its full config, environment secrets
included, as dockerd does.

### Started on demand

`synodock service install` hands the socket to launchd (macOS) or systemd (Linux),
which listens on it and starts `synodock serve` when something first connects; serve
exits again after 15 idle minutes (`idle_exit` in the profile changes it) and comes
back on the next connection. No terminal has to stay open, and nothing logs in to DSM until it's used.

```console
$ synodock --nas home service install   # logs in here first (a 2FA code if needed), then
                                        # installs, creates docker context synology-home,
                                        # and checks serve answers
$ docker --context synology-home ps     # starts serve
$ synodock --nas home service status
$ synodock --nas home service uninstall
```

- The service runs unattended, so it logs in with the device token: install logs in
  first, where a 2FA code can still be typed, and saves one. The password comes from
  the keychain or `password_command` (the service gets this shell's `PATH`, so tools
  like `op` are found).
- It has to be a NAS in `config.toml`, not one given by `-H` or `SYNODOCK_URL`: the
  service doesn't see this shell's environment.
- macOS: a LaunchAgent `com.github.ryantenney.synodock.NAME` in
  `~/Library/LaunchAgents`, logging to `~/Library/Logs/synodock-NAME.log`. No cgo:
  synodock calls `launch_activate_socket` directly.
- macOS keeps processes launchd starts off the local network until you allow them,
  and asks once. `service install` waits while you click Allow (or turn synodock on
  in System Settings > Privacy & Security > Local Network). The permission only
  reaches processes started after it, so a serve that was refused exits once its
  requests are done and the next connection starts one that has it. A NAS reached
  through a public address or a VPN isn't affected.
- Linux: `synodock-NAME.socket` and `.service` in `~/.config/systemd/user`, logging to
  the journal. User services stop at logout unless `loginctl enable-linger` is on.
- The service runs `synodock --nas NAME serve`, so the profile in `config.toml`
  (address, account, credentials, `idle_exit`) is read at each start: edit it, no
  reinstall. Run `service install` again only if the synodock binary moves, since the
  service names it by its path. (`service install --idle-exit` fixes the timeout in
  the service instead.)

## How it works

The Terminal tab's websocket, `wss://<nas>/docker/ws`, wants the DSM session as the
`id` cookie and a matching `Origin`. Messages are JSON arrays: one socket creates
and lists sessions in a container, another attaches to one and carries the bytes.
Each session is a real Docker exec, started when it's attached.

Three quirks shape the rest:

1. **The relay reorders output.** When several pty reads are in flight, they can
   arrive in any order (the Terminal tab paints them wrong too). Hence the framing
   with one record in flight.
2. **The command is cut at the first unquoted `=`.** `echo a=b c` runs `echo a`, so
   every argument is single-quoted.
3. **Overlapping web API calls wait in ~5 s steps.** Two concurrent container
   lookups take 5.1 s each instead of 0.1 s, so synodock sends one call at a time and
   caches briefly. `SYNODOCK_TRACE=1` logs every call's wait and duration.

`internal/terminal/session.go` has the protocol in full; `docs/roadmap.md` has the plan
for covering the rest of Container Manager (projects, images, networks, registries) on
the command line, and what's missing compared with `docker exec`.

## Development

```console
$ go test ./...                                  # execs run under dash on a local pty
$ SYNODOCK_TEST_IMAGE=alpine go test ./internal/terminal/   # or in a throwaway container
```

The exec tests stand in for Container Manager's Terminal websocket and run the real
framing scripts; the serve test drives the stock `docker` CLI against a fake DSM.

## License

MIT

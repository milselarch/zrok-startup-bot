# zrok startup bot

A Telegram bot that owns a set of [zrok](https://zrok.io) shares and lets you
view, start, stop, restart them via chat commands.

Shares are created in-process directly through the zrok Go SDK,
so the bot is a single long-running process that holds the share
listeners open and proxies traffic to local targets configured.

Adding or removing shares from Telegram is explicitly not supported - 
too dangerous to expose out on telegram, even with a chat whitelist (so the
config file is the only source of truth for target shares state)

---

## Requirements

| requirement | purpose |
| --- | --- |
| Go **1.26+** (dev only)| the module declares `go 1.26` |
| A **zrok v2 environment** that is already enabled | `environment.LoadRoot()` + `root.IsEnabled()` is checked before anything starts |
| `zrok2` on `PATH` | only needed for `access-private` (it shells out to `zrok2 access private`) |
| A Telegram bot token | from [@BotFather](https://t.me/BotFather) |
| Your Telegram **user ID** | goes into `chat_whitelist`, otherwise the bot ignores you |

Enroll the environment once, if you haven't:

```bash 
zrok2 enable <YOUR_ENABLE_TOKEN> 
zrok2 status # should say enabled```
```

bash
1. build (or use go run . instead of ./zrok-startup-bot below)
   `go build -o zrok-startup-bot .`
2. create config.yml interactively
   `./zrok-startup-bot init`
3. edit `config.yml` and add at least one share request (see below)
4. run the bot - `./zrok-startup-bot run`

`run` must be started **from the directory that contains `config.yml`** — the
path is the hardcoded relative `config.yml`, there is no `--config` flag.

If `config.yml` is missing, `run` silently writes a default one (empty share
list, empty whitelist) and then starts with nothing to manage.

### ⚠️ Existing shares are deleted on startup

Every `run` begins by calling `DeleteAllShares` against the zrok environment:
**all shares registered on that environment are wiped** before the configured
ones are recreated. That is intentional (stale shares from a crashed run would
otherwise accumulate and eventually breech the share limit), but it also means 
that you probably don't want 
to have other manually-managed zrok shares running in the same environment.

---

## Minimum working `config.yml`

`init` produces a config with no shares. Fill it in by hand:

```yaml
yaml version: 0.1.0 
telegram_bot_secret: "123456789:AAE...your-botfather-token"
chat_whitelist:
  123456789 # your Telegram user id 
share_requests:
  - unique_name: ssh-box 
    backend_mode: tcpTunnel 
    share_mode: private 
    target: localhost:22 
    enabled: true
  - unique_name: webthing
    backend_mode: proxy 
    share_mode: public 
    target: http://localhost:8080 
    enabled: true
  ```

### Field reference

| Field | Notes |
| --- | --- |
| `version` | informational, written as the current version |
| `telegram_bot_secret` | required; bot token from @BotFather |
| `chat_whitelist` | list of Telegram user IDs allowed to issue commands. Empty list = the bot answers nobody |
| `share_requests[].unique_name` | share name; also the argument to `/start`, `/stop`, `/restart`. Must be unique and non-empty |
| `share_requests[].backend_mode` | validated enum: `proxy`, `web`, `tcpTunnel`, `udpTunnel`, `drive`, `caddy`, `socks` |
| `share_requests[].share_mode` | validated enum: `public`, `private` |
| `share_requests[].target` | shape-checked per backend mode (see below) |
| `share_requests[].enabled` | **currently informational** — startup starts every configured share, and the value is only displayed in `/list`. Comment a share out to disable it |
| `share_token_encryption_key` | optional; key used to encrypt tokens shown in chat |
| `disable_share_token_encryption` | optional; defaults to encryption on |

Config is validated at load time and the process panics on a bad entry (invalid
enum, malformed target, empty `unique_name`), so a bad edit fails loudly and
immediately rather than at share-creation time.

Target validation rules:

| Mode | Target must look like |
| --- | --- |
| `tcpTunnel`, `udpTunnel` | `host:port` with a valid port (e.g. `localhost:22`) |
| `proxy`, `web` | `http://` or `https://` URL (e.g. `http://localhost:8080`) |
| `drive` | an existing local directory |
| `caddy` | an existing local file, or an http(s) URL |
| `socks` | unused |

---

## Bot commands

| Command | What it does |
| --- | --- |
| `/help` | list registered commands |
| `/list` | Markdown status block per share: state, run attempt, token, target |
| `/start <share_name>` | start a configured share |
| `/stop <share_name>` | stop a running share |
| `/restart <share_name>` | stop then start it |
| `/chat_details` | prints your chat ID (handy for filling `chat_whitelist`) |
| `/echo <text>` | sanity check that the bot is alive |

Command handling checks `update.Message.From.ID` against `chat_whitelist`, so
**DM the bot from a whitelisted account**. Group chats won't work: a chat ID is
not a user ID. If your whitelist isn't right yet, the bot replies
`Unauthorized bot user.` and logs nothing else — that reply is the signal that
the token and network path are fine and only the whitelist is wrong.

Status/message broadcasts, on the other hand, are sent to every entry in
`chat_whitelist` as a plain chat ID.

---

## Sharing a private share token

Private share tokens are the sensitive bit, so the token is encrypted for
display when a key is available (defaults to `telegram_bot_secret`, so a blob is
only decryptable on a host that can read that same `config.yml`).

The intended workflow is:

1. `/list` shows an `Encrypted Share Token: <blob>`.
2. Recipient pastes the blob into a terminal on a trusted host.
3. `zrok-startup-bot <subcommand>` decrypts it and, for `access-private`, execs
   `zrok2 access private <TOKEN>` in the foreground so you get an access
   session locally.

> **Status:** the `encrypt`, `decrypt` and `access-private` helpers are wired up
> in `cli.go` but their flag parsing is still being finished — treat them as
> experimental. `run` and `init` are the paths that work end to end today.
> The helper subcommands are the *only* accepted first argument; passing
> `-encrypt <token>` as a bare flag is rejected as an unknown subcommand.

---

bash go generate ./... # regenerates zrok_validators/enums_valid.go``` 

CI fails if `go generate ./...` produces a diff, so regenerate and commit.

### Static mutex-deadlock check

The concurrency in `share_routine_state.go` is checked by a small analyzer:

```bash 
go test ./tools/lockcheck/ 
go run ./tools/lockcheck/cmd/lockcheck ./...
```

## Troubleshooting

| Symptom | Cause / fix |
| --- | --- |
| `zrok environment is not enabled;` (fatal) | run `zrok2 enable <token>` for the user running the bot |
| `Failed to load root environment` | no zrok environment for this user; `zrok2 enable` first |
| `Unauthorized bot user.` for every command | your Telegram **user** ID isn't in `chat_whitelist`; get it from `/chat_details` |
| `authorized on account` but no `Bot started…` message | `chat_whitelist` is empty, so the broadcast has no recipients |
| panic about `invalid backend_mode` / `invalid share_mode` | values are case-sensitive (`tcpTunnel`, `proxy`, …) |
| panic about `invalid target` | see the target rules table above |
| `share with name [x] not found` | typo, or that share isn't in `share_requests` |
| `share [x] is currently busy (…)` | a start/stop/restart is already in flight; wait then retry again |
| bot exits immediately with `Unknown subcommand` (exit 2) | first argument must be `run` or `init` |
| `config.yml does not exist` in logs | ran from the wrong directory; cli auto-created an empty config there |

---

## License

See [LICENSE](LICENSE).

## TODO:
1. option to disable share cleanup on startup
2. graceful exit + do auto cleanup on graceful exit

## DONE:
1. command to start share
2. command to stop share
3. command to list shares
4. command to get chat ID (`chat_details`)
5. command to list shares
6. only reply to whitelisted chat IDs
7. command to restart share
8. test that HTTP traffic works
9. encrypted share token sharing
10. build CLI to connect with encrypted tokens

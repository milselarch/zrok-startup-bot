# zrok startup bot

A Telegram bot that owns a set of [zrok](https://zrok.io) shares and lets you
view, start, stop, restart them via chat commands.

Shares are created in-process directly through the zrok Go SDK,
so the bot is a single long-running process that holds the share
listeners open and proxies traffic to local targets configured.

Adding or removing shares from Telegram is explicitly not supported - 
I consider it too dangerous to expose out on telegram, 
even when using a chat whitelist.

---

## Requirements

| requirement | purpose |
| --- | --- |
| Go **1.26+** (dev only)| the module declares `go 1.26` |
| A **zrok v2 environment** that is already enabled | `environment.LoadRoot()` + `root.IsEnabled()` is checked before anything starts |
| `zrok2` on `PATH` | only needed for `access-private` (it shells out to `zrok2 access private`) |
| A Telegram bot token | from [@BotFather](https://t.me/BotFather) |
| Your Telegram **user ID** | goes into `chat_whitelist`, otherwise the bot ignores you |

A zrok2 environment needs to be initialized, if it hasn't already been done so:  

```bash 
zrok2 enable <YOUR_ENABLE_TOKEN> 
zrok2 status # should say enabled```
```

### Quickstart

1. build executable (or use `go run .` instead of `./zrok-startup-bot` below)
   `go build -o zrok-startup-bot .`
2. create the config interactively
   `./zrok-startup-bot init`
   (started with `go run .` it writes `./.config.yml`, otherwise the per-user
   config dir; use `--output PATH` to choose)
3. edit the config and add at least one share request
   (see the `minimal working config.yml` section below)
4. run the bot - `./zrok-startup-bot run`

### Which config file is used

Every subcommand that reads the config (`run`, `access-private`, `encrypt`,
`decrypt`) accepts the same two flags:

```bash
./zrok-startup-bot run --config /etc/zrok-startup-bot/config.yml
./zrok-startup-bot encrypt --config other.yml <SHARE_TOKEN>
./zrok-startup-bot decrypt --no-config <ENCRYPTED_SHARE_TOKEN>  # never loads a config
```

`run` (the bot) looks for its config file in this order, first hit wins:

| # | source | notes |
| --- | --- | --- |
| 1 | `--config PATH` / `--no-config` | `--no-config` turns config loading off; the two are mutually exclusive |
| 2 | `$ZROK_STARTUP_BOT_CONFIG` | an explicit path; **set but missing is an error** |
| 3 | `./.config.yml` | only when the binary was started with `go run .` (see below) |
| 4 | `/etc/zrok-startup-bot/config.yml` | system-wide install |
| 5 | `os.UserConfigDir()/zrok-startup-bot/config.yml` | on Linux `$XDG_CONFIG_HOME` or `~/.config` |
| 6 | `config.yml` next to the executable | self-contained install |

Every other command that reads the config (`access-private`, `encrypt`,
`decrypt`) uses the same order **without step 4**: the helper subcommands never
pick up the system-wide `/etc/zrok-startup-bot/config.yml`.

Nothing is created implicitly. If no config file is found the command exits
non-zero and names every path it probed, e.g.

```
error: no config file found for `run`, probed:
  /home/me/proj/.config.yml
  /etc/zrok-startup-bot/config.yml
  /home/me/.config/zrok-startup-bot/config.yml
  /usr/local/bin/config.yml
create one with `zrok-startup-bot init`, or point at one with --config PATH
```

`./.config.yml` is only part of the search when the executable was produced by
`go run .`, which is detected from the temporary build directory Go runs it from
(`<TMPDIR>/go-build<n>/b<nnn>/exe/<binary>`). A binary from `go build` — or from
a tagged module version — never picks up a stray `.config.yml` from whatever
directory it is started in; keep using `--config PATH` or
`$ZROK_STARTUP_BOT_CONFIG` for those.

Config flags are normal Go flags, so they must come **before** positional
arguments (`encrypt --config alt.yml <TOKEN>`, not `encrypt <TOKEN> --config ...`).

`init` writes to the config file the search resolves to (so `init --force`
updates the config `run` would load); when nothing is found yet it defaults to
`./.config.yml` under `go run .` and to
`<user config dir>/zrok-startup-bot/config.yml` otherwise. `--output PATH` or its
alias `--config PATH` picks a different path, and missing parent directories are
created.

The selected config file is reported on stderr, e.g.
`Config: /home/me/proj/.config.yml (from ./.config.yml (go run))`,
and `run` logs it as well.

#### Example chatbot output:

~~~
zrok_startup_bot: 
Bot started with 3 share configs.

You: /list

zrok_startup_bot:
  Share 'ssh-localhost':
  [attempt=1] routine started

You: /list

zrok_startup_bot:
  Currently managing 3 shares:

  Share ollama
  [Run Attempt: 1]
  State: STARTING
  Share Token: 4kq9xr73mplv
  Target: 127.0.0.1:11434
  Run On Start: true

  Share webserver
  [Run Attempt: 1]
  State: STARTING
  Share Token: vp1a3s6jrt0k
  Target: http://127.0.0.1:6006
  Run On Start: true
~~~

After which you can run `zrok2 access private vp1a3s6jrt0k` 
(following the share token printed in the example) 
to open a port on your client machine to access your webserver.

<img width="431" height="487" alt="screenshot of telegram message detailing zrok shares that are running" src="https://raw.githubusercontent.com/milselarch/zrok-startup-bot/a3dc7f106f5e3a5105e2829d13ceb929f59c332c/screenshots/zrok-shares-ss.png" />

*Another example chatbot output screenshot (if share token encryption is enabled)*

### ⚠️ warning: existing shares (for current env) are deleted on startup

Every `run` begins by calling `DeleteAllShares` against the zrok environment:
**all shares registered on that environment are wiped** before the configured
ones are recreated. That is intentional (stale shares from a crashed run would
otherwise accumulate and eventually breech zrok's share limit), but doing this 
also means that you probably don't want 
to have other manually-managed zrok shares running in the same environment.

---

## minimal working `config.yml`

The `init` subcommand produces a config with no shares, 
and details like configs for specific share requests 
can be filled up by hand afterward like as follows: 

```yaml
version: 0.1.0 
telegram_bot_secret: "123456789:AAE...your-botfather-token"
chat_whitelist:
  - 123456789 # your Telegram user id 
share_requests:
  - unique_name: ssh-box 
    backend_mode: tcpTunnel 
    share_mode: private 
    target: localhost:22 
    run_on_start: true
  - unique_name: webthing
    backend_mode: proxy 
    share_mode: public 
    target: http://localhost:8080 
    run_on_start: true
```

To enable share token encryption 
(i.e. the bot will send out encrypted share tokens in messages  
rather than their plaintext values like in the above example)
, the `enable_share_token_encryption` field 
can be set, and encrypted share tokens can be decrypted and 
used to access the corresponding private share via 
`zrok-startup-bot access-private <ENCRYPTED_SHARE_TOKEN>`

### Field reference

| Field | Notes |
| --- | --- |
| `version` | current zrok startup bot version|
| `telegram_bot_secret` | required; bot token from @BotFather |
| `chat_whitelist` | list of Telegram user IDs allowed to issue commands|
| `share_requests[].unique_name` | share name; also the argument to `/start`, `/stop`, `/restart`. Must be unique and non-empty |
| `share_requests[].backend_mode` | only `web`, `tcpTunnel`, `udpTunnel` have been tested this far,| 
| `share_requests[].share_mode` | `public`, `private` |
| `share_requests[].target` | endpoint to route traffic to|
| `share_requests[].run_on_start` | optional, defaults to `true`; when `false` the share is registered but not started on bot startup (start it on demand with `/start <unique_name>`) |
| `share_token_encryption_key` | optional; key used to encrypt tokens shown in chat <br/> if not specified the `telegram_bot_secret` is used instead |
| `enable_share_token_encryption` | optional; default is for encryption to be disabled |

Config is validated at load time and the program will quit given an invalid entry 
(e.g. invalid enum, malformed target, empty `unique_name`).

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
| `/list` | info and status of current shares: state, run attempt, share token, target |
| `/start <share_name>` | start a configured share |
| `/stop <share_name>` | stop a running share |
| `/restart <share_name>` | stop then start a share |
| `/chat_details` | prints your chat ID (handy for filling `chat_whitelist`) |
| `/echo <text>` | sanity check that the bot is alive |

Command handling checks `update.Message.From.ID` against `chat_whitelist`, so
**DM the bot from a whitelisted account**. messages from 
unauthorized chat IDs will receive a `Unauthorized bot user.` reply 
from the bot. Status/message broadcasts are sent to every entry in
`chat_whitelist`

---

## Enable encryption for a private share token

Adding a `enable_share_token_encryption` field to 
the config such as in: 

```yaml
version: 0.1.0
telegram_bot_secret: "123456789:AAE...your-botfather-token"
enable_share_token_encryption: true
chat_whitelist:
   123456789 # your Telegram user id
```

will tell the telegram bot to encrypt private share access tokens 
when sending them out in a message.  

If share token encryption is enabled, the encryption key 
defaults to `telegram_bot_secret`, but a separate share token encryption 
key can be provided via `share_token_encryption_key` in 
`config.yml` instead.

Do note that setting `share_token_encryption_key` without setting 
`enable_share_token_encryption` will enable encryption of private 
share tokens by default as well.

The intended workflow is:

1. `/list` shows an `Encrypted Share Token: <blob>`.
2. Recipient pastes the encrypted share token into a terminal on a trusted host.
3. `zrok-startup-bot <subcommand>` decrypts it and, for `access-private`, execs
   `zrok2 access private <TOKEN>` in the foreground so you get an access
   session locally.

Additional arguments given to the `access-private` subcommand will be forwarded to the underlying `zrok2 access private <TOKEN>` command as well, so you can run
`zrok-startup-bot access-private <ENCRYPTED_SHARE_TOKEN> --bind "127.0.0.1:9001"`
for example to access the share belonging to `<ENCRYPTED_SHARE_TOKEN>` via port 
9001 on your client machine.

To create an explicit `share_token_encryption_key` for `config.yml`:

```bash
zrok-startup-bot gen-share-key
```

The generated key is printed to stdout; paste it into the
`share_token_encryption_key` field. Keys generated on different hosts are
incompatible with each other (and with blobs encrypted under
`telegram_bot_secret`), so keep the key together with the config it belongs
to.

---

### code generation

```bash
go generate ./... # regenerates zrok_validators/enums_valid.go
```

CI fails if `go generate ./...` produces a diff, so regenerate and commit.

### static mutex-deadlock check

The concurrency in `share_routine_state.go` is checked by a small analyzer:

```bash 
go test ./tools/lockcheck/ 
go run ./tools/lockcheck/cmd/lockcheck ./...
```

---

## License

See [LICENSE](LICENSE).

## TODO:
1. option to disable share cleanup on startup
2. graceful exit + do auto cleanup on graceful exit
3. test that the init command works

## DONE:
1. command to start share
2. command to stop share
3. command to list shares
4. `run_on_start` flag: shares with `run_on_start: false` are registered but not started on boot (start them with `/start <name>`)
5. `gen-share-key` cli helper for generating an explicit share token encryption key
6. command to get chat ID (`chat_details`)
7. command to list shares
8. only reply to whitelisted chat IDs
9. command to restart share
10. test that HTTP traffic works
11. encrypted share token sharing
12. build CLI to connect with encrypted tokens
13. `--config` / `--no-config` flags plus `$ZROK_STARTUP_BOT_CONFIG`,
    `go run`-only `./.config.yml`, `/etc` (bot only), user config dir and
    exe-relative config file lookup; nothing is created implicitly and a failed
    lookup lists every probed path

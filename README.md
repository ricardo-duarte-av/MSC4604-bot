# MSC4604-bot

A Matrix bot that sends messages with [MSC4604](https://github.com/beeper/matrix-spec-proposals/blob/buttons-in-messages/proposals/4604-buttons-in-messages.md) buttons on demand. It's meant for testing client implementations. Built with [mautrix-go](https://github.com/mautrix/go) v0.34.

The bot obeys text commands with a `!` or `/` sigil (configurable). It also obeys [MSC4391](https://github.com/Gnuxie/matrix-doc/blob/gnuxie/simplified-in-room-bot-commands/proposals/4391-simplified-in-room-bot-commands.md) structured commands, which arrive as `org.matrix.msc4391.command` on `m.room.message` or as hidden `org.matrix.msc4391.command_invocation` events. On startup it publishes an `org.matrix.msc4391.command_description` state event for every command, so supporting clients can autocomplete them. This needs permission to send state events in the room; without it the bot logs a warning and keeps going.

## Commands

| Command | What it sends |
|---|---|
| `!help` | Command list |
| `!demo` | Every demo below |
| `!styles` | Unset, `primary`, `secondary`, `success`, `warning`, `danger` and an unknown style |
| `!actions` | `link` (external and matrix.to), `copy`, `command`, `command` with parameters, `command` with `hide_invocation`, no action |
| `!icons` | Label only, emoji only, emoji + label, multi-emoji / non-emoji edge cases, an over-long label, and `mxc://` image icons: square, non-square with `info` dimensions, without `info`, and image with emoji fallback |
| `!rows` | `row` layout (1 / 3 / 2 buttons) |
| `!targeted` | `target_users`: one message only you can click, one only the bot can click |
| `!disabled` | Styled buttons with no `action` |
| `!thread` | Buttons inside a thread. Invocations must carry `m.thread`, and the bot answers in the thread. |
| `!params` | `command` buttons using every MSC4391 schema: each primitive type, array, union, string/int/bool literals with labels, optional parameters, `static_default_value`, plus params with `hide_invocation` |
| `!hide [on\|off\|default]` | Not a demo: overrides `hide_invocation` on all command buttons (see below) |
| `!counter` | Hidden-invocation buttons that edit the message (`m.replace`) to update the count. "Lock" edits all buttons to disabled. |

### Testing with `hide_invocation` on and off

`!hide on` forces `hide_invocation: true` on every command button the bot sends from then on, including buttons in counter edits. Clicks should then arrive as hidden `org.matrix.msc4391.command_invocation` events. `!hide off` forces `false`, so clicks should arrive as visible `m.room.message` events. `!hide default` returns to each demo's own mix, and `!hide` with no argument toggles between on and off.

The setting also updates the bot's published command descriptions. It doesn't change buttons that were already sent, and it resets to `default` when the bot restarts. Each affected message says which mode was forced.

The command buttons call these targets. Each one replies with exactly what the client sent: invocation kind, arguments, `m.button_press`, and thread.

`!ping`, `!meow [count]`, `!echo [text]`, `!secret`

Events use the unstable keys `com.beeper.msc4604.buttons` and `com.beeper.msc4604.button_press`. Each button message also lists its buttons in `body`/`formatted_body` as a fallback for clients without MSC4604 support.

## Running

```sh
cp sample.config.yaml config.yaml   # fill in server_url, room_id, user, pass
docker compose up -d
```

Invite the bot account to the room first, unless the room is public. The bot only listens in the configured room and ignores messages sent before it started. The login (access token and device ID) is stored in the data volume, so restarts don't create new devices.

Without Docker (needs Go 1.27+):

```sh
go run . -config config.yaml
```

Encrypted rooms are not supported. Use an unencrypted room.

## CI

`.github/workflows/docker.yml` runs `go vet` and `go test` on every push. It then builds a `linux/amd64` + `linux/arm64` image and pushes it to `ghcr.io/<owner>/msc4604-bot`, tagged with the branch, the commit SHA, and `latest` on the default branch.

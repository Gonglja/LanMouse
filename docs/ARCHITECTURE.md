# Architecture

```
cmd/lan-mouse-core     CLI server/client process
cmd/lan-mouse-daemon   supervisor + daemon IPC
cmd/lan-mouse-gui      native MyGO desktop management UI
cmd/lan-mouse          status / companion CLI
        |
        v
app/                role startup, TLS identity, IPC wiring
        |
        +--> internal/server    primary protocol state machine, edge routing
        +--> internal/client    secondary protocol state machine, input synthesis
        +--> internal/protocol  framing, messages, clipboard chunking
        +--> internal/filetransfer streaming DFS drag-and-drop file transfer
        +--> internal/transport TCP/QUIC listeners and dialers (net.Conn streams)
        +--> internal/config    YAML settings, paths, settings manager
        +--> internal/input     platform keyboard/mouse/clipboard backends
        +--> internal/secure    TLS identities and SHA-256 fingerprint pinning
        +--> internal/ipc       newline-delimited local control channel
        +--> internal/hotkey    input-filter rule syntax
        +--> internal/layout     screen routing helpers
serverconfig/               YAML server links/options/hotkeys config
```

## Threading model

- One goroutine per accepted server connection.
- One goroutine per client reconnect loop.
- Input events are delivered through bounded channels to prevent blocking the
  OS hook thread.
- Clipboard transfers use per-connection write locks; a lock is not held while
  reading the local clipboard. Clipboard data is limited to text, HTML and
  bitmap; files are never read from or written to the system clipboard.
- File transfers use DFTR messages with per-packet write locks and stream from
  disk; received files stay in per-peer receive directories for the inbox.
- IPC connections are independent goroutines.

## Wire format

Every protocol message is wrapped in a 4-byte big-endian length; payload begins
with a 4-byte message code. Integers are big-endian, strings are u32-length +
bytes, and lists are u32 count + values. Clipboard chunks carry an extra
7-byte metadata layout (id, sequence, mark, payload) and are themselves wrapped
in DCLP strings.

## Extension points

- `input.Backend` for new OS input APIs.
- `serverconfig.Config` for additional action types.
- `ipc.Server` handlers for additional GUI/core commands.
- `secure.PeerPolicy` for user-confirmed fingerprints.

## Desktop UI boundary

The management UI opens on a role chooser (server or client). Server and
client views are separate: each role only renders its own pages and settings.
The UI in `internal/gui` is built with `github.com/egoist/mygo`
(`mygo.Window`, `ui` widgets and signals, tray, notifications, dialogs, and
global shortcuts). It talks to the core through the same `config`, `app`, and
`ipc` packages as the CLI tools, so the protocol and server/client core remain
usable without the GUI.

## Android client

`mobile/` 通过 `gomobile bind` 暴露 `Session`/`Bridge`/`StatusListener`
给 `android/` Kotlin 工程。Kotlin 的 `MouseAccessibilityService` 实现
`Bridge` 的触摸、文本与剪贴板回调；`internal/client` 与协议代码保持不变。

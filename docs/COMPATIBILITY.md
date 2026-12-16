# Protocol Compatibility

## Protocol

| Feature | Status |
| --- | --- |
| 4-byte packet framing / 4 MiB cap | Implemented |
| Hello / hello-back negotiation | Implemented |
| Protocol 1.0–1.8 message variants | Implemented |
| Keep-alive and no-op | Implemented |
| Absolute/relative mouse, wheel | Implemented |
| Modifier masks and key IDs | Implemented |
| Clipboard marshalling | Implemented |
| Clipboard chunking (512 KiB, 7-byte metadata) | Implemented |
| Clipboard option size in KB | Implemented |
| In-memory clipboard limit (default 100 MB, enforced) | Implemented |
| Windows large Unicode clipboard text | Implemented |
| Direct file transfer extension (`FCLP`/`FLMT`/`CFTR`/`DFTR`, drag-and-drop, streaming) | Implemented |
| Query/info (QINF/DINF/CIAK) | Implemented |
| Screen enter/leave (CINN/COUT) | Implemented |
| Options (DSOP/CROP) and packed option IDs | Implemented |
| Language sync (LSYN, v1.8) | Implemented |
| Secure input notification (SECN) | Parsed |
| Error replies (EICV/EBSY/EUNK/EBAD) | Implemented |
| TLS 1.2+, peer certificates, SHA-256 pinning | Implemented |
| Fingerprint database v2 format | Implemented |

## Configuration

Configuration files are YAML and are not compatible with the legacy INI or
`.conf` formats.

- `settings.yaml` stores `core`, `client`, `server`, `security` and `log`
  sections, a `computers` list, a `layout.cells` grid, and a `hotkeys` list.
- `server.yaml` stores `computers`, `aliases`, `links`, `options`,
  `globalOptions` and `hotkeys`.
- Search order: portable settings, user settings, system settings.
- Windows settings path: `%APPDATA%\LanMouse\settings.yaml`.
- Unix user path: `$XDG_CONFIG_HOME/LanMouse/settings.yaml` or
  `~/.config/LanMouse/settings.yaml`.
- Generated files (server config, TLS identity, logs) live next to the active
  settings file on every platform, so no administrator rights are required.
- Overlapping source intervals on the same edge are rejected.

## Local IPC

The IPC transport is newline-delimited text with `key=value` fields.
Core supports `hello`, `noop`, `stop`, plus status/client inspection.
Daemon supports `logLevel`, `configFile`, `start`, `stop`, `logPath`,
and `clearSettings`.

## Deliberate scope

This project implements the interoperable networking, layout, settings, IPC,
TLS and GUI surfaces in Go. It does not implement OS-specific
accessibility/portal integrations or platform key-layout providers.
Drag-and-drop file transfer is implemented as a lan-mouse extension between
desktop peers and is independent of the system clipboard (which only carries
text, HTML and bitmap data). Native input injection and capture is complete for Windows; the
optional `LanMouseInput` service (installed with
`lan-mouse-core service install`) runs a LocalSystem helper in the active
console session so injection follows the input desktop onto the Winlogon secure
desktop for lock-screen passwords and UAC prompts. The Linux backend captures raw events through
`xinput test-xi2` and injects/clips through `xdotool` + `xclip`/`wl-*`; the
macOS backend uses Quartz via the system `python3` PyObjC bridge plus
`pbpaste`/`pbcopy`. Both require those helper tools at runtime and do not
implement OS-level input grabbing, so local hardware input is not blocked
while a remote peer is active.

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
| Query/info (QINF/DINF/CIAK) | Implemented |
| Screen enter/leave (CINN/COUT) | Implemented |
| Options (DSOP/CROP) and packed option IDs | Implemented |
| Language sync (LSYN, v1.8) | Implemented |
| Secure input notification (SECN) | Parsed |
| Error replies (EICV/EBSY/EUNK/EBAD) | Implemented |
| TLS 1.2+, peer certificates, SHA-256 pinning | Implemented |
| Fingerprint database v2 format | Implemented |

## Configuration

- INI keys use `section/option` names.
- Search order: portable settings, user settings, system settings.
- Windows settings path: `%APPDATA%\LanMouse\lan-mouse.conf`.
- Generated files (server config, TLS identity, logs) live next to the active
  settings file on every platform, so no administrator rights are required.
- Unix user path: `$XDG_CONFIG_HOME/LanMouse/lan-mouse.conf` or
  `~/.config/LanMouse/lan-mouse.conf`.
- Server links use `section: links`, host blocks, and
  `side(start,end) = target(start,end)` intervals in percent.
- Overlapping source intervals on the same edge are rejected.

## Local IPC

The IPC transport is newline-delimited text with `key=value` fields.
Core supports `hello`, `noop`, `stop`, plus status/client inspection.
Daemon supports `logLevel`, `configFile`, `start`, `stop`, `logPath`,
and `clearSettings`.

## Deliberate scope

This project implements the interoperable networking, layout, settings, IPC,
TLS and GUI surfaces in Go. It does not implement OS-specific
accessibility/portal integrations, Windows service-account desktop switching,
drag-and-drop file transfer, or platform key-layout providers. Native input injection and capture
is complete for Windows. The Linux backend captures raw events through
`xinput test-xi2` and injects/clips through `xdotool` + `xclip`/`wl-*`; the
macOS backend uses Quartz via the system `python3` PyObjC bridge plus
`pbpaste`/`pbcopy`. Both require those helper tools at runtime and do not
implement OS-level input grabbing, so local hardware input is not blocked
while a remote peer is active.

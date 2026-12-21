# Changelog

## 0.1.0

The first version of this fork. It is based on Fingertip 0.0.3 and the later changes on its `main` branch.

- Builds with current Go, and uses a current hnsd.
- Shows the real sync progress, and starts in seconds after the first sync.
- A mistyped name no longer makes other names fail with "no such host".
- Renews its certificate before it expires.
- Tries a site's other addresses when one sends the wrong certificate.
- Doesn't leave hnsd running after a quick Stop.
- Updated list of ICANN domains.
- The Mac app runs on Apple silicon without Homebrew.
- The Windows app works for users whose name has letters that aren't in the system's character set, and its installer doesn't need admin rights.
- New app ID, `io.github.acosmrkas.fingertip`. "Open at login" carries over from the original app.

Known problems:

- macOS blocks the app the first time you open it, because it isn't signed with an Apple Developer ID. The [README](README.md#macos) explains how to open it.
- Safari can't load Handshake sites over HTTPS.
- If the app is killed instead of quit from its menu, hnsd keeps running.
- The Windows installer isn't signed either, so Windows may warn about it. The [README](README.md#windows) explains how to continue.

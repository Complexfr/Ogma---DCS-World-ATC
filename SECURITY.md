# Security

## Report a flaw

Do not describe it in a public issue. Use
[Report a vulnerability](https://github.com/Complexfr/Ogma---DCS-World-ATC/security/advisories/new): only the
maintainers can read it. If this page is not available, open an issue that only says you have a
security problem to report, without any detail, and a maintainer will contact you.

Say which version of Ogma you use, what an attacker can do and how to reproduce it.

## Supported versions

Only the latest version gets fixes. Ogma offers it by itself, and installs nothing without a click.

## What matters most here

- **Updates**: anything that could make Ogma install a program other than the published one.
- **Network**: the messages received from other players through SRS, and the phone page (port 47813, off by default).
- **Local ports**: 47810 (window), 47811 and 47812 (DCS) must only answer this PC.
- **Privacy**: the sound of the microphone never leaves the PC through Ogma, except by SRS in Shared mode, and a
  report must not contain personal data. The AI help, off by default, sends the text of a message that ATC is
  not sure it understood to the service the player chose: nothing else of the player, and never the key to another address.
- **The key of that service**: encrypted by Windows for the account of the player, never in `config.json`, in the
  log, in a report or in what the window receives.
- **The bridge** (`/api/bridge`, off by default) only answers this PC, and no web page.

Ogma does not protect against a program already running on the same PC.

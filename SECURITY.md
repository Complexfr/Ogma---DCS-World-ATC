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
- **Privacy**: the microphone never leaves the PC, and a report must not contain personal data.

Ogma does not protect against a program already running on the same PC.

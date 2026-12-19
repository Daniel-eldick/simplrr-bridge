# Security policy

Simplrr Bridge runs on a restaurant's Windows PC and sends print jobs to local printers, so we take reports seriously.

## Reporting a vulnerability

Please **do not open a public issue**. Use GitHub's private reporting instead: **Security → Report a vulnerability** on this repository. We aim to acknowledge within 3 working days.

## What the Bridge trusts

- It listens on `127.0.0.1:17777` only, never on the network.
- It accepts requests only from the origins compiled into the build (`https://simplrr.app` for a release build) and only with a valid device token from a one-time, tray-initiated 6-digit pairing. It stores only the token's SHA-256.
- It never renders or changes a receipt: it passes bytes to the Windows spooler.

The full contract is in [PROTOCOL.md](PROTOCOL.md). A report that breaks any of the checks listed there is in scope.

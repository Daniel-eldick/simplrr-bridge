# Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/).

- **What is signed**: the release build `SimplrrBridge.exe`, built by this repository's GitHub Actions workflow from a tagged commit. Nothing built elsewhere is signed.
- **Who approves**: every signing request is approved by the maintainer, [Daniel El Deek](https://github.com/Daniel-eldick).
- **Accounts**: every maintainer uses multi-factor authentication on GitHub and SignPath.
- **Privacy**: this program does not send any information to networked systems unless the user, or the Simplrr web app they are signed in to, asks it to. It serves only the local machine (`127.0.0.1`) and keeps a local job log without receipt contents.

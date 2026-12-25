# Contributing to Aelion Cloud

See [`docs/CONTRIBUTING.md`](./docs/CONTRIBUTING.md) for the full contribution guide, setup instructions, CI gates, and codegen workflow, and [`docs/COMMIT_MESSAGE_FORMAT.md`](./docs/COMMIT_MESSAGE_FORMAT.md) for commit message conventions.

## Commit Signing

All commits must be signed (GPG or SSH):

```bash
# GPG signing
git config --global commit.gpgsign true
git config --global user.signingkey <YOUR_GPG_KEY_ID>

# Or SSH signing (Git 2.34+)
git config --global gpg.format ssh
git config --global user.signingkey ~/.ssh/id_ed25519.pub
git config --global commit.gpgsign true
```

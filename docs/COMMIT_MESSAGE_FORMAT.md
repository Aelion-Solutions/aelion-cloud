# Commit Message Format

All commits and pull request titles follow **Conventional Commits** and are validated automatically in CI by `.commitlintrc.cjs` and `.github/workflows/commit-lint.yml`. Every commit must also be **GPG-signed**.

## Format

```text
type(scope): short imperative summary

Optional body explaining why the change was made when not obvious from the diff.

Optional footer (e.g. Closes #123)
```

Scope is optional:

```text
type: short imperative summary
```

### Enforced Rules

- **Type:** lowercase and required.
- **Subject:** starts with a lowercase letter, uses imperative mood (`add`, `fix`, `update`, `remove`), and has **no trailing period**.
- **Header length:** maximum **100 characters** (aim for <= 72 characters).

## Allowed Types

Core types accepted for both **commits** and **PR titles**:

| Type | Use for |
| --- | --- |
| `feat` | New user-facing or API capability |
| `fix` | Bug fix |
| `docs` | Documentation-only changes |
| `style` | Formatting or whitespace changes with no logic change |
| `db` | Database schema, `spec/models/`, or goose migration changes |
| `refactor` | Structural code changes without behavior changes |
| `perf` | Performance improvements |
| `test` | Adding or updating tests |
| `build` | Build system, toolchain, or dependency changes |
| `ci` | CI/CD workflow changes |
| `chore` | Routine maintenance tasks |
| `revert` | Reverting a previous commit |

Additional types accepted by local/CI `commitlint` on individual commits (use a core type for the PR title): `security`, `deps`, `release`, `wip`, `types`, `config`.

## Examples

```text
feat(servers): add orphan cleanup action
fix(auth): refresh expired session cookie
feat(ui): add console presence strip to Vantage deck
db(migrations): add scheduled_tasks index on next_run_at
refactor(nodes): move drain orchestration into service layer
test(ui): cover LedgerTable sorting and empty state
docs(conventions): document Vantage design tokens and ESLint rules
build(frontend): update next to 16.4.5
```

### Avoid

- Vague summaries (`update stuff`, `fix bug`, `changes`, `wip`)
- Past tense or capitalized subjects (`Added feature`, `Fixes login.`)
- Bundling unrelated changes under one generic commit message

## GPG Signing

Every commit in this repository must be signed with GPG so GitHub marks commits as **Verified**.

### One-Time Setup

1. List your secret keys (or generate an Ed25519/RSA key with `gpg --full-generate-key`):

   ```bash
   gpg --list-secret-keys --keyid-format=long
   ```

2. Configure Git to sign commits automatically with your key ID:

   ```bash
   git config --global user.signingkey <KEY_ID>
   git config --global commit.gpgsign true
   ```

3. Export your public key (`gpg --armor --export <KEY_ID>`) and add it under **GitHub → Settings → SSH and GPG keys**.

### Verifying Signatures

```bash
git commit -S -m "docs: update contributor guidelines"
git log --show-signature -n 1
```

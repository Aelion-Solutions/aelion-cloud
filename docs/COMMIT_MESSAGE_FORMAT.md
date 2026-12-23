# Commit Message Format

Use short Conventional Commit style messages:

```text
type(scope): short summary
```

Scope is optional:

```text
type: short summary
```

## Common Types

- `feat`: new feature
- `fix`: bug fix
- `docs`: documentation only
- `style`: formatting, missing semi colons, etc; no code change
- `db`: database schema or migration change 
- `refactor`: code cleanup without behavior change
- `perf`: performance improvement
- `test`: add or update tests
- `build`: build tooling or dependencies
- `ci`: CI workflow changes
- `chore`: small maintenance work

## Examples

```text
feat(servers): add orphan cleanup action
fix(auth): refresh expired session cookie
docs: rewrite setup instructions
refactor(nodes): move drain logic into service
test(api): cover failed login response
build(frontend): update next to 16.0.5
```

## Good Summary Rules

- Start with verb: `add`, `fix`, `rewrite`, `remove`
- Keep first line short
- Say what changed, not full story
- Use body only if reviewer needs more context

## Avoid

- `update stuff`
- `fix bug`
- `changes`
- multi-topic commits with one vague message

## Simple Rule

If commit touches one clear thing, reader should understand it in one line.
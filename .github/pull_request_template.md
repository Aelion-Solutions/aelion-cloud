## Summary

Describe the change and why it exists.

Target branch:
- [ ] `devel` - day-to-day development (default)
- [ ] `master` - stable promotion from `devel` (full CI required)

## Checks

- [ ] `yarn ci` passed locally, or I explained what was skipped
- [ ] Documentation changed where the behavior, setup, or repo workflow changed
- [ ] No secrets, tokens, local notes, or machine-specific files were added
- [ ] No local AI prompt files, assistant configs, or machine-specific instruction files were added (project-level `AGENTS.md` / `CLAUDE.md` are allowed)
- [ ] Comments and markdown were reviewed and read like normal project documentation
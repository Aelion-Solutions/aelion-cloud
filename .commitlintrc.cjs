module.exports = {
  ignores: [
    (commit) => commit.startsWith("Potential fix for pull request finding"),
  ],
  rules: {
    "type-enum": [2, "always", [
      "feat", "fix", "docs", "style", "db", "refactor",
      "perf", "test", "build", "ci", "chore", "revert",
      "security", "deps", "release", "wip", "types", "config",
    ]],
    "type-case": [2, "always", "lower-case"],
    "type-empty": [2, "never"],
    "subject-case": [0, "always", "lower-case"],
    "subject-empty": [2, "never"],
    "subject-full-stop": [2, "never", "."],
    "header-max-length": [2, "always", 100],
  },
};

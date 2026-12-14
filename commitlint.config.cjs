module.exports = {
  extends: ["@commitlint/config-conventional"],
  rules: {
    // Dependabot bodies and pasted changelog or compare URLs routinely pass 100
    // characters a line. release-please reads only the subject and footers, so
    // the body line cap adds nothing and breaks every dependency bump.
    "body-max-line-length": [0, "always", Infinity],
    // Types beyond the conventional set:
    // - spec: OpenSpec specs, schemas and the task plan (AGENTS.md).
    // - deps: Dependabot's prefix for code dependency bumps.
    // - spike: throwaway experiments under spikes/.
    // release-please ignores types it does not know, so none of these cuts a
    // release on its own.
    "type-enum": [
      2,
      "always",
      [
        "build",
        "chore",
        "ci",
        "deps",
        "docs",
        "feat",
        "fix",
        "perf",
        "refactor",
        "revert",
        "spec",
        "spike",
        "style",
        "test",
      ],
    ],
  },
};

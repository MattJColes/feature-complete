module.exports = {
  extends: ["@commitlint/config-conventional"],
  // Merging the base into a branch is how conflicts are resolved here (never a
  // rebase), and git's own "Merge branch ..." wording is often edited to say
  // what the merge kept. commitlint's default ignores cover only git's wording,
  // so skip any merge commit subject. release-please ignores merges anyway.
  //
  // Dependabot writes its own subjects ("deps: Bump x from 1 to 2") with a
  // capital B, which subject-case rejects, and it has no setting to lower it.
  // Its subjects are generated, not written, so skip them by shape.
  ignores: [
    (message) => /^Merge /.test(message),
    (message) => /^(deps|ci)(\([^)]+\))?: Bump /.test(message),
  ],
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

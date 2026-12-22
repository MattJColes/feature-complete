# TypeScript Discounts App Changes

Pull request changes to the TypeScript discounts app, for the acceptance
tests of the mutation check on TypeScript. Each folder holds the files a
change adds or modifies, laid over `../discounts-node`, and `change.diff`,
the change as a unified diff.

- `mutation-seed` gives `bulkDiscount` a threshold, `cents > 10000`, and
  adds two tests that fail on base. Neither tests an order of exactly 10000
  cents, so the mutant that turns `>` into `>=` survives.
- `mutation-control` is the same change with a third test at the
  threshold, which kills every mutant.

The app's tests run under `node --test`, which runs TypeScript as it is,
so the image installs no package and Stryker uses its command runner.

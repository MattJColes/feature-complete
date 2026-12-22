# Discounts App Changes

Pull request changes to the discounts app, for the acceptance tests of the
mutation check on Python. Each folder holds the files a change adds or
modifies, laid over `../discounts`, and `change.diff`, the change as a
unified diff.

- `mutation-seed` gives `bulk_discount` a threshold, `cents > 10000`, and
  adds two tests that fail on base. Neither tests an order of 10000 or
  10001 cents, so the mutants that turn `>` into `>=` and `10000` into
  `10001` survive.
- `mutation-control` is the same change with two more tests at the
  threshold, which kill every mutant.

The app's tests run under pytest from a virtualenv with no pip, and
pytest comes from `../discounts/wheels`, so a build needs no package
index.

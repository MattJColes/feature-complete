# Vendored axe-core

`axe.min.js` is [axe-core](https://github.com/dequelabs/axe-core) 4.14.1,
unchanged, under the Mozilla Public License 2.0 in `LICENSE`. Its own
third-party notices are in `LICENSE-3RD-PARTY.txt`. The runner injects it
into pages it sweeps ([ADR 0012](../../../../docs/decisions/0012-browser-automation.md)).

- Source: `https://registry.npmjs.org/axe-core/-/axe-core-4.14.1.tgz`
- npm integrity: `sha512-FHfa+lmNjQZfJz1q8wKqIDwC6DExcHt/pkjNQb09a3NPjCKg2rhu5qb2S4r76ASyFNNtuFooJpZe37OgudVGtQ==`
- SHA-256 of `axe.min.js`: `29348999450cdf2849a8e70b7912fc2da85a849da39c0d0d5394f51d4a9ed95c`

Dependabot does not see this file. To update it, download the new tarball,
check its integrity against `npm view axe-core@<version> dist.integrity`,
replace the three files, and update the hashes here, in `axe_test.go` and
the version in ADR 0012.

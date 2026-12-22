#!/usr/bin/env bash
# Mutation tools spike. See README.md and FINDINGS.md.
#
#   1. Fetch each tool at its pinned version, with the network: a static
#      gremlins binary, a mutmut wheelhouse and an npm cache for Stryker.
#   2. With --network none, install and run each tool against its sample,
#      where the change added `&& amount < 10000` and no test pins 10000.
#   3. Check each tool lists mutants by line and reports the boundary
#      mutant on the changed line as survived.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
out="$here/output"
mkdir -p "$out/tools" "$out/wheels" "$out/npmcache"

# FC_SPIKE_REGISTRY prefixes the base images, such as mirror.gcr.io/library/.
# FC_SPIKE_FETCH_ARGS adds docker run arguments to the fetch step only, such
# as a proxy and its CA bundle.
reg="${FC_SPIKE_REGISTRY:-}"
read -r -a fetch_args <<<"${FC_SPIKE_FETCH_ARGS:-}"

gremlins=v0.9.2
mutmut=3.10.0
stryker=10.2.0

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

echo "== fetch"
docker run --rm "${fetch_args[@]}" -v "$out/tools:/out" "${reg}golang:1.27" \
  sh -c "CGO_ENABLED=0 GOBIN=/out go install github.com/go-gremlins/gremlins/cmd/gremlins@$gremlins"
docker run --rm "${fetch_args[@]}" -v "$out/wheels:/wh" "${reg}python:3.13-slim" \
  sh -c "pip download -q -d /wh mutmut==$mutmut pytest"
docker run --rm "${fetch_args[@]}" -v "$out/npmcache:/cache" -v "$here/ts:/src:ro" "${reg}node:24" \
  sh -c "mkdir /x && cd /x && npm init -y >/dev/null && npm install --cache /cache --no-audit --no-fund \
    @stryker-mutator/core@$stryker @stryker-mutator/vitest-runner@$stryker \
    && cp -r /src /app && cd /app && npm install --cache /cache --no-audit --no-fund"

echo "== go: gremlins $gremlins, offline"
docker run --rm --network none -v "$out/tools:/tools:ro" -v "$here/go:/src:ro" "${reg}golang:1.26" sh -c '
  cp -r /src /w && cd /w
  /tools/gremlins unleash --dry-run -o /tmp/list.json . >/dev/null
  cat /tmp/list.json
  echo
  /tools/gremlins unleash --mutant "total.go:Discount:CONDITIONALS_BOUNDARY#2" -o /tmp/one.json . >/dev/null
  echo "exit=$?"
  cat /tmp/one.json' >"$out/go.txt" || true
grep -q '"line":5,"column":28' "$out/go.txt" || fail "gremlins did not list the mutant on line 5"
grep -q '^exit=13$' "$out/go.txt" || fail "gremlins did not report the boundary mutant as lived"
grep -q 'amount \\u003c= 10000' "$out/go.txt" || fail "gremlins did not show the mutated line"

echo "== python: mutmut $mutmut, offline"
docker run --rm --network none -v "$out/wheels:/wh:ro" -v "$here/py:/src:ro" "${reg}python:3.13-slim" sh -c '
  pip install -q --root-user-action=ignore --no-index --find-links /wh mutmut pytest
  cp -r /src /w && cd /w && export PYTHONPATH=/w/src
  mutmut run >/dev/null 2>&1
  mutmut results --all true 2>/dev/null
  for n in $(mutmut results --all true 2>/dev/null | sed -n "s/^ *\(shop[^:]*\): survived$/\1/p"); do
    mutmut show "$n" 2>/dev/null
  done' >"$out/py.txt"
grep -q '^+    if amount > 100 and amount <= 10000:$' "$out/py.txt" ||
  fail "mutmut did not report the boundary mutant as survived"

echo "== typescript: stryker $stryker, offline"
docker run --rm --network none -v "$out/npmcache:/cache:ro" -v "$here/ts:/src:ro" "${reg}node:24" sh -c '
  cp -r /cache /c && cp -r /src /w && cd /w
  npm install --offline --cache /c --no-audit --no-fund >/dev/null 2>&1
  npm install --offline --cache /c --no-save --no-audit --no-fund \
    @stryker-mutator/core @stryker-mutator/vitest-runner >/dev/null 2>&1
  npx stryker run stryker.json --mutate "src/total.ts:2-2" --testFiles src/total.test.ts >/dev/null 2>&1
  node -e "const r = require(\"/tmp/stryker.json\");
    for (const [f, v] of Object.entries(r.files)) for (const m of v.mutants)
      console.log([f, m.location.start.line, m.mutatorName, m.status, m.replacement].join(\"\t\"))"' >"$out/ts.txt"
grep -q $'src/total.ts\t2\tEqualityOperator\tSurvived\tamount <= 10000' "$out/ts.txt" ||
  fail "stryker did not report the boundary mutant as survived"
if grep -qv $'^src/total.ts\t2\t' "$out/ts.txt"; then
  fail "stryker mutated a line outside the range"
fi

echo "== PASS"

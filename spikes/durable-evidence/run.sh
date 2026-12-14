#!/usr/bin/env bash
# Kill and resume, end to end. See README.md.
#
#   1. Build the harness and the sample app (static Go binary, FROM scratch).
#   2. Start the app on a `docker network create --internal` network.
#   3. Run A: hang inside the replay-safe screenshot step, then SIGKILL.
#   4. Run B: resume with -wait-only (Launch recovery only), hang inside
#      submit_form after the POST reached the app, then SIGKILL.
#   5. Run C: resume with RunWorkflow and the same ID. It must finish, with
#      submit_form "interrupted" and the app's count still 1.
#   6. Run D: the same command again. Nothing may execute.
#   7. Check the evidence.
#   8. Version check, on a second run key: kill run E inside submit_form,
#      relaunch under a different ApplicationVersion (run F, 15 s timeout),
#      then under the original version (run G).
#   9. Remove the containers and the network (trap).
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
cd "$here"
export GOTOOLCHAIN="${GOTOOLCHAIN:-auto}"

out="$here/output"
bin="$out/bin"
net="fc-spike-net-$$"
app="fc-spike-app-$$"
image="fc-spike-sampleapp:dev"
summary="$out/run-summary.txt"

cleanup() {
  docker logs "$app" >"$out/app.log" 2>&1 || true
  docker rm -f "$app" >/dev/null 2>&1 || true
  docker network rm "$net" >/dev/null 2>&1 || true
}
trap cleanup EXIT

say() { echo "== $*" | tee -a "$summary"; }
fail() { echo "FAIL: $*" | tee -a "$summary"; exit 1; }
now_ms() { date +%s%3N; }

rm -rf "$out"
mkdir -p "$bin" "$out/state"
: >"$summary"

say "build"
go build -o "$bin/spike" .
CGO_ENABLED=0 go build -o "$bin/sampleapp" ./sampleapp
cp sampleapp/Dockerfile "$bin/Dockerfile"
docker build -q -t "$image" -f "$bin/Dockerfile" "$bin" >/dev/null

say "playwright driver and chromium (no-op when already installed)"
go run github.com/mxschmitt/playwright-go/cmd/playwright install chromium >"$out/playwright-install.log" 2>&1

say "start app on an --internal network"
docker network create --internal "$net" >/dev/null
docker run -d --name "$app" --network "$net" \
  --cap-drop=ALL --security-opt no-new-privileges --read-only \
  --memory 128m --pids-limit 64 "$image" >/dev/null
ip="$(docker inspect -f "{{(index .NetworkSettings.Networks \"$net\").IPAddress}}" "$app")"
app_url="http://$ip:8080"
for _ in $(seq 1 50); do
  curl -sf --noproxy '*' -m 2 "$app_url/healthz" >/dev/null && break
  sleep 0.2
done
curl -sf --noproxy '*' -m 2 "$app_url/healthz" >/dev/null || fail "host cannot reach $app_url on the internal network"
say "host reaches $app_url on internal network $net: yes"

head_sha="$(git rev-parse HEAD)"
# `git diff HEAD` alone misses untracked files, so hash those too.
digest="$({ git diff HEAD -- .; git ls-files -o --exclude-standard -- . | sort | xargs -r sha256sum; } | sha256sum | cut -c1-16)"
run_key="fc/1/local/spike/$head_sha/$digest"
rk="$run_key" # run key the helpers below use
od="$out"      # output directory the helpers below use
say "run key $run_key"

count() { curl -sf --noproxy '*' -m 5 "$app_url/api/count" | sed -E 's/.*"count":([0-9]+).*/\1/'; }

# Live (not zombie) Playwright driver and Chromium processes. pgrep never
# matches itself, unlike `ps | grep`.
live_browser_procs() {
  local n=0 p st
  for p in $(pgrep -f 'ms-playwright-go/|chromium_headless_shell-|chromium-[0-9]' || true); do
    st="$(awk '{print $3}' "/proc/$p/stat" 2>/dev/null || true)"
    [ -n "$st" ] && [ "$st" != Z ] && n=$((n + 1))
  done
  echo "$n"
}

# run_until_hang NAME HANG_POINT [extra args]: start the harness, wait for the
# hang marker, SIGKILL it.
run_until_hang() {
  local name="$1" point="$2"
  shift 2
  local log="$out/run-$name.log"
  FC_SPIKE_HANG_AT="$point" "$bin/spike" -out "$od" -db "$out/state/fc-spike.db" \
    -run-key "$rk" -app-url "$app_url" "$@" >"$log" 2>&1 &
  local pid=$!
  for _ in $(seq 1 600); do
    grep -q "FC_SPIKE_HANG point=$point" "$log" && break
    kill -0 "$pid" 2>/dev/null || { cat "$log"; fail "run $name exited before hang point $point"; }
    sleep 0.1
  done
  grep -q "FC_SPIKE_HANG point=$point" "$log" || fail "run $name never reached $point"
  kill -9 "$pid"
  wait "$pid" 2>/dev/null || true
  # SIGKILL does not reach the harness's children (Node driver, Chromium).
  # Count what is still alive a second later.
  sleep 1
  local left
  left="$(live_browser_procs)"
  # Safety net only. In this spike the driver and Chromium exit on their own
  # once the harness dies (stdin EOF), so this normally finds nothing.
  pkill -9 -f 'ms-playwright-go/.*/cli.js' 2>/dev/null || true
  say "run $name: SIGKILL at $point ($(grep -o 'epoch=[0-9a-f]*' "$log" | head -1)), app count now $(count), live driver/browser processes 1 s after kill: $left"
}

run_to_end() {
  local name="$1"
  shift
  local log="$out/run-$name.log"
  local t0 t1
  t0="$(now_ms)"
  "$bin/spike" -out "$od" -db "$out/state/fc-spike.db" \
    -run-key "$rk" -app-url "$app_url" "$@" >"$log" 2>&1 || { cat "$log"; fail "run $name failed"; }
  t1="$(now_ms)"
  say "run $name: finished in $((t1 - t0)) ms wall, app count now $(count)"
  grep FC_SPIKE_DONE "$log" | tee -a "$summary"
  grep -h "Recovered pending workflows\|Recovering workflows" "$log" | tee -a "$summary" || true
}

run_until_hang A screenshot:before
run_until_hang B submit_form -wait-only
[ "$(count)" = "1" ] || fail "expected one submission after run B, got $(count)"
run_to_end C
run_to_end D

say "checks"
[ "$(count)" = "1" ] || fail "app count is $(count), want 1"
grep -q '"final_count":1' "$out/run-C.log" || fail "run C did not see count 1"
grep -q 'submit_form=interrupted' "$out/run-C.log" || fail "submit_form was not reported interrupted"
grep -q "\"workflow_id\":\"$run_key\"" "$out/run-C.log" || fail "run C workflow ID differs"
epoch_d="$(grep -o 'FC_SPIKE_BOOT epoch=[0-9a-f]*' "$out/run-D.log" | cut -d= -f2)"
if grep -q "\"epoch\":\"$epoch_d\"" "$out/tool-calls.jsonl"; then fail "run D executed a tool"; fi
posts="$(grep -c 'executed (POST sent)' "$out/tool-calls.jsonl")"
[ "$posts" = "1" ] || fail "submit_form body ran $posts times"
gif_size="$(stat -c %s "$out/c1-preview.gif")"
[ "$gif_size" -lt $((5 * 1024 * 1024)) ] || fail "GIF is $gif_size bytes"
python3 -I - "$out/evidence.json" <<'PY' | tee -a "$summary"
import json, sys
doc = json.load(open(sys.argv[1]))
bad = [i["path"] for i in doc["items"] if not i.get("verified")]
assert not bad, f"unverified evidence: {bad}"
for i in doc["items"]:
    print(f'{i["kind"]:14} {i["size"]:>8} {i["media_type"]:17} epoch={i["epoch"]} {i["path"]}')
PY
ls -l "$out/raw"/*/*.webm | tee -a "$summary" || true
say "tool calls by epoch"
cat "$out/tool-calls.jsonl" | tee -a "$summary"

say "version check: a different ApplicationVersion does not recover"
rk="$run_key/version-check"
od="$out/version-check"
mkdir -p "$od"
run_until_hang E submit_form
[ "$(count)" = "2" ] || fail "expected two submissions after run E, got $(count)"
set +e
FC_SPIKE_HANG_AT="" timeout 15 "$bin/spike" -out "$od" -db "$out/state/fc-spike.db" \
  -run-key "$rk" -app-url "$app_url" -app-version "spike2+contract.1" >"$out/run-F.log" 2>&1
rc=$?
set -e
if grep -q "Recovered pending workflows" "$out/run-F.log"; then fail "run F recovered under another version"; fi
say "run F (ApplicationVersion spike2+contract.1, RunWorkflow same ID): exit $rc (124 = still waiting after 15 s), recovered nothing"
run_to_end G
grep -q 'submit_form=interrupted' "$out/run-G.log" || fail "run G: submit_form not interrupted"
[ "$(count)" = "2" ] || fail "app count is $(count) after run G, want 2"
say "PASS"

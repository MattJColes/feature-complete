// Runs Stryker for feature-complete's mutation check, in the mutation tree.
//
//   node fc_stryker.mjs list      list the mutants on the changed lines
//   node fc_stryker.mjs run ID    run one mutant and print its status
//
// FC_STRYKER_PLAN is a JSON file naming the changed lines as ranges
// ("path:start-end") and the selected test files, by repository path.
// Stryker's configuration is built here; the app's own is never read.
// FC_MUTATION_DIR is the writable volume the reports and scratch go in.
//
// The report follows a line holding only @@fc-report, as one JSON value.
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

const dir = process.env.FC_MUTATION_DIR;
const plan = JSON.parse(fs.readFileSync(process.env.FC_STRYKER_PLAN, "utf8"));
const runs = path.join(dir, "stryker-runs");
const stryker = path.join("node_modules", "@stryker-mutator", "core", "bin", "stryker.js");

// A test file goes into a shell command for node --test, so only plain
// characters pass.
const plainPath = /^[A-Za-z0-9_./@+-]+$/;

// Test runners Stryker has plugins for that the tools image does not carry.
const otherRunners = ["mocha", "jasmine", "karma", "ava", "tap", "uvu"];

function isFile(p) {
  try {
    return fs.statSync(p).isFile();
  } catch {
    return false;
  }
}

// The path as it is under the working folder: the repository path, or the
// shortest suffix of it that exists here. null when nothing does.
function resolve(p) {
  const parts = p.split("/");
  for (let i = 0; i < parts.length; i++) {
    const candidate = parts.slice(i).join("/");
    if (candidate && isFile(candidate)) {
      return candidate;
    }
  }
  return null;
}

// The runner the app's tests use, by what its node_modules holds.
function runner() {
  if (isFile("node_modules/vitest/package.json")) {
    return { name: "vitest" };
  }
  if (isFile("node_modules/jest/package.json")) {
    return { name: "jest" };
  }
  for (const other of otherRunners) {
    if (isFile(`node_modules/${other}/package.json`)) {
      return { skip: `the tests use ${other}, and the check runs Stryker only with Vitest, Jest or node --test` };
    }
  }
  return { name: "node" };
}

function runnerConfig(r, tests) {
  if (r.name === "node") {
    return {
      testRunner: "command",
      // Each path is plainPath and never starts with "-"; the ./ keeps
      // node from reading a path as an option all the same.
      commandRunner: { command: ["node", "--test", ...tests.map((t) => (t.startsWith("/") ? t : `./${t}`))].join(" ") },
      coverageAnalysis: "off",
    };
  }
  return { testRunner: r.name, coverageAnalysis: "perTest", testFiles: tests };
}

function tail(res) {
  const out = `${res.stdout || ""}${res.stderr || ""}${res.error ? res.error.message : ""}`;
  return out.trim().split("\n").slice(-3).join(" ").slice(0, 500);
}

// runStryker runs Stryker with config written to a file of its own.
function runStryker(config, name) {
  const file = path.join(dir, `${name}.config.json`);
  fs.writeFileSync(file, JSON.stringify({
    reporters: ["json"],
    tempDirName: path.join(dir, "tmp", "stryker"),
    cleanTempDir: true,
    concurrency: 1,
    incremental: false,
    logLevel: "warn",
    fileLogLevel: "off",
    ...config,
  }));
  return spawnSync(process.execPath, [stryker, "run", file], { encoding: "utf8", maxBuffer: 16 << 20 });
}

function selection() {
  const tests = [];
  for (const t of plan.tests) {
    const p = resolve(t);
    if (p && plainPath.test(p) && !p.startsWith("-") && !tests.includes(p)) {
      tests.push(p);
    }
  }
  const ranges = [];
  for (const r of plan.ranges) {
    const at = r.lastIndexOf(":");
    const p = resolve(r.slice(0, at));
    if (p) {
      ranges.push(p + r.slice(at));
    }
  }
  return { tests, ranges };
}

function readReport(file) {
  try {
    return JSON.parse(fs.readFileSync(file, "utf8"));
  } catch {
    return null;
  }
}

function key(file, m) {
  const s = m.location.start;
  const e = m.location.end;
  return `${file}:${s.line}:${s.column}-${e.line}:${e.column}:${m.mutatorName}`;
}

// Each mutant with its ID: its place, its mutator and its index among the
// mutants that share both, in the report's order.
function* mutants(report) {
  for (const [file, data] of Object.entries(report.files || {})) {
    const seen = new Map();
    for (const m of data.mutants || []) {
      const k = key(file, m);
      const n = seen.get(k) || 0;
      seen.set(k, n + 1);
      yield { id: `${k}:${n}`, file, source: data.source || "", m };
    }
  }
}

function mutatedLine(line, m) {
  const s = m.location.start;
  const e = m.location.end;
  const replacement = String(m.replacement ?? "").split("\n")[0];
  const rest = s.line === e.line ? line.slice(e.column - 1) : "";
  return (line.slice(0, s.column - 1) + replacement + rest).trim();
}

function list() {
  const r = runner();
  if (r.skip) {
    return { skip: r.skip };
  }
  const { tests, ranges } = selection();
  if (ranges.length === 0) {
    return { skip: "none of the changed TypeScript or JavaScript files is in the test image's working folder" };
  }
  if (tests.length === 0) {
    return { skip: "none of the selected TypeScript or JavaScript tests is in the test image's working folder" };
  }
  // Instrumenting does not depend on the runner, so the list runs each
  // mutant against `true`: every mutant is reported, with its place, in
  // milliseconds.
  const listed = path.join(dir, "stryker-list.json");
  fs.rmSync(listed, { force: true });
  let res = runStryker({ testRunner: "command", commandRunner: { command: "true" }, coverageAnalysis: "off",
    mutate: ranges, jsonReporter: { fileName: listed } }, "list");
  const report = readReport(listed);
  if (res.status !== 0 || !report) {
    return { skip: `Stryker could not list the mutants: ${tail(res)}` };
  }
  res = runStryker({ ...runnerConfig(r, tests), mutate: ranges, dryRunOnly: true,
    jsonReporter: { fileName: path.join(dir, "stryker-dry.json") } }, "dry");
  if (res.status !== 0) {
    return { skip: `the selected tests do not pass under Stryker on the unmutated tree: ${tail(res)}` };
  }
  const out = [];
  for (const { id, file, source, m } of mutants(report)) {
    const line = source.split("\n")[m.location.start.line - 1] || "";
    out.push({ id, path: file, line: m.location.start.line, column: m.location.start.column,
      operator: m.mutatorName, original: line.trim(), mutated: mutatedLine(line, m) });
  }
  return { runner: r.name, mutants: out };
}

function find(id) {
  if (!fs.existsSync(runs)) {
    return null;
  }
  for (const name of fs.readdirSync(runs).sort()) {
    const report = readReport(path.join(runs, name));
    for (const got of report ? mutants(report) : []) {
      if (got.id === id && got.m.status !== "Pending") {
        return got.m.status;
      }
    }
  }
  return null;
}

// run runs the mutant's place alone, unless a run at an enclosing place
// already reported it. Stryker's ranges count columns from 0, its report
// from 1.
function run(id) {
  const parsed = /^(.+):(\d+):(\d+)-(\d+):(\d+):[A-Za-z]+:\d+$/.exec(id);
  if (!parsed) {
    return { id, status: null, error: "not a mutant ID" };
  }
  let status = find(id);
  if (status) {
    return { id, status };
  }
  const r = runner();
  if (r.skip) {
    return { id, status: null, error: r.skip };
  }
  const [, file, sl, sc, el, ec] = parsed;
  fs.mkdirSync(runs, { recursive: true });
  const report = path.join(runs, `${String(fs.readdirSync(runs).length).padStart(6, "0")}.json`);
  const res = runStryker({ ...runnerConfig(r, selection().tests),
    mutate: [`${file}:${sl}:${Number(sc) - 1}-${el}:${Number(ec) - 1}`], jsonReporter: { fileName: report } }, "run");
  status = find(id);
  if (!status) {
    return { id, status: null, error: `Stryker did not report the mutant: ${tail(res)}` };
  }
  return { id, status };
}

const result = process.argv[2] === "list" ? list() : run(process.argv[3]);
process.stdout.write(`\n@@fc-report\n${JSON.stringify(result)}\n`);

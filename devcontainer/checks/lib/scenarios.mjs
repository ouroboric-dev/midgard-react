// The result of a scenario run (CS-T14): node scenarios.mjs PLAYWRIGHT_JSON CUCUMBER_JSON prints one Playwright JSON
// report that ygg-check-result reads as playwright-json, with one test per scenario, named by its id (S01), so the
// typed result has one failure per failing scenario, with its id as the test. The scenarios that ran, and how each
// ended, are Playwright's report's; the failing step of each is the cucumber report's, which holds the Background's
// steps too. A failure's message names the scenario, the step that failed with its keyword, its place in the feature
// file and the error, without the stack of the step's code; its location is that place, relative to the folder of
// the scenarios. An error outside every scenario (a config or an import that fails) stays an error of the report.
// Node's standard library only.
import fs from 'node:fs';
import process from 'node:process';

const ANSI = /\u001b\[[0-9;]*m/g;
const isObj = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);

// clean is an error's text with no colour, and without the stack and the source lines of the step's code.
function clean(text) {
  const lines = String(text ?? '').replace(ANSI, '').split('\n');
  const at = lines.findIndex((l) => /^\s+at \S/.test(l));
  return (at < 0 ? lines : lines.slice(0, at)).join('\n').trim() || 'failed';
}

const idOf = (tags) => (tags ?? []).map((t) => String(t).replace(/^@/, '')).find((t) => /^S[0-9]+$/.test(t));

// steps maps each scenario id of the cucumber report to its file, its name and its steps.
function cucumberScenarios(report) {
  const out = new Map();
  for (const feature of Array.isArray(report) ? report : []) {
    const file = String(feature.uri ?? '').replace(/^features\//, '');
    for (const e of feature.elements ?? []) {
      const id = idOf((e.tags ?? []).map((t) => t.name));
      if (id && !out.has(id)) out.set(id, { file, name: e.name, line: e.line, steps: e.steps ?? [] });
    }
  }
  return out;
}

// failure describes how the scenario failed, from its steps, or undefined when no step says so.
function failure(id, sc) {
  const step = sc.steps.find((s) => isObj(s.result) && !['passed', 'skipped'].includes(s.result.status));
  if (!step) return undefined;
  const why = step.result.status === 'failed' ? clean(step.result.error_message) : `the step is ${step.result.status}`;
  if (step.hidden || !step.name) {
    const when = step.keyword === 'After' ? 'after its last step' : 'before its first step';
    return { message: `${id} "${sc.name}" failed ${when}: ${why}`, location: { file: sc.file, line: sc.line } };
  }
  const where = `${sc.file}:${step.line}`;
  return { message: `${id} "${sc.name}" failed at the step "${step.keyword}${step.name}" (${where}): ${why}`, location: { file: sc.file, line: step.line } };
}

function main([pwFile, cucumberFile]) {
  const pw = JSON.parse(fs.readFileSync(pwFile, 'utf8'));
  if (!isObj(pw) || !Array.isArray(pw.suites)) throw new Error(`${pwFile} is not a Playwright JSON report`);
  let cucumber = [];
  if (fs.existsSync(cucumberFile)) cucumber = JSON.parse(fs.readFileSync(cucumberFile, 'utf8'));
  const scenarios = cucumberScenarios(cucumber);
  const specs = [];
  const walk = (suite) => {
    for (const spec of suite.specs ?? []) {
      const id = idOf(spec.tags) ?? spec.title;
      for (const t of spec.tests ?? []) {
        const last = (t.results ?? []).at(-1) ?? {};
        const result = { status: last.status ?? 'skipped' };
        if (t.status === 'unexpected') {
          const sc = scenarios.get(id);
          const pwErr = last.error ?? (last.errors ?? [])[0] ?? {};
          result.error = (sc && failure(id, sc)) ?? { message: `${id} "${spec.title}" failed: ${clean(pwErr.message ?? `status ${last.status ?? 'unknown'}`)}` };
        }
        specs.push({ title: id, tests: [{ status: t.status, projectName: '', results: [result] }] });
      }
    }
    for (const s of suite.suites ?? []) walk(s);
  };
  for (const s of pw.suites) walk(s);
  const errors = (pw.errors ?? []).map((e) => ({ message: clean(isObj(e) ? (e.message ?? e.value) : e) }));
  return { suites: [{ title: '', specs }], errors };
}

try {
  process.stdout.write(JSON.stringify(main(process.argv.slice(2))) + '\n');
} catch (e) {
  process.stderr.write(`scenarios: the reports cannot be read: ${e instanceof Error ? e.message : String(e)}\n`);
  process.exit(2);
}

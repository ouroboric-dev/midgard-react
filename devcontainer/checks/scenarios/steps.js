// The generic steps of the scenarios (CS-T14), for playwright-bdd: the patterns of steps.txt, each defined once here.
// The factory owns them; a product has no step code of its own, and a scenario writes its setup with "I call".
//
// - Browser steps go to the web app's port (YGG_SCENARIO_WEB, the Playwright baseURL); "I call" goes to the API's
//   own port (YGG_SCENARIO_API), with a request context of its own: a session the setup starts is not the browser's.
// - "I call X" finds the operation X by its operationId in the API's contract (YGG_SCENARIO_CONTRACT). A path
//   parameter {p} takes the value kept as p ("I keep"). "with:" sends its doc string, which must be JSON, as the body.
// - "the answer is N" checks the status of the last answer; "the answer is N "reason"" also checks its reason code:
//   a string property of the body, or of an object property of it, whose value is the reason (the contract's rule
//   for an error answer).
// - "I keep F as N" keeps the field F of the last answer's JSON body (a dotted path: "note.id", "items.0.id") as N.
// - In every quoted argument and doc string, {run} is a value made for each run of a scenario, so no run meets an
//   earlier run's data, and {N} is the value kept as N. Any other {name} fails the step.
// - A step that checks that something is absent waits for the page first: the load, then no request for 500 ms.
import process from 'node:process';
import fs from 'node:fs';
import { expect } from '@playwright/test';
import { createBdd, test as base } from 'playwright-bdd';
import { parse as parseYAML } from 'yaml';

export const test = base.extend({
  // One per run of a scenario: its {run} value, what it keeps, and the last answer of the API.
  ygg: async ({}, use) => {
    const run = `${Date.now().toString(36)}${Math.floor(Math.random() * 36 ** 4).toString(36).padStart(4, '0')}`;
    await use({ run, kept: new Map(), answer: null });
  },
});
const { Step } = createBdd(test);

// fill puts the {run} value and the kept values into text.
function fill(text, ygg) {
  return text.replace(/\{([A-Za-z_][A-Za-z0-9_]*)\}/g, (_, name) => {
    if (name === 'run') return ygg.run;
    if (ygg.kept.has(name)) return ygg.kept.get(name);
    throw new Error(`{${name}} is neither {run} nor a value kept with "I keep": keep it before this step`);
  });
}

const roles = ['button', 'link', 'tab', 'menuitem', 'option', 'checkbox', 'radio', 'switch'];
// controls is every visible control named name, in the page's order.
function controls(page, name) {
  let all = page.getByRole(roles[0], { name, exact: true });
  for (const role of roles.slice(1)) all = all.or(page.getByRole(role, { name, exact: true }));
  return all.filter({ visible: true });
}

Step('I open the home page', async ({ page }) => {
  await page.goto('/');
});

Step('I choose {string}', async ({ page, ygg }, name) => {
  await controls(page, fill(name, ygg)).first().click();
});

Step('I enter {string} in {string}', async ({ page, ygg }, value, field) => {
  await page.getByLabel(fill(field, ygg), { exact: true }).fill(fill(value, ygg));
});

Step('the page says {string}', async ({ page, ygg }, text) => {
  await expect(page.getByText(fill(text, ygg)).filter({ visible: true }).first()).toBeVisible();
});

Step('no {string} control shows', async ({ page, ygg }, name) => {
  await page.waitForLoadState('load');
  await page.waitForLoadState('networkidle');
  await expect(controls(page, fill(name, ygg))).toHaveCount(0);
});

Step('{string} still holds {string}', async ({ page, ygg }, field, value) => {
  await expect(page.getByLabel(fill(field, ygg), { exact: true })).toHaveValue(fill(value, ygg));
});

let contract;
const methods = ['get', 'put', 'post', 'delete', 'patch', 'head', 'options', 'trace'];
// operation finds the method and path of the operation id in the API's contract.
function operation(id) {
  if (contract === undefined) {
    const file = process.env.YGG_SCENARIO_CONTRACT;
    if (!file) throw new Error('"I call" needs the API\'s contract, and the product has none');
    contract = parseYAML(fs.readFileSync(file, 'utf8')) ?? {};
  }
  for (const [path, item] of Object.entries(contract.paths ?? {})) {
    for (const method of methods) {
      if (item?.[method]?.operationId === id) return { method: method.toUpperCase(), path };
    }
  }
  throw new Error(`the API's contract has no operation "${id}"`);
}

async function call({ request, ygg }, name, body) {
  const api = process.env.YGG_SCENARIO_API;
  if (!api) throw new Error(`"I call ${name}" needs the API, and the product has none`);
  const id = fill(name, ygg);
  const op = operation(id);
  const path = op.path.replace(/\{([^}]+)\}/g, (_, p) => {
    if (!ygg.kept.has(p)) throw new Error(`the path ${op.path} of ${id} needs a value kept as "${p}": keep it before this step`);
    return encodeURIComponent(ygg.kept.get(p));
  });
  const options = { method: op.method, failOnStatusCode: false, maxRedirects: 0 };
  if (body !== undefined) {
    const text = fill(body, ygg);
    try {
      JSON.parse(text);
    } catch (e) {
      throw new Error(`the body of "I call ${id} with:" is not JSON: ${e.message}`);
    }
    options.data = text;
    options.headers = { 'content-type': 'application/json' };
  }
  const answer = await request.fetch(api + path, options);
  const text = await answer.text();
  let json;
  try {
    json = JSON.parse(text);
  } catch {
    json = undefined;
  }
  ygg.answer = { what: `${id} (${op.method} ${path})`, status: answer.status(), text, json };
}

// playwright-bdd gives a step the fixtures it names in its first argument's pattern.
Step('I call {string}', async ({ request, ygg }, name) => call({ request, ygg }, name));
Step('I call {string} with:', async ({ request, ygg }, name, body) => call({ request, ygg }, name, body));

function lastAnswer(ygg) {
  if (!ygg.answer) throw new Error('no answer yet: "I call" an operation first');
  return ygg.answer;
}
const shown = (a) => (a.text.length > 500 ? a.text.slice(0, 500) + '…' : a.text) || '(no body)';

function status(ygg, want) {
  const a = lastAnswer(ygg);
  if (a.status !== want) throw new Error(`the answer of ${a.what} is ${a.status}, not ${want}: ${shown(a)}`);
  return a;
}

// reasons lists the string values of the body's properties and of its object properties' properties.
function reasons(json) {
  const out = [];
  if (json === null || typeof json !== 'object' || Array.isArray(json)) return out;
  for (const v of Object.values(json)) {
    if (typeof v === 'string') out.push(v);
    else if (v !== null && typeof v === 'object' && !Array.isArray(v)) {
      for (const w of Object.values(v)) if (typeof w === 'string') out.push(w);
    }
  }
  return out;
}

Step('the answer is {int}', async ({ ygg }, want) => {
  status(ygg, want);
});

Step('the answer is {int} {string}', async ({ ygg }, want, reason) => {
  const a = status(ygg, want);
  const r = fill(reason, ygg);
  if (!reasons(a.json).includes(r)) throw new Error(`the answer of ${a.what} is ${a.status} without the reason "${r}": ${shown(a)}`);
});

Step('I keep {string} as {string}', async ({ ygg }, field, name) => {
  const a = lastAnswer(ygg);
  let v = a.json;
  for (const key of fill(field, ygg).split('.')) v = v !== null && typeof v === 'object' ? v[key] : undefined;
  if (typeof v !== 'string' && typeof v !== 'number' && typeof v !== 'boolean') {
    throw new Error(`the answer of ${a.what} has no value at ${field} to keep: ${shown(a)}`);
  }
  ygg.kept.set(fill(name, ygg), String(v));
});

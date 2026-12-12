// The third reader (CS-T14): Gungnir's scenarios corpus read with the packages the scenario runner runs on,
// @cucumber/gherkin and @cucumber/cucumber-expressions at the versions playwright-bdd pins in devcontainer/scenarios.
// The test copies this file beside those packages, installed from the lock file, and compares what it prints with
// the corpus. It prints one JSON document:
//   node reader.mjs pickles FILE...   {"files": [{"file", "error"?, "pickles": [{"name", "tags", "steps": [{"text", "doc_string"?}]}],
//                                      "ast"?: what the file uses}]}, the files in the order given
//   node reader.mjs expressions FILE  {"matches": [{"pattern", "text", "args"}]}, args null when the text does not match
import fs from 'node:fs';
import path from 'node:path';
import process from 'node:process';
import { generateMessages } from '@cucumber/gherkin';
import { IdGenerator, SourceMediaType } from '@cucumber/messages';
import { CucumberExpression, ParameterTypeRegistry } from '@cucumber/cucumber-expressions';

// uses lists what a parsed file holds, for a fixture refused as outside the subset: the keywords, the tags and the
// arguments the subset names: the Feature's tags apart from the scenarios'.
function uses(doc) {
  const out = { keywords: [], steps: [], featureTags: [], tags: [], descriptions: 0, dataTables: 0, docStrings: [] };
  const f = doc.feature;
  if (!f) return out;
  out.keywords.push(f.keyword);
  out.featureTags = f.tags.map((t) => t.name);
  if (f.description.trim()) out.descriptions++;
  const steps = (list) => {
    for (const s of list) {
      out.steps.push({ keyword: s.keyword, text: s.text, docString: Boolean(s.docString) });
      if (s.dataTable) out.dataTables++;
      if (s.docString) out.docStrings.push({ delimiter: s.docString.delimiter, mediaType: s.docString.mediaType ?? '' });
    }
  };
  const children = (list) => {
    for (const c of list) {
      if (c.rule) {
        out.keywords.push(c.rule.keyword);
        children(c.rule.children);
      }
      if (c.background) {
        out.keywords.push(c.background.keyword);
        if (c.background.description.trim()) out.descriptions++;
        steps(c.background.steps);
      }
      if (c.scenario) {
        out.keywords.push(c.scenario.keyword);
        out.tags.push(...c.scenario.tags.map((t) => t.name));
        if (c.scenario.description.trim()) out.descriptions++;
        for (const e of c.scenario.examples) out.keywords.push(e.keyword);
        steps(c.scenario.steps);
      }
    }
  };
  children(f.children);
  return out;
}

function pickles(files) {
  const newId = IdGenerator.incrementing();
  return {
    files: files.map((file) => {
      const text = fs.readFileSync(file, 'utf8');
      const envelopes = generateMessages(text, path.basename(file), SourceMediaType.TEXT_X_CUCUMBER_GHERKIN_PLAIN, {
        includeSource: false,
        includeGherkinDocument: true,
        includePickles: true,
        newId,
      });
      const out = { file: path.basename(file), pickles: [] };
      const errors = envelopes.filter((e) => e.parseError).map((e) => e.parseError.message);
      if (errors.length) out.error = errors.join('\n');
      for (const e of envelopes) {
        if (e.gherkinDocument) out.ast = uses(e.gherkinDocument);
        if (e.pickle) {
          out.pickles.push({
            name: e.pickle.name,
            tags: e.pickle.tags.map((t) => t.name),
            steps: e.pickle.steps.map((s) => (s.argument?.docString ? { text: s.text, doc_string: s.argument.docString.content } : { text: s.text })),
          });
        }
      }
      return out;
    }),
  };
}

function expressions(file) {
  const doc = JSON.parse(fs.readFileSync(file, 'utf8'));
  const registry = new ParameterTypeRegistry();
  return {
    matches: doc.matches.map(({ pattern, text }) => {
      const args = new CucumberExpression(pattern, registry).match(text);
      return { pattern, text, args: args === null ? null : args.map((a) => a.getValue(null)) };
    }),
  };
}

const [what, ...rest] = process.argv.slice(2);
const out = what === 'pickles' ? pickles(rest) : what === 'expressions' ? expressions(rest[0]) : null;
if (!out) {
  process.stderr.write('usage: reader.mjs pickles FILE... | expressions FILE\n');
  process.exit(2);
}
process.stdout.write(JSON.stringify(out) + '\n');

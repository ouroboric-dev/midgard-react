// The configuration of a scenario run (CS-T14), copied by accept-scenarios.sh into the run's own folder as
// .ygg-playwright.config.ts, beside steps.js, the features and the baked packages, and named by every call. Its
// reporters write the result files the check reads: report.json (Playwright's) and cucumber.json (each scenario's
// steps, Background first, with the line of each and the error of the one that failed). A --reporter on the command
// line would replace them, so the check never passes one. YGG_SCENARIO_TAGS chooses the scenarios (a tag
// expression); unset or empty, every scenario runs. The scenarios run one at a time, with no retry: they share one
// product, and a scenario that passes only on a retry is not proved.
import process from 'node:process';
import { defineConfig } from '@playwright/test';
import { cucumberReporter, defineBddConfig } from 'playwright-bdd';

const testDir = defineBddConfig({
  features: 'features/**/*.feature',
  featuresRoot: 'features',
  steps: 'steps.js',
  outputDir: '.features-gen',
  tags: process.env.YGG_SCENARIO_TAGS || undefined,
  missingSteps: 'fail-on-gen',
});

export default defineConfig({
  testDir,
  outputDir: 'test-results',
  workers: 1,
  fullyParallel: false,
  retries: 0,
  forbidOnly: true,
  timeout: 30_000,
  expect: { timeout: 5_000 },
  reporter: [['list'], ['json', { outputFile: 'report.json' }], cucumberReporter('json', { outputFile: 'cucumber.json' })],
  use: { baseURL: process.env.YGG_SCENARIO_WEB, headless: true, trace: 'off', screenshot: 'off', video: 'off' },
});

#!/bin/sh
# Prepares a fresh clone for work: installs exactly what package-lock.json says and makes the theme from design/
# (theme.mjs; "npm run dev" and "npm run build" make it again). Run it once.
set -eu
npm ci --ignore-scripts --no-audit --no-fund
node theme.mjs
echo "ready: 'npm test' runs the unit tests, 'npm run dev' the app"

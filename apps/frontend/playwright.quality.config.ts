import { defineConfig } from '@playwright/test';
// E2E_PORT lets two checkouts run their suites side by side; CI keeps 4173.
const port = Number(process.env.E2E_PORT ?? 4173);
const url = `http://127.0.0.1:${port}`;
export default defineConfig({
  testDir: './tests/e2e', workers: 1, retries: 0, reporter: 'json',
  use: { baseURL: url, browserName: 'chromium' },
  webServer: { command: `npm run dev -- --host 127.0.0.1 --port ${port}`, url, reuseExistingServer: false, env: { FORGE_COVERAGE: 'true' } },
});

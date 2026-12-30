import { defineConfig, devices } from '@playwright/test';
import * as fs from 'node:fs';
import * as os from 'node:os';
import * as path from 'node:path';
import { SERVER_BINARY, backupDir, serverEnv } from './helpers/server';

/**
 * End-to-end tests (docs/specs/fetta-1.md §7 and the slices after it).
 *
 * The suite runs against the already-built server binary `bin/scrinium-server`
 * (SPA embedded) with a fresh, temporary data directory. Spec files share one
 * server and run in file-name order: 01 creates the school, later files reuse it.
 *
 * The config is evaluated by the runner and again by every worker process, so
 * the temporary directory is created once and handed down through
 * SCRINIUM_E2E_DIR (workers inherit the runner's environment).
 */
// SCRINIUM_E2E_PORT lets independent groups of files run side by side.
const PORT = Number(process.env['SCRINIUM_E2E_PORT'] ?? 18765);
const BASE_URL = `http://127.0.0.1:${PORT}`;

if (!process.env['SCRINIUM_E2E_DIR']) {
  process.env['SCRINIUM_E2E_DIR'] = fs.mkdtempSync(path.join(os.tmpdir(), 'scrinium-e2e-'));
}
const e2eDir = process.env['SCRINIUM_E2E_DIR'];
const dataDir = path.join(e2eDir, 'data');
fs.mkdirSync(dataDir, { recursive: true });
fs.mkdirSync(backupDir(), { recursive: true });

export default defineConfig({
  testDir: '.',
  testMatch: /\d\d-.*\.spec\.ts$/,
  fullyParallel: false,
  workers: 1,
  retries: 0,
  forbidOnly: !!process.env['CI'],
  // Argon2id runs in the browser and logins may wait for a new TOTP window.
  timeout: 240_000,
  expect: { timeout: 20_000 },
  reporter: process.env['CI'] ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL: BASE_URL,
    locale: 'it-IT',
    timezoneId: 'Europe/Rome',
    actionTimeout: 20_000,
    navigationTimeout: 30_000,
    trace: 'retain-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: {
    command: SERVER_BINARY,
    url: `${BASE_URL}/api/v1/health`,
    reuseExistingServer: false,
    timeout: 60_000,
    stdout: 'pipe',
    stderr: 'pipe',
    env: { ...serverEnv(PORT, dataDir), SCRINIUM_BACKUP_DIR: backupDir() },
  },
});

import { spawn } from 'node:child_process';
import * as fs from 'node:fs';
import * as path from 'node:path';

/** How the tests run `bin/scrinium-server`: the shared server of the config and those of 08 and 10–14. */

export const SERVER_BINARY = path.resolve(__dirname, '../../../bin/scrinium-server');

/** Temporary directory of this run, created by playwright.config.ts. */
export function e2eDir(): string {
  const dir = process.env['SCRINIUM_E2E_DIR'];
  if (!dir) throw new Error('SCRINIUM_E2E_DIR is not set: run through e2e/playwright.config.ts');
  return dir;
}

/** Backup folder of the shared server (SCRINIUM_BACKUP_DIR). */
export const backupDir = (): string => path.join(e2eDir(), 'copie-di-sicurezza');

/**
 * No test contacts the Internet: without calendars and explorers the anchoring
 * is not available. 14-register sets those of helpers/ots.ts, on 127.0.0.1.
 * Nor is the check for new versions: 21-updates sets the site of helpers/updates.ts.
 */
export function serverEnv(port: number, dataDir: string): Record<string, string> {
  return {
    SCRINIUM_ADDR: `127.0.0.1:${port}`,
    SCRINIUM_PUBLIC_URL: `http://127.0.0.1:${port}`,
    SCRINIUM_DATA_DIR: dataDir,
    SCRINIUM_KEYSTORE: 'file',
    SCRINIUM_ARGON2_MEMORY_KIB: '8192',
    SCRINIUM_ARGON2_ITERATIONS: '1',
    SCRINIUM_OTS_CALENDARS: 'off',
    SCRINIUM_BITCOIN_EXPLORERS: 'off',
    SCRINIUM_UPDATES_URL: 'off',
  };
}

export interface ServerProcess {
  baseURL: string;
  /** Data directory, to start the server again on the same data. */
  dataDir: string;
  stop(): Promise<void>;
}

export interface ServerOptions {
  /** Variables added to those of `serverEnv`, or that replace them. */
  env?: Record<string, string>;
  /** Data directory of a server that was stopped, instead of a new one. */
  dataDir?: string;
}

/**
 * Starts another server on `port` with a new, empty data directory (unless
 * `options` gives one) and waits until it answers. Without `backups` it has no
 * backup folder.
 */
export async function startServer(
  port: number,
  name: string,
  backups?: string,
  options: ServerOptions = {},
): Promise<ServerProcess> {
  const dataDir = options.dataDir ?? fs.mkdtempSync(path.join(e2eDir(), `${name}-`));
  const env: NodeJS.ProcessEnv = {
    ...process.env,
    ...serverEnv(port, dataDir),
    ...options.env,
  };
  if (backups) env['SCRINIUM_BACKUP_DIR'] = backups;
  else delete env['SCRINIUM_BACKUP_DIR'];
  const child = spawn(SERVER_BINARY, { env, stdio: ['ignore', 'pipe', 'pipe'] });
  let output = '';
  let failure = '';
  child.stdout.on('data', (chunk) => (output += String(chunk)));
  child.stderr.on('data', (chunk) => (output += String(chunk)));
  const exited = new Promise<void>((resolve) => {
    child.once('error', (err) => {
      failure = err.message;
      resolve();
    });
    child.once('exit', (code, signal) => {
      failure = `exited with ${code ?? signal}`;
      resolve();
    });
  });
  const kill = () => child.kill('SIGKILL');
  process.once('exit', kill);

  const stop = async (): Promise<void> => {
    process.off('exit', kill);
    if (failure) return;
    const timer = setTimeout(kill, 10_000);
    child.kill('SIGTERM');
    await exited;
    clearTimeout(timer);
  };

  const baseURL = `http://127.0.0.1:${port}`;
  const deadline = Date.now() + 60_000;
  while (Date.now() < deadline && !failure) {
    const ok = await fetch(`${baseURL}/api/v1/health`).then(
      (res) => res.ok,
      () => false,
    );
    // Not the answer of another process that already had the port.
    if (ok && !failure) return { baseURL, dataDir, stop };
    await new Promise((resolve) => setTimeout(resolve, 200));
  }
  await stop();
  throw new Error(`the server on port ${port} did not start (${failure || 'timeout'})\n${output}`);
}

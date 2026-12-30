import { expect } from '@playwright/test';
import * as fs from 'node:fs';
import * as path from 'node:path';
import { SCHOOL } from './app';
import { backupDir } from './server';

/** Backup files on disk (docs/specs/fetta-4.md §3.1). */

const MAGIC = 'SCRINIUM-BACKUP\n';
const SIGNATURE_BYTES = 64;
const FILE_NAME = new RegExp(
  `^scrinium-${SCHOOL.code}-\\d{8}-\\d{6}(-\\d+)?\\.scrinium-backup$`,
  'i',
);

export interface BackupHeader {
  version: number;
  created_at: string;
  school_code: string;
  school_name: string;
  db_size: number;
  school_years: { id: string; label: string; app_keys_enc: string }[];
}

/** Names of the files in the backup folder, which must all be complete backups. */
export function listBackups(): string[] {
  const names = fs.readdirSync(backupDir()).sort();
  for (const name of names) expect(name).toMatch(FILE_NAME);
  return names;
}

export const backupPath = (name: string): string => path.join(backupDir(), name);

/** Reads the header of a backup file and checks the layout of the whole file. */
export function readBackupHeader(name: string): { header: BackupHeader; dbOffset: number } {
  const file = fs.readFileSync(backupPath(name));
  expect(file.subarray(0, MAGIC.length).toString('utf8')).toBe(MAGIC);
  const headerLength = file.readUInt32BE(MAGIC.length);
  const headerOffset = MAGIC.length + 4;
  const dbOffset = headerOffset + headerLength;
  const header = JSON.parse(file.subarray(headerOffset, dbOffset).toString('utf8')) as BackupHeader;
  expect(file.length).toBe(dbOffset + header.db_size + SIGNATURE_BYTES);
  expect(file.subarray(dbOffset, dbOffset + 15).toString('utf8')).toBe('SQLite format 3');
  return { header, dbOffset };
}

/** The most recent backup in the folder, by the date in its header. */
export function latestBackup(): { name: string; header: BackupHeader; dbOffset: number } {
  const all = listBackups().map((name) => ({ name, ...readBackupHeader(name) }));
  all.sort(
    (a, b) =>
      Date.parse(a.header.created_at) - Date.parse(b.header.created_at) ||
      a.name.localeCompare(b.name),
  );
  const last = all.at(-1);
  if (!last) throw new Error('No backup in the folder: 07-backup-keys.spec.ts must run first');
  return last;
}

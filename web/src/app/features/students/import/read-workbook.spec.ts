/// <reference types="node" />
// Implementation tests of read-workbook.ts (spec fetta-1 §8): the real template
// shipped with the app, and workbooks built with the e2e fixture writer.
import { readFileSync } from 'node:fs';
import { deflateRawSync } from 'node:zlib';
import { makeXlsx } from '../../../../../e2e/helpers/xlsx';
import { parseImport } from './parse-import';
import { columnIndex, numberText, readWorkbook, WorkbookError } from './read-workbook';

const TEMPLATE = 'public/assets/modello-import-studenti.xlsx';

function bytes(buf: Buffer): Uint8Array {
  return new Uint8Array(buf.buffer, buf.byteOffset, buf.byteLength);
}

describe('readWorkbook', () => {
  it('reads the template shipped with the app', async () => {
    const wb = await readWorkbook(bytes(readFileSync(TEMPLATE)));
    expect(Object.keys(wb.sheets)).toEqual(['ISTRUZIONI', 'DATI_CLASSI', 'DATI_STUDENTI']);
    expect(wb.sheets['DATI_CLASSI'][0]).toEqual([
      'ANNO_SCOLASTICO',
      'INDIRIZZO',
      'CLASSE',
      'SEZIONE',
      'IDENTIFICATIVO_UNIVOCO',
    ]);
    expect(wb.sheets['DATI_STUDENTI'][0]).toEqual([
      'IDENTIFICATIVO_CLASSE',
      'COGNOME',
      'NOME',
      'MAIL',
      'CODICE_REGISTRO',
    ]);
    // Formatted but empty rows are dropped.
    expect(wb.sheets['DATI_CLASSI'].length).toBe(1);
    const preview = parseImport(wb.sheets, 2026);
    expect(preview.fileErrors).toEqual([]);
    expect(preview.students).toEqual([]);
  });

  it('reads only the requested sheets', async () => {
    const wb = await readWorkbook(bytes(readFileSync(TEMPLATE)), {
      sheets: ['DATI_CLASSI', 'DATI_STUDENTI'],
    });
    expect(Object.keys(wb.sheets)).toEqual(['DATI_CLASSI', 'DATI_STUDENTI']);
  });

  it('reads shared strings, numbers and sparse cells', async () => {
    const xlsx = makeXlsx({
      A: [['testo', 2026, 3, 2.5], [null, null, 'C'], [], ['dopo vuota']],
    });
    const wb = await readWorkbook(bytes(xlsx));
    expect(wb.sheets['A']).toEqual([
      ['testo', '2026', '3', '2.5'],
      ['', '', 'C'],
      [],
      ['dopo vuota'],
    ]);
  });

  it('feeds parseImport with numeric year and grade cells', async () => {
    const xlsx = makeXlsx({
      DATI_CLASSI: [
        ['ANNO_SCOLASTICO', 'INDIRIZZO', 'CLASSE', 'SEZIONE', 'IDENTIFICATIVO_UNIVOCO'],
        [2026, 'Musicale', 3, 'c', 'A'],
        ['2026', 'Musicale', '3', 'C', 'B'],
      ],
      DATI_STUDENTI: [
        ['COGNOME', 'CODICE_REGISTRO', 'IDENTIFICATIVO_CLASSE', 'NOME', 'MAIL'],
        ['Alfa', 12345, 'a'],
        ['Beta', '', 'b'],
        ['Gamma', '', 'nessuna'],
      ],
    });
    const wb = await readWorkbook(bytes(xlsx), { sheets: ['DATI_CLASSI', 'DATI_STUDENTI'] });
    const p = parseImport(wb.sheets, 2026);
    expect(p.fileErrors).toEqual([]);
    expect(p.classes).toEqual([{ grade: 3, section: 'C', track: 'Musicale' }]);
    expect(p.students.map((s) => s.profile.external_id ?? '')).toEqual(['12345', '']);
    expect(p.rowErrors.map((e) => [e.sheet, e.row])).toEqual([['DATI_STUDENTI', 4]]);
  });

  it('accepts a Blob', async () => {
    const xlsx = makeXlsx({ S: [['x']] });
    const wb = await readWorkbook(new Blob([new Uint8Array(xlsx)]));
    expect(wb.sheets['S']).toEqual([['x']]);
  });

  it('rejects a file that is not a ZIP', async () => {
    await expect(readWorkbook(new TextEncoder().encode('nome,cognome\n'))).rejects.toBeInstanceOf(
      WorkbookError,
    );
  });

  it('rejects a file over 10 MB without reading it', async () => {
    const err = await readWorkbook(new Uint8Array(10 * 1024 * 1024 + 1)).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(WorkbookError);
    expect((err as WorkbookError).code).toBe('too_large');
  });

  it('rejects data beyond row 20 000', async () => {
    const rows: (string | null)[][] = [];
    rows[20_000] = ['troppo'];
    const xlsx = makeXlsx({ S: Array.from(rows, (r) => r ?? []) });
    const err = await readWorkbook(bytes(xlsx)).catch((e: unknown) => e);
    expect((err as WorkbookError).code).toBe('too_many_rows');
  });

  it('stops inflating a zip bomb', async () => {
    // A worksheet part that inflates to ~70 MB from a few tens of KB.
    const xlsx = makeXlsx({ S: [['x']] });
    const huge = deflateRawSync(Buffer.alloc(70 * 1024 * 1024, 0x20));
    expect(huge.length).toBeLessThan(MAX_ZIP_FIXTURE);
    const bomb = replaceEntry(xlsx, 'xl/worksheets/sheet1.xml', huge, 70 * 1024 * 1024);
    const err = await readWorkbook(bytes(bomb)).catch((e: unknown) => e);
    expect((err as WorkbookError).code).toBe('too_large');
  });
});

describe('cell helpers', () => {
  it('converts column letters', () => {
    expect(columnIndex('A1')).toBe(0);
    expect(columnIndex('Z9')).toBe(25);
    expect(columnIndex('AA1')).toBe(26);
    expect(columnIndex('1')).toBe(-1);
  });

  it('prints numbers as Excel shows them', () => {
    expect(numberText('2026')).toBe('2026');
    expect(numberText('3.0')).toBe('3');
    expect(numberText('0.30000000000000004')).toBe('0.3');
    expect(numberText('')).toBe('');
  });
});

const MAX_ZIP_FIXTURE = 1024 * 1024;

/**
 * Rebuilds a stored ZIP (as written by makeXlsx) with one entry's data
 * replaced: local header, central directory and end record are rewritten.
 */
function replaceEntry(zip: Buffer, name: string, data: Buffer, size: number): Buffer {
  const eocd = zip.lastIndexOf(Buffer.from([0x50, 0x4b, 0x05, 0x06]));
  const count = zip.readUInt16LE(eocd + 10);
  let p = zip.readUInt32LE(eocd + 16);
  const locals: Buffer[] = [];
  const centrals: Buffer[] = [];
  let offset = 0;
  for (let i = 0; i < count; i++) {
    const n = zip.readUInt16LE(p + 28);
    const central = Buffer.from(zip.subarray(p, p + 46 + n));
    const entryName = central.subarray(46).toString('utf8');
    const lho = central.readUInt32LE(42);
    const ln = zip.readUInt16LE(lho + 26);
    const csize = zip.readUInt32LE(lho + 18);
    const local = Buffer.from(zip.subarray(lho, lho + 30 + ln));
    let body = zip.subarray(lho + 30 + ln, lho + 30 + ln + csize);
    if (entryName === name) {
      body = data;
      for (const [buf, c, u] of [
        [local, 18, 22],
        [central, 20, 24],
      ] as const) {
        buf.writeUInt32LE(data.length, c);
        buf.writeUInt32LE(size, u);
      }
    }
    central.writeUInt32LE(offset, 42);
    locals.push(local, body);
    centrals.push(central);
    offset += local.length + body.length;
    p += 46 + n;
  }
  const cd = Buffer.concat(centrals);
  const end = Buffer.from(zip.subarray(eocd, eocd + 22));
  end.writeUInt32LE(cd.length, 12);
  end.writeUInt32LE(offset, 16);
  return Buffer.concat([...locals, cd, end]);
}

// Spec: docs/specs/fetta-1.md §8 (Import da Excel) — buildImportRows(preview, registryKey),
// with the real crypto of §5 and the ImportRequest row shape of api/openapi.yaml.
//
// Assumptions (not spelled out in §8):
// - buildImportRows may be sync or async: the result is awaited;
// - the encrypted profile holds the four StudentProfile fields taken from the
//   file, trimmed; empty fields may be omitted or "" (compared after dropping them);
// - row order is not asserted: rows are matched by their decrypted profile.
import {
  fromBase64Url,
  generateDataKey,
  lookupHmac,
  openJson,
  toBase64Url,
} from '../../../core/crypto';
import { lookupValue, type StudentProfile } from '../../../core/students/profile';
import { buildImportRows } from './build-import';
import { parseImport } from './parse-import';

const YEAR = 2026;
const CLASS_HEADERS = [
  'ANNO_SCOLASTICO',
  'INDIRIZZO',
  'CLASSE',
  'SEZIONE',
  'IDENTIFICATIVO_UNIVOCO',
];
const STUDENT_HEADERS = ['IDENTIFICATIVO_CLASSE', 'COGNOME', 'NOME', 'MAIL', 'CODICE_REGISTRO'];

interface Decoded {
  profile: StudentProfile;
  lookup_hmac: string | null;
  class: unknown;
  keys: string[];
}

const PROFILE_KEYS = ['email', 'external_id', 'first_name', 'last_name'];

/** Drops empty fields so that `{last_name: 'X', email: ''}` equals `{last_name: 'X'}`. */
function compact(p: StudentProfile): StudentProfile {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(p)) {
    if (v !== undefined && v !== null && v !== '') out[k] = v as string;
  }
  return out as StudentProfile;
}

async function build(sheets: Record<string, string[][]>, key: Uint8Array) {
  const preview = parseImport(sheets, YEAR);
  const rows = await buildImportRows(preview, key);
  const decoded: Decoded[] = [];
  for (const r of rows) {
    const profile = await openJson<StudentProfile>(key, fromBase64Url(r.encrypted_profile));
    decoded.push({
      profile,
      lookup_hmac: r.lookup_hmac,
      class: r.class,
      keys: Object.keys(r).sort(),
    });
  }
  return { preview, rows, decoded };
}

function byLastName(decoded: Decoded[], last: string): Decoded {
  const found = decoded.filter((d) => d.profile.last_name === last);
  expect(found.length, `rows with last_name ${last}`).toBe(1);
  return found[0];
}

async function expectedHmac(key: Uint8Array, p: StudentProfile): Promise<string | null> {
  const v = lookupValue(p);
  return v === null ? null : toBase64Url(await lookupHmac(key, v));
}

describe('buildImportRows', () => {
  const sheets: Record<string, string[][]> = {
    ISTRUZIONI: [['ignorato']],
    DATI_CLASSI: [
      ['NOTE_INTERNE', ...CLASS_HEADERS],
      ['nota-classe-riservata', String(YEAR), ' Musicale ', ' 3 ', ' c ', 'MUS-3C-UNO'],
      ['', String(YEAR), 'Musicale', '3', 'C', 'MUS-3C-DUE'], // same class, another identifier
      ['', String(YEAR), '', '1', 'ab', 'GEN-1AB'],
      ['', String(YEAR - 1), '', '2', 'A', 'OLD-2A'], // invalid: wrong year
    ],
    DATI_STUDENTI: [
      [...STUDENT_HEADERS, 'CODICE_FISCALE'],
      ['MUS-3C-UNO', ' Alfa ', ' Uno ', ' alfa.uno@example.org ', ' EXT-A1 ', 'SNTALF00A00A000A'],
      ['mus-3c-due', 'Beta', 'Due', 'beta.due@example.org', '', 'SNTBTE00A00A000B'],
      ['GEN-1AB', 'Gamma', '', '', '', ''],
      ['', 'Delta', 'Quattro', '', 'EXT-D4', ''],
      ['OLD-2A', 'Epsilon', '', '', '', ''], // invalid: class row invalid
      ['', 'Zeta', '', 'zeta@invalida', '', ''], // invalid: email
      ['', 'Eta', '', '', 'EXT-DUP', ''], // invalid: duplicate external id
      ['', 'Theta', '', '', 'ext-dup', ''], // invalid: duplicate external id
    ],
  };

  it('produces one row per valid student, with exactly the ImportRow fields', async () => {
    const key = generateDataKey();
    const { preview, rows, decoded } = await build(sheets, key);
    expect(preview.fileErrors).toEqual([]);
    expect(rows.length).toBe(4);
    expect(rows.length).toBe(preview.students.length);
    for (const d of decoded) expect(d.keys).toEqual(['class', 'encrypted_profile', 'lookup_hmac']);
    expect(decoded.map((d) => d.profile.last_name).sort()).toEqual([
      'Alfa',
      'Beta',
      'Delta',
      'Gamma',
    ]);
  });

  it('encrypts the trimmed profile with the registry key', async () => {
    const key = generateDataKey();
    const { decoded } = await build(sheets, key);
    for (const d of decoded) {
      for (const k of Object.keys(d.profile)) expect(PROFILE_KEYS).toContain(k);
    }
    expect(compact(byLastName(decoded, 'Alfa').profile)).toEqual({
      last_name: 'Alfa',
      first_name: 'Uno',
      email: 'alfa.uno@example.org',
      external_id: 'EXT-A1',
    });
    expect(compact(byLastName(decoded, 'Beta').profile)).toEqual({
      last_name: 'Beta',
      first_name: 'Due',
      email: 'beta.due@example.org',
    });
    expect(compact(byLastName(decoded, 'Gamma').profile)).toEqual({ last_name: 'Gamma' });
    expect(compact(byLastName(decoded, 'Delta').profile)).toEqual({
      last_name: 'Delta',
      first_name: 'Quattro',
      external_id: 'EXT-D4',
    });
  });

  it('rows cannot be opened with another key', async () => {
    const key = generateDataKey();
    const { rows } = await build(sheets, key);
    await expect(
      openJson(generateDataKey(), fromBase64Url(rows[0].encrypted_profile)),
    ).rejects.toThrow();
  });

  it('sets lookup_hmac to lookupHmac(registryKey, lookupValue(profile)) in base64url, or null', async () => {
    const key = generateDataKey();
    const { decoded } = await build(sheets, key);
    for (const d of decoded) {
      expect(d.lookup_hmac).toBe(await expectedHmac(key, compact(d.profile)));
    }
    // External id wins over email; email when there is no external id; null with neither.
    expect(byLastName(decoded, 'Alfa').lookup_hmac).toBe(
      toBase64Url(await lookupHmac(key, 'ext:EXT-A1')),
    );
    expect(byLastName(decoded, 'Beta').lookup_hmac).toBe(
      toBase64Url(await lookupHmac(key, 'email:beta.due@example.org')),
    );
    expect(byLastName(decoded, 'Gamma').lookup_hmac).toBeNull();
  });

  it('lookup_hmac depends on the registry key', async () => {
    const a = await build(sheets, generateDataKey());
    const b = await build(sheets, generateDataKey());
    expect(byLastName(a.decoded, 'Delta').lookup_hmac).not.toBe(
      byLastName(b.decoded, 'Delta').lookup_hmac,
    );
  });

  it('sets class to {grade, section, track} normalised, or null', async () => {
    const { decoded } = await build(sheets, generateDataKey());
    expect(byLastName(decoded, 'Alfa').class).toEqual({
      grade: 3,
      section: 'C',
      track: 'Musicale',
    });
    // Linked through the other identifier of the same class (case-insensitive).
    expect(byLastName(decoded, 'Beta').class).toEqual({
      grade: 3,
      section: 'C',
      track: 'Musicale',
    });
    expect(byLastName(decoded, 'Gamma').class).toEqual({ grade: 1, section: 'AB', track: '' });
    expect(byLastName(decoded, 'Delta').class).toBeNull();
  });

  it('counts the shared class once', async () => {
    const { preview } = await build(sheets, generateDataKey());
    expect(preview.classes.length).toBe(2);
  });

  it('never sends invalid rows, class identifiers or extra columns', async () => {
    const key = generateDataKey();
    const { rows, decoded } = await build(sheets, key);
    const plain = JSON.stringify(rows) + JSON.stringify(decoded.map((d) => d.profile));
    for (const s of [
      'Epsilon',
      'Zeta',
      'Theta',
      'EXT-DUP',
      'SNTALF00A00A000A',
      'SNTBTE00A00A000B',
      'nota-classe-riservata',
      'MUS-3C-UNO',
      'MUS-3C-DUE',
      'GEN-1AB',
      'CODICE_FISCALE',
      'NOTE_INTERNE',
    ]) {
      expect(plain).not.toContain(s);
    }
  });

  it('sends no personal data in clear', async () => {
    const { rows } = await build(sheets, generateDataKey());
    const sent = JSON.stringify(rows);
    for (const s of [
      'Alfa',
      'alfa.uno@example.org',
      'EXT-A1',
      'Beta',
      'beta.due@example.org',
      'Gamma',
      'Delta',
      'Quattro',
    ]) {
      expect(sent).not.toContain(s);
    }
  });

  it('returns no rows when every student is invalid', async () => {
    const { rows } = await build(
      {
        DATI_CLASSI: [CLASS_HEADERS],
        DATI_STUDENTI: [STUDENT_HEADERS, ['NOPE', 'Alfa', '', '', '']],
      },
      generateDataKey(),
    );
    expect(rows).toEqual([]);
  });
});

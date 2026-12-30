/**
 * Minimal, dependency-free reader of .xlsx workbooks, for the Excel import
 * (spec fetta-1 §8). Runs entirely in the browser: no network, no worker.
 *
 * An .xlsx file is a ZIP archive of XML parts (Office Open XML,
 * ECMA-376 part 1 §18). This module:
 * 1. reads the ZIP central directory and inflates only the parts it needs
 *    with the native `DecompressionStream('deflate-raw')`;
 * 2. parses the XML with the native `DOMParser`;
 * 3. resolves the sheets through `workbook.xml` and its relationships, and
 *    turns every cell into text.
 *
 * Only what the import needs is supported: cell values (shared strings,
 * inline strings, numbers, booleans, cached formula results), no styles,
 * dates or formulas. Untrusted input is bounded: file size, inflated size per
 * part and in total (zip bombs), number of ZIP entries, rows and columns.
 * DTDs are refused (entity expansion).
 */

/** Largest accepted file. */
export const MAX_FILE_BYTES = 10 * 1024 * 1024;
/** Largest accepted row number holding data, per sheet. */
export const MAX_ROWS = 20_000;
/** Cells beyond this column (1-based count) are ignored. */
export const MAX_COLUMNS = 1_000;
/** Largest inflated size of one ZIP part. */
export const MAX_PART_BYTES = 64 * 1024 * 1024;
/** Largest inflated size of all the parts read. */
export const MAX_INFLATED_BYTES = 128 * 1024 * 1024;
/** Largest number of entries in the ZIP archive. */
const MAX_ZIP_ENTRIES = 10_000;

/** Why a workbook cannot be read. */
export type WorkbookErrorCode = 'too_large' | 'too_many_rows' | 'invalid';

const MESSAGES: Record<WorkbookErrorCode, string> = {
  too_large: 'Il file è troppo grande (massimo 10 MB)',
  too_many_rows: `Il file ha troppe righe (massimo ${MAX_ROWS} per foglio)`,
  invalid: 'Il file non è un file Excel (.xlsx) valido',
};

/** Failure of {@link readWorkbook}; `message` is in Italian, ready for the user. */
export class WorkbookError extends Error {
  constructor(readonly code: WorkbookErrorCode) {
    super(MESSAGES[code]);
    this.name = 'WorkbookError';
  }
}

/** The cells of a workbook, as text, by sheet name. */
export interface Workbook {
  /**
   * Each sheet is a list of rows (index 0 = Excel row 1), each row a list of
   * cells (index 0 = column A). Missing rows are `[]`, missing cells `''`;
   * trailing empty rows and cells are dropped. Values are not trimmed.
   */
  sheets: Record<string, string[][]>;
}

/** Options of {@link readWorkbook}. */
export interface ReadWorkbookOptions {
  /** Read only these sheets (by exact name); default: every sheet. */
  sheets?: readonly string[];
}

// ---------------------------------------------------------------------------
// ZIP

interface ZipEntry {
  flags: number;
  method: number;
  compressedSize: number;
  localHeaderOffset: number;
}

const SIG_EOCD = 0x06054b50;
const SIG_CENTRAL = 0x02014b50;
const SIG_LOCAL = 0x04034b50;
const EOCD_SIZE = 22;
const MAX_COMMENT = 0xffff;

function invalid(): WorkbookError {
  return new WorkbookError('invalid');
}

/** Offset of the end-of-central-directory record, searched from the end. */
function findEndOfCentralDirectory(view: DataView): number {
  const last = view.byteLength - EOCD_SIZE;
  const first = Math.max(0, last - MAX_COMMENT);
  for (let i = last; i >= first; i--) {
    if (view.getUint32(i, true) === SIG_EOCD) return i;
  }
  throw invalid();
}

/** Entries of the archive by lowercase name (OOXML part names are case-insensitive). */
function readCentralDirectory(bytes: Uint8Array): Map<string, ZipEntry> {
  if (bytes.byteLength < EOCD_SIZE) throw invalid();
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const eocd = findEndOfCentralDirectory(view);
  const count = view.getUint16(eocd + 10, true);
  const size = view.getUint32(eocd + 12, true);
  const offset = view.getUint32(eocd + 16, true);
  // ZIP64 markers (0xFFFF / 0xFFFFFFFF) are not supported: such files exceed our limits anyway.
  if (count > MAX_ZIP_ENTRIES || offset + size > eocd) throw invalid();

  const names = new TextDecoder('utf-8');
  const entries = new Map<string, ZipEntry>();
  let p = offset;
  for (let i = 0; i < count; i++) {
    if (p + 46 > eocd || view.getUint32(p, true) !== SIG_CENTRAL) throw invalid();
    const nameLength = view.getUint16(p + 28, true);
    const extraLength = view.getUint16(p + 30, true);
    const commentLength = view.getUint16(p + 32, true);
    if (p + 46 + nameLength > eocd) throw invalid();
    const name = names.decode(bytes.subarray(p + 46, p + 46 + nameLength));
    entries.set(name.toLowerCase(), {
      flags: view.getUint16(p + 8, true),
      method: view.getUint16(p + 10, true),
      compressedSize: view.getUint32(p + 20, true),
      localHeaderOffset: view.getUint32(p + 42, true),
    });
    p += 46 + nameLength + extraLength + commentLength;
  }
  return entries;
}

/** Remaining inflated bytes allowed for the whole workbook. */
interface Budget {
  remaining: number;
}

/** Compressed bytes of an entry, located through its local header. */
function entryData(bytes: Uint8Array, entry: ZipEntry): Uint8Array {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const at = entry.localHeaderOffset;
  if (at + 30 > bytes.byteLength || view.getUint32(at, true) !== SIG_LOCAL) throw invalid();
  const start = at + 30 + view.getUint16(at + 26, true) + view.getUint16(at + 28, true);
  const end = start + entry.compressedSize;
  if (end > bytes.byteLength) throw invalid();
  return bytes.subarray(start, end);
}

/**
 * Inflates `data` (raw DEFLATE) and stops as soon as the output exceeds
 * `limit` bytes, so that a zip bomb never gets fully expanded.
 */
async function inflateRaw(data: Uint8Array, limit: number): Promise<Uint8Array> {
  const source = new ReadableStream<Uint8Array>({
    start(controller) {
      controller.enqueue(data);
      controller.close();
    },
  });
  const reader = source
    .pipeThrough(
      new DecompressionStream('deflate-raw') as ReadableWritablePair<Uint8Array, Uint8Array>,
    )
    .getReader();
  const chunks: Uint8Array[] = [];
  let total = 0;
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      total += value.byteLength;
      if (total > limit) {
        await reader.cancel();
        throw new WorkbookError('too_large');
      }
      chunks.push(value);
    }
  } catch (error) {
    if (error instanceof WorkbookError) throw error;
    throw invalid();
  }
  const out = new Uint8Array(total);
  let p = 0;
  for (const chunk of chunks) {
    out.set(chunk, p);
    p += chunk.byteLength;
  }
  return out;
}

/** The inflated content of a part, as UTF-8 text; null if the part is absent. */
async function readPart(
  bytes: Uint8Array,
  entries: Map<string, ZipEntry>,
  path: string,
  budget: Budget,
): Promise<string | null> {
  const entry = entries.get(path.toLowerCase());
  if (!entry) return null;
  if (entry.flags & 0x1) throw invalid(); // encrypted entry
  const data = entryData(bytes, entry);
  const limit = Math.min(MAX_PART_BYTES, budget.remaining);
  let content: Uint8Array;
  if (entry.method === 0) {
    if (data.byteLength > limit) throw new WorkbookError('too_large');
    content = data;
  } else if (entry.method === 8) {
    content = await inflateRaw(data, limit);
  } else {
    throw invalid();
  }
  budget.remaining -= content.byteLength;
  return new TextDecoder('utf-8').decode(content);
}

// ---------------------------------------------------------------------------
// XML helpers

const NS_PKG_REL = 'http://schemas.openxmlformats.org/package/2006/relationships';

function parseXml(text: string): Document {
  // No legitimate SpreadsheetML part has a DTD; refusing it rules out entity expansion.
  if (/<!DOCTYPE/i.test(text)) throw invalid();
  const doc = new DOMParser().parseFromString(text, 'application/xml');
  if (doc.getElementsByTagName('parsererror').length > 0) throw invalid();
  return doc;
}

/** Descendants of `root` with the given local name, in any namespace. */
function byName(root: Document | Element, localName: string): Element[] {
  return Array.from(root.getElementsByTagNameNS('*', localName));
}

/** Direct children of `el` with the given local name. */
function childrenNamed(el: Element, localName: string): Element[] {
  return Array.from(el.children).filter((c) => c.localName === localName);
}

/** The `r:id` attribute, whatever the prefix and the (transitional or strict) namespace. */
function relationshipId(el: Element): string | null {
  for (const attr of Array.from(el.attributes)) {
    if (attr.localName === 'id' && attr.namespaceURI !== null) return attr.value;
  }
  return null;
}

/**
 * Text of a rich or plain string (`<si>`, `<is>`): every `<t>` run, except
 * the phonetic hints of East Asian text (`<rPh>`).
 */
function stringText(el: Element): string {
  return byName(el, 't')
    .filter((t) => t.parentElement?.localName !== 'rPh')
    .map((t) => t.textContent ?? '')
    .join('');
}

// ---------------------------------------------------------------------------
// Package structure

/** Resolves a relationship target against the folder of its source part. */
function resolvePath(baseDir: string, target: string): string {
  const raw = target.startsWith('/') ? target.slice(1) : baseDir + target;
  const parts: string[] = [];
  for (const segment of raw.split('/')) {
    if (segment === '..') parts.pop();
    else if (segment !== '.' && segment !== '') parts.push(segment);
  }
  return parts.join('/');
}

function dirOf(path: string): string {
  const i = path.lastIndexOf('/');
  return i < 0 ? '' : path.slice(0, i + 1);
}

/** Path of the `.rels` part describing the relationships of `path`. */
function relsPathOf(path: string): string {
  const i = path.lastIndexOf('/');
  return `${path.slice(0, i + 1)}_rels/${path.slice(i + 1)}.rels`;
}

interface Relationship {
  type: string;
  target: string;
}

/** Relationships of a part, by id; targets resolved to package paths. */
function parseRelationships(xml: string | null, sourcePath: string): Map<string, Relationship> {
  const rels = new Map<string, Relationship>();
  if (xml === null) return rels;
  const baseDir = dirOf(sourcePath);
  for (const rel of byName(parseXml(xml), 'Relationship')) {
    if (rel.namespaceURI !== NS_PKG_REL) continue;
    const id = rel.getAttribute('Id');
    const target = rel.getAttribute('Target');
    if (!id || !target || rel.getAttribute('TargetMode') === 'External') continue;
    rels.set(id, { type: rel.getAttribute('Type') ?? '', target: resolvePath(baseDir, target) });
  }
  return rels;
}

function findByType(rels: Map<string, Relationship>, suffix: string): string | null {
  for (const rel of rels.values()) if (rel.type.endsWith(suffix)) return rel.target;
  return null;
}

// ---------------------------------------------------------------------------
// Cells

/** Zero-based column index of a cell reference such as `"AB12"`, or -1. */
export function columnIndex(ref: string): number {
  let n = 0;
  let i = 0;
  for (; i < ref.length; i++) {
    const code = ref.charCodeAt(i);
    if (code >= 65 && code <= 90) n = n * 26 + (code - 64);
    else if (code >= 97 && code <= 122) n = n * 26 + (code - 96);
    else break;
  }
  return i === 0 ? -1 : n - 1;
}

/**
 * Plain text of a numeric cell: `"2026"` for 2026, `"2.5"` for 2.5. Values are
 * rounded to 15 significant digits, as Excel displays them, so that binary
 * artifacts (`0.30000000000000004`) disappear.
 */
export function numberText(raw: string): string {
  const n = Number(raw);
  if (raw.trim() === '' || !Number.isFinite(n)) return raw;
  return String(Number(n.toPrecision(15)));
}

/** Text of one `<c>` element. */
function cellText(c: Element, sharedStrings: readonly string[]): string {
  const type = c.getAttribute('t') ?? 'n';
  if (type === 'inlineStr') {
    const is = childrenNamed(c, 'is')[0];
    return is ? stringText(is) : '';
  }
  const v = childrenNamed(c, 'v')[0]?.textContent ?? '';
  switch (type) {
    case 's':
      return sharedStrings[Number(v)] ?? '';
    case 'b':
      return v === '' ? '' : v === '1' ? 'TRUE' : 'FALSE';
    case 'n':
      return numberText(v);
    default:
      // 'str' (formula result), 'e' (error such as #N/A), 'd' (ISO date): as stored.
      return v;
  }
}

/** Drops trailing empty strings. */
function trimEnd(cells: string[]): string[] {
  let end = cells.length;
  while (end > 0 && (cells[end - 1] ?? '') === '') end--;
  return cells.slice(0, end);
}

/** The cell grid of a worksheet part. */
function parseSheet(xml: string, sharedStrings: readonly string[]): string[][] {
  const sheetData = byName(parseXml(xml), 'sheetData')[0];
  if (!sheetData) return [];
  const grid: string[][] = [];
  let rowIndex = -1;
  for (const rowEl of childrenNamed(sheetData, 'row')) {
    const r = Number(rowEl.getAttribute('r'));
    rowIndex = Number.isInteger(r) && r > rowIndex ? r - 1 : rowIndex + 1;
    const cells: string[] = [];
    let col = -1;
    for (const c of childrenNamed(rowEl, 'c')) {
      const ref = c.getAttribute('r');
      const at = ref ? columnIndex(ref) : -1;
      col = at > col ? at : col + 1;
      if (col >= MAX_COLUMNS) break;
      cells[col] = cellText(c, sharedStrings);
    }
    const row = trimEnd(Array.from(cells, (v) => v ?? ''));
    if (row.length === 0) continue;
    if (rowIndex >= MAX_ROWS) throw new WorkbookError('too_many_rows');
    grid[rowIndex] = row;
  }
  return Array.from(grid, (row) => row ?? []);
}

// ---------------------------------------------------------------------------
// Entry point

// Duck-typed rather than `instanceof`: values may come from another realm (iframe, test DOM).
function isBlob(input: Blob | ArrayBuffer | Uint8Array): input is Blob {
  return (
    typeof (input as Blob).arrayBuffer === 'function' && typeof (input as Blob).size === 'number'
  );
}

async function toBytes(input: Blob | ArrayBuffer | Uint8Array): Promise<Uint8Array> {
  if (ArrayBuffer.isView(input))
    return new Uint8Array(input.buffer, input.byteOffset, input.byteLength);
  if (isBlob(input)) return new Uint8Array(await input.arrayBuffer());
  return new Uint8Array(input);
}

function sizeOf(input: Blob | ArrayBuffer | Uint8Array): number {
  return isBlob(input) ? input.size : input.byteLength;
}

/**
 * Reads an .xlsx workbook in the browser and returns the text of its cells.
 *
 * Numeric cells become their plain decimal text (2026 → `"2026"`), booleans
 * `"TRUE"`/`"FALSE"`, formulas their cached result. Nothing leaves the browser.
 *
 * @param file the file chosen by the user (or its bytes).
 * @param options `sheets` restricts the sheets that are parsed.
 * @throws WorkbookError when the file is too large, has too many rows, or is
 *   not a readable .xlsx (e.g. an old .xls, a password-protected or corrupt file).
 */
export async function readWorkbook(
  file: Blob | ArrayBuffer | Uint8Array,
  options: ReadWorkbookOptions = {},
): Promise<Workbook> {
  if (sizeOf(file) > MAX_FILE_BYTES) throw new WorkbookError('too_large');
  const bytes = await toBytes(file);
  const entries = readCentralDirectory(bytes);
  const budget: Budget = { remaining: MAX_INFLATED_BYTES };
  const part = (path: string) => readPart(bytes, entries, path, budget);

  const rootRels = parseRelationships(await part('_rels/.rels'), '');
  const workbookPath = findByType(rootRels, '/officeDocument') ?? 'xl/workbook.xml';
  const workbookXml = await part(workbookPath);
  if (workbookXml === null) throw invalid();
  const workbookRels = parseRelationships(await part(relsPathOf(workbookPath)), workbookPath);

  const sstPath =
    findByType(workbookRels, '/sharedStrings') ?? `${dirOf(workbookPath)}sharedStrings.xml`;
  const sstXml = await part(sstPath);
  const sharedStrings = sstXml === null ? [] : byName(parseXml(sstXml), 'si').map(stringText);

  const wanted = options.sheets ? new Set(options.sheets) : null;
  // No prototype: a sheet named "__proto__" must stay an ordinary key.
  const sheets = Object.create(null) as Record<string, string[][]>;
  for (const sheetEl of byName(parseXml(workbookXml), 'sheet')) {
    const name = sheetEl.getAttribute('name') ?? '';
    if (wanted && !wanted.has(name)) continue;
    const id = relationshipId(sheetEl);
    const target = id ? workbookRels.get(id)?.target : undefined;
    const xml = target ? await part(target) : null;
    // A sheet without its part (e.g. a chart sheet) is kept as an empty sheet.
    sheets[name] = xml === null ? [] : parseSheet(xml, sharedStrings);
  }
  return { sheets };
}

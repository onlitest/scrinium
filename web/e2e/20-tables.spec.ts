import { expect, test, type Locator, type Page } from '@playwright/test';
import { PRINCIPAL, currentSchoolYearLabel } from './helpers/app';
import { bodyRows, openRegister, tableWith } from './helpers/register';
import { startServer, type ServerProcess } from './helpers/server';
import { setUpSchool } from './helpers/setup';
import { StaffAccount, createInitiative, openSection } from './helpers/teachers';
import { importStudents } from './helpers/years';

/**
 * The names of the columns stay on screen while a long table scrolls —
 * docs/13-stile.md «Tabelle». A server of its own: this file needs no other.
 * The tests do not depend on each other.
 */
const PORT = 18798;
const WIDE = { width: 1280, height: 720 };
const NARROW = { width: 900, height: 600 };
const DS = new StaffAccount(
  PRINCIPAL.lastName,
  PRINCIPAL.firstName,
  PRINCIPAL.username,
  PRINCIPAL.password,
);
const letter = (n: number) => String.fromCharCode(65 + n);
/** More than a page of 50 rows. */
const STUDENTS = Array.from({ length: 60 }, (_, i) => ({
  lastName: `Prova${letter(Math.floor(i / 26))}${letter(i % 26)}`,
  firstName: 'Alunno',
  code: `TAB${String(i + 1).padStart(3, '0')}`,
}));
/** Lookups that find nothing: each one is a row of the register. */
const LOOKUPS = 40;

let server: ServerProcess | undefined;
let page: Page;

test.beforeAll(async ({ browser }) => {
  server = await startServer(PORT, 'tables-data');
  page = await browser.newPage({ baseURL: server.baseURL });
  await setUpSchool(page, DS);
  await importStudents(page, currentSchoolYearLabel(), STUDENTS);
  await createInitiative(page, 'Tutor di scienze', 'tut-');
  await fillRegister(new URL(page.url()).pathname.split('/').pop()!);
});

test.afterAll(async () => {
  await page?.close();
  await server?.stop();
});

test.beforeEach(async () => {
  await page.setViewportSize(WIDE);
});

/** Straight to the API: through the page it would take minutes. */
async function fillRegister(initiativeId: string): Promise<void> {
  const token = await page.evaluate(() => sessionStorage.getItem('scrinium.session'));
  for (let i = 0; i < LOOKUPS; i++) {
    const response = await page.request.post('/api/v1/consultations', {
      headers: { Authorization: `Bearer ${token}` },
      data: {
        kind: 'pseudonym',
        reason: 'security',
        lookups: [
          {
            initiative_id: initiativeId,
            ai_id_index: Buffer.alloc(32, i + 1).toString('base64url'),
          },
        ],
      },
    });
    expect(response.status()).toBe(404);
  }
}

// ---------- the tables ----------

const LONG_TABLES: [name: string, rows: number, open: () => Promise<Locator>][] = [
  [
    'students',
    50,
    async () => {
      await openSection(page, 'Studenti e classi');
      return page.getByRole('table').filter({ has: page.locator('a[href^="/studenti/"]') });
    },
  ],
  [
    'register, consultations',
    LOOKUPS,
    async () => tableWith(await openRegister(page, 'Consultazioni'), 'Dispositivo'),
  ],
  [
    'register, operations',
    LOOKUPS,
    async () => tableWith(await openRegister(page, 'Operazioni'), 'Dettagli'),
  ],
];

async function openLong(open: () => Promise<Locator>, rows: number): Promise<Locator> {
  const table = await open();
  await expect(table).toHaveCount(1);
  await expect.poll(() => bodyRows(table).count()).toBeGreaterThanOrEqual(rows);
  return table;
}

// ---------- measures ----------

/** Scrolls whatever scrolls the table (its box, a container, the document) to one end. */
async function scrollTable(table: Locator, to: 'top' | 'end'): Promise<void> {
  await table.evaluate((el, end) => {
    const root = document.scrollingElement!;
    for (let e = el.parentElement; e; e = e.parentElement) {
      if (e !== root && !/auto|scroll/.test(getComputedStyle(e).overflowY)) continue;
      e.scrollTop = end ? e.scrollHeight : 0;
    }
  }, to === 'end');
}

interface Measures {
  window: number;
  header: { top: number; bottom: number };
  firstRow: { top: number; bottom: number };
  lastRow: { top: number; bottom: number };
  /** Column names that something else covers, or that let the rows show through. */
  unreadable: string[];
}

async function measure(table: Locator): Promise<Measures> {
  return table.evaluate((el) => {
    const span = (e: Element) => {
      const { top, bottom } = e.getBoundingClientRect();
      return { top, bottom };
    };
    const names = Array.from(el.querySelectorAll('thead th'));
    const rows = Array.from(el.querySelectorAll('tbody tr'));
    const opaque = (e: Element) => {
      for (let p: Element | null = e; p && p !== el; p = p.parentElement) {
        // «rgb(…)» has no alpha; «rgba(…, a)» and «color(… / a)» do.
        const alpha = /(?:^rgba\(.*,|\/)\s*([\d.]+)\)$/.exec(getComputedStyle(p).backgroundColor);
        if (!alpha || Number(alpha[1]) >= 1) return true;
      }
      return false;
    };
    const unreadable = names
      .filter((th) => {
        const box = th.getBoundingClientRect();
        const x = box.left + box.width / 2;
        // A wide table goes on beyond its box.
        const wrap = (el.closest('.table-wrap') ?? el.parentElement!).getBoundingClientRect();
        if (x <= wrap.left || x >= Math.min(wrap.right, innerWidth)) return false;
        const hit = document.elementFromPoint(x, (box.top + box.bottom) / 2);
        return !hit || !th.contains(hit) || !opaque(th);
      })
      .map((th) => (th.textContent ?? '').trim());
    return {
      window: innerHeight,
      header: {
        top: Math.min(...names.map((th) => span(th).top)),
        bottom: Math.max(...names.map((th) => span(th).bottom)),
      },
      firstRow: span(rows[0]!),
      lastRow: span(rows.at(-1)!),
      unreadable,
    };
  });
}

/** At the top of the page the header is in its place, over no row. */
async function expectHeaderInPlace(table: Locator): Promise<void> {
  await expect(async () => {
    await scrollTable(table, 'top');
    const m = await measure(table);
    expect(Math.abs(m.firstRow.top - m.header.bottom), 'first row under it').toBeLessThanOrEqual(2);
  }).toPass({ timeout: 10_000 });
}

/** At the end the rows have gone by, and the header is at the top of the window, readable. */
async function expectHeaderStays(table: Locator): Promise<void> {
  // The layout may take a moment to settle after a change of the window.
  await expect(async () => {
    await scrollTable(table, 'end');
    const m = await measure(table);
    expect(m.firstRow.bottom, 'the first row has scrolled away').toBeLessThan(m.header.top);
    expect(m.header.top, 'top of the header in the window').toBeGreaterThanOrEqual(-1);
    expect(m.header.bottom, 'header in the upper half').toBeLessThanOrEqual(m.window / 2);
    expect(m.lastRow.top, 'the last row is not covered').toBeGreaterThanOrEqual(
      m.header.bottom - 1,
    );
    expect(m.lastRow.bottom, 'the last row is on screen').toBeLessThanOrEqual(m.window + 1);
    expect(m.unreadable, 'column names covered or see-through').toEqual([]);
  }).toPass({ timeout: 10_000 });
}

// ---------- tests ----------

for (const [name, rows, open] of LONG_TABLES) {
  for (const size of [WIDE, NARROW]) {
    test(`${name}: the header stays at the top at ${size.width}×${size.height}`, async () => {
      await page.setViewportSize(size);
      const table = await openLong(open, rows);
      await expectHeaderInPlace(table);
      await expectHeaderStays(table);
      await expectHeaderInPlace(table);
    });
  }

  test(`${name}: the header follows a change of the window`, async () => {
    const table = await openLong(open, rows);
    await expectHeaderStays(table);
    await page.setViewportSize(NARROW);
    await expectHeaderStays(table);
    await page.setViewportSize(WIDE);
    await expectHeaderStays(table);
  });
}

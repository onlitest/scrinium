import { expect, test, type BrowserContext, type Locator, type Page } from '@playwright/test';
import { finishActivation, invite, staffRow, submitActivationCode } from './helpers/account';
import { PRINCIPAL, SCHOOL, currentSchoolYearLabel, expectShell, unlock } from './helpers/app';
import { expectAccessible } from './helpers/axe';
import { CONFIRM, confirmAction } from './helpers/confirmations';
import { stepUpIfAsked } from './helpers/initiatives';
import { startServer, type ServerProcess } from './helpers/server';
import { setUpSchool } from './helpers/setup';
import { lineCount, slips, withPrintLayout } from './helpers/slips';
import {
  StaffAccount,
  createInitiative,
  generateCredentials,
  openSection,
  submitLoginAs,
} from './helpers/teachers';
import { fullName, importStudents } from './helpers/years';

/**
 * «Informazioni su Scrinium», the signature in the side bar and the card of the
 * dashboard (US-41) — docs/specs/informazioni.md §4; the working panels above
 * the card — docs/specs/dashboard.md; the logo as a link to the dashboard —
 * docs/specs/fetta-1.md §6 «Struttura».
 * A server of its own: this file needs no other. The external links are never
 * clicked, and a request outside the origin is recorded and stopped.
 */
test.describe.configure({ mode: 'serial' });

const PORT = 18793;
const DS = new StaffAccount(
  PRINCIPAL.lastName,
  PRINCIPAL.firstName,
  PRINCIPAL.username,
  PRINCIPAL.password,
);
const TEACHER = new StaffAccount(
  'Moretti',
  'Paola',
  'p.moretti',
  'Lampada verde sopra 3 tavoli tondi',
);
const STUDENT = { lastName: 'Rossi', firstName: 'Maria', code: 'R001' };
const INITIATIVE = 'Tutor di scienze';

const SIGNATURE = 'Un progetto Onlitest APS';
const LOGO = 'Scrinium, vai alla dashboard';
const LOGOUT = 'Esci e richiudi le chiavi';
const ABOUT = 'Informazioni su Scrinium';
const CARD = 'Conosci Onlitest APS?';
const CARD_KEY = 'scrinium.onlitest-card-hidden';
const REPORT_BY_EMAIL = 'Segnala per email';
const REPORT_BY_EMAIL_TEXT =
  'Scrivi a scrinium@onlitest.it da qualsiasi casella di posta, non serve un account. Il link apre il tuo programma di posta con un messaggio da completare.';
const REPORT_ON_GITHUB = 'Segnala su GitHub';
const REPORT_ON_GITHUB_TEXT =
  'Serve un account gratuito e la segnalazione è pubblica: chiunque può leggerla e seguirne gli sviluppi.';
const PAGE_TEXTS = [
  'Software libero, con licenza EUPL-1.2.',
  'Se qualcosa non funziona, puoi dircelo in due modi.',
  'Non scrivere nomi di studenti o docenti, pseudonimi né password, nemmeno nelle immagini.',
  'Scrinium è un progetto di Onlitest APS, associazione di docenti e studenti senza scopo di lucro. Con la piattaforma Onlitest le scuole creano, somministrano e correggono verifiche online, anche come prove comuni per più classi.',
  "Il programma è sviluppato con l'aiuto dell'intelligenza artificiale. Il processo di ingegnerizzazione e il risultato finale sono comunque revisionati e rifiniti da persone reali.",
  'Sapere chi usa il programma ci aiuta a decidere su che cosa lavorare nei prossimi sviluppi. Scrinium non ci dice chi lo usa: se vuoi, puoi segnalarcelo.',
  'È breve e si apre nel browser. Non scrivere nomi di studenti né pseudonimi.',
];
const CARD_TEXT =
  "L'associazione che sviluppa Scrinium offre alle scuole anche una piattaforma per creare, somministrare e correggere verifiche online. Se usi Scrinium segnalacelo: ci aiuta a decidere i prossimi sviluppi.";
const SCHOOL_PANEL = 'Scuola e anno scolastico';
const PEOPLE_PANEL = 'Persone';
const PANELS = [SCHOOL_PANEL, PEOPLE_PANEL, 'Iniziative IA', 'Ricerca pseudonimo'];
const TEACHERS_LINK = 'Vai alla gestione degli utenti';
const USAGE_FORM = 'https://scrinium.onlitest.it/usiamo-scrinium/';
const ERROR_EMAIL = {
  subject: 'Errore in Scrinium',
  body: [
    'Che cosa succede:',
    '',
    'Che cosa stavi facendo:',
    '',
    "Windows, macOS o server d'istituto:",
    'Versione (è nella pagina Informazioni):',
  ].join('\r\n'),
};

let server: ServerProcess | undefined;
/** The computer of the principal; later the teacher uses it too. */
let dsContext: BrowserContext;
let teacherContext: BrowserContext;
let ds: Page;
let teacher: Page;
const outside: string[] = [];

/** Records every request outside the origin and stops it before it leaves. */
async function watchRequests(context: BrowserContext, origin: string): Promise<void> {
  const leaves = (url: URL) => /^(https?|wss?):$/.test(url.protocol) && url.origin !== origin;
  context.on('request', (req) => {
    if (leaves(new URL(req.url()))) outside.push(`${req.method()} ${req.url()}`);
  });
  await context.route(leaves, (route) => route.abort());
}

test.beforeAll(async ({ browser }) => {
  server = await startServer(PORT, 'about-data');
  dsContext = await browser.newContext({ baseURL: server.baseURL });
  teacherContext = await browser.newContext({ baseURL: server.baseURL });
  await watchRequests(dsContext, server.baseURL);
  await watchRequests(teacherContext, server.baseURL);
  ds = await dsContext.newPage();
  teacher = await teacherContext.newPage();
  await setUpSchool(ds, DS);
});

test.afterAll(async () => {
  await dsContext?.close();
  await teacherContext?.close();
  await server?.stop();
});

// ---------- small helpers ----------

const button = (scope: Page | Locator, name: string) =>
  scope.getByRole('button', { name, exact: true });
const link = (scope: Page | Locator, name: string) =>
  scope.getByRole('link', { name, exact: true });
const h1 = (page: Page) => page.getByRole('heading', { level: 1 });
const signature = (page: Page) => link(page, SIGNATURE);
const card = (page: Page) => page.getByRole('region', { name: CARD, exact: true });

const panel = (page: Page, name: string) => page.getByRole('region', { name, exact: true });

async function openDashboard(page: Page): Promise<void> {
  await link(page.getByRole('navigation', { name: 'Sezioni' }), 'Dashboard').click();
  await expect(page).toHaveURL(/\/dashboard/);
  await expect(page).toHaveTitle('Dashboard · Scrinium');
  await expect(h1(page)).toBeVisible();
}

async function expectAboutPage(page: Page): Promise<void> {
  await expect(page).toHaveURL(/\/informazioni$/);
  await expect(page.getByRole('heading', { level: 1, name: ABOUT, exact: true })).toBeVisible();
}

/** Loads the page from its address: the keys are locked again and may be asked for. */
async function loadAboutPage(page: Page, who: StaffAccount): Promise<void> {
  await page.goto('/informazioni');
  const about = page.getByRole('heading', { level: 1, name: ABOUT, exact: true });
  const locked = page.getByRole('heading', { level: 1, name: 'Sblocca le chiavi', exact: true });
  await expect(about.or(locked)).toBeVisible();
  if (await locked.isVisible()) await unlock(page, who.password);
  await expectAboutPage(page);
}

async function logOut(page: Page): Promise<void> {
  await button(page, LOGOUT).click();
  await expect(page.getByRole('navigation', { name: 'Sezioni' })).toHaveCount(0);
}

async function logIn(page: Page, who: StaffAccount): Promise<void> {
  await page.goto('/');
  await submitLoginAs(page, who);
  await expectShell(page);
  await openDashboard(page);
}

/** In the smallest element that holds both, no text comes after `last`. */
async function expectLastAfter(first: Locator, last: Locator): Promise<void> {
  const handle = await first.elementHandle();
  const after = await last.evaluate((el, other) => {
    let common: Element = el;
    while (!common.contains(other)) common = common.parentElement!;
    const squeeze = (e: Element) => (e as HTMLElement).innerText.replace(/\s+/g, '');
    const all = squeeze(common);
    return all.slice(all.lastIndexOf(squeeze(el)) + squeeze(el).length);
  }, handle!);
  expect(after, 'text after the last element').toBe('');
}

async function expectSite(site: Locator, url: string): Promise<void> {
  await expect(site).toHaveAttribute('href', url);
  await expect(site).toHaveAttribute('target', '_blank');
  await expect(site).toHaveAttribute('rel', 'noopener noreferrer');
}

/** The email to complete, with nothing taken from the app. */
async function expectEmail(
  email: Locator,
  expected: { subject: string; body: string },
): Promise<void> {
  const href = (await email.getAttribute('href')) ?? '';
  expect(href).not.toContain('+');
  expect(href).not.toContain("'");
  const [address, query = ''] = href.split('?');
  expect(address).toBe('mailto:scrinium@onlitest.it');
  const parameters = query.split('&').map((p) => p.split('='));
  expect(
    Object.fromEntries(parameters.map(([name, value]) => [name, decodeURIComponent(value ?? '')])),
  ).toEqual(expected);
  expect(await email.getAttribute('target')).toBeNull();
}

async function serverVersion(): Promise<string> {
  const res = await fetch(`${server!.baseURL}/api/v1/health`);
  const { version } = (await res.json()) as { version: string };
  expect(version).toBeTruthy();
  return version;
}

/** The two ways to report an error: a list, each link with its own sentence. */
async function expectReportSection(page: Page): Promise<void> {
  const byEmail = link(page, REPORT_BY_EMAIL);
  const onGitHub = link(page, REPORT_ON_GITHUB);
  await expectEmail(byEmail, ERROR_EMAIL);
  await expectSite(onGitHub, 'https://github.com/onlitest/scrinium/issues/new/choose');
  const ways = page
    .getByRole('list')
    .filter({ has: page.getByRole('link', { name: REPORT_BY_EMAIL, exact: true }) })
    .getByRole('listitem');
  await expect(ways).toHaveCount(2);
  await expect(link(ways.nth(0), REPORT_BY_EMAIL)).toBeVisible();
  await expect(ways.nth(0)).toContainText(REPORT_BY_EMAIL_TEXT);
  await expect(link(ways.nth(1), REPORT_ON_GITHUB)).toBeVisible();
  await expect(ways.nth(1)).toContainText(REPORT_ON_GITHUB_TEXT);
}

/** Everything the page says and links to, except the version. */
async function expectAboutContent(page: Page, who: StaffAccount): Promise<void> {
  await expect(page).toHaveTitle('Informazioni · Scrinium');
  await expect(page.getByRole('heading', { level: 2 })).toHaveText([
    'Il programma',
    // Only for the principal: 21-updates.
    ...(who === DS ? ['Aggiornamenti'] : []),
    'Segnala un errore',
    'Chi lo sviluppa',
    'Facci sapere che usi Scrinium',
  ]);
  for (const text of PAGE_TEXTS) await expect(page.locator('body')).toContainText(text);
  await expectSite(link(page, "Guide all'uso"), 'https://scrinium.onlitest.it/docs/');
  await expectSite(link(page, 'Codice sorgente su GitHub'), 'https://github.com/onlitest/scrinium');
  await expectSite(link(page, 'Onlitest per le scuole'), 'https://www.onlitest.it/scuole/');
  await expectSite(link(page, 'Compila il modulo sul sito'), USAGE_FORM);
  await expectReportSection(page);
}

async function expectVersion(page: Page): Promise<void> {
  const version = (await serverVersion()).replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  await expect(page.locator('body')).toContainText(new RegExp(`Versione:?\\s*${version}(?!\\w)`), {
    useInnerText: true,
  });
}

async function expectCard(page: Page): Promise<void> {
  await expect(card(page)).toBeVisible();
  await expect(
    card(page).getByRole('heading', { level: 2, name: CARD, exact: true }),
  ).toBeVisible();
  await expect(card(page)).toContainText(CARD_TEXT);
  await expect(link(card(page), 'Scopri di più')).toHaveAttribute('href', /^\/informazioni$/);
  await expectSite(link(card(page), 'Facci sapere che usi Scrinium'), USAGE_FORM);
  await expect(button(card(page), 'Non mostrare più')).toBeVisible();
  await expectLastAfter(h1(page), card(page));
}

/** The four panels in order, then the card; notices may come before them. */
async function expectPanels(page: Page, peopleLinks: [string, string][]): Promise<void> {
  for (const name of PANELS) {
    await expect(
      panel(page, name).getByRole('heading', { level: 2, name, exact: true }),
    ).toBeVisible();
  }
  // The card is drawn a moment after the panels.
  await expect
    .poll(async () => {
      const all = await page.getByRole('heading', { level: 2 }).allTextContents();
      const titles = all.map((t) => t.trim());
      return titles.slice(titles.indexOf(SCHOOL_PANEL));
    })
    .toEqual([...PANELS, CARD]);

  const school = panel(page, SCHOOL_PANEL);
  await expect(school).toContainText(SCHOOL.name);
  // The spec does not say in which case the code is shown.
  await expect(school).toContainText(SCHOOL.code, { ignoreCase: true });
  await expect(school).toContainText(
    new RegExp(`Anno scolastico:?\\s*${currentSchoolYearLabel()}(?!\\d)`),
  );
  await expect(school).not.toContainText('Nessun anno scolastico aperto.');
  // The sheet was verified during the first run.
  await expect(school).not.toContainText('non è ancora stato verificato');

  const links: Record<string, [string, string][]> = {
    [SCHOOL_PANEL]: [],
    [PEOPLE_PANEL]: peopleLinks,
    'Iniziative IA': [['Vai alle iniziative IA e alle credenziali', '/iniziative']],
    'Ricerca pseudonimo': [['Risali allo studente da un nome utente IA', '/ricerca']],
  };
  for (const [name, expected] of Object.entries(links)) {
    await expect(panel(page, name).getByRole('link')).toHaveCount(expected.length);
    for (const [text, href] of expected) {
      await expect(link(panel(page, name), text)).toHaveAttribute('href', href);
    }
  }
}

interface Box {
  x: number;
  y: number;
  width: number;
  height: number;
}
const bottom = (box: Box) => box.y + box.height;

async function boxOf(target: Locator): Promise<Box> {
  const box = await target.boundingBox();
  expect(box, 'the element has a box').not.toBeNull();
  return box!;
}

const panelBoxes = (page: Page) => Promise.all(PANELS.map((name) => boxOf(panel(page, name))));

/** Distance from the lowest panel to the card; negative when they overlap. */
async function gapAboveCard(page: Page): Promise<number> {
  const panels = await panelBoxes(page);
  return (await boxOf(card(page))).y - Math.max(...panels.map(bottom));
}

/**
 * Scrolls whatever scrolls the card (the document or a container) to one end,
 * and returns how many pixels it can scroll.
 */
async function scrollPage(page: Page, to: 'top' | 'end'): Promise<number> {
  return card(page).evaluate((el, end) => {
    const root = document.scrollingElement!;
    let range = 0;
    for (let e = el.parentElement; e; e = e.parentElement) {
      if (e !== root && !/auto|scroll/.test(getComputedStyle(e).overflowY)) continue;
      range = Math.max(range, e.scrollHeight - e.clientHeight);
      e.scrollTop = end ? e.scrollHeight : 0;
    }
    return range;
  }, to === 'end');
}

/** Runs `check` on the dashboard in a window of that size, then restores the window. */
async function inWindow(
  page: Page,
  size: { width: number; height: number },
  check: () => Promise<void>,
): Promise<void> {
  const viewport = page.viewportSize()!;
  await page.setViewportSize(size);
  try {
    await scrollPage(page, 'top');
    // The layout may take a moment to settle after the resize.
    await expect(check).toPass({ timeout: 10_000 });
  } finally {
    await page.setViewportSize(viewport);
  }
}

/** Not on the dashboard, neither now nor when coming back to it. */
async function expectNoCard(page: Page): Promise<void> {
  await expect(h1(page)).toBeVisible();
  await expect(card(page)).toHaveCount(0);
  await openSection(page, 'Studenti e classi');
  await openDashboard(page);
  await expect(card(page)).toHaveCount(0);
}

// ---------- signature and page ----------

test('the signature closes the side bar, on one line', async () => {
  await expect(signature(ds)).toHaveAttribute('href', /^\/informazioni$/);
  const viewport = ds.viewportSize()!;
  try {
    // The side bar is beside the page from 48rem up: there it is at its narrowest.
    for (const width of [viewport.width, 1024, 768]) {
      await ds.setViewportSize({ width, height: 900 });
      await expect(signature(ds)).toBeVisible();
      expect(await lineCount(signature(ds)), `lines at ${width} px`).toBe(1);
      const cut = await signature(ds).evaluate((el) => el.scrollWidth - el.clientWidth);
      expect(cut, `text cut at ${width} px`).toBeLessThanOrEqual(1);
      const logout = (await button(ds, LOGOUT).boundingBox())!;
      const box = (await signature(ds).boundingBox())!;
      expect(box.y, 'under the logout').toBeGreaterThanOrEqual(logout.y + logout.height - 1);
      await expectLastAfter(button(ds, LOGOUT), signature(ds));
    }
  } finally {
    await ds.setViewportSize(viewport);
  }
  await expect(signature(ds).locator('img, svg')).toHaveCount(0);
});

test('the principal reads who develops the program and its version', async () => {
  await signature(ds).click();
  await expectAboutPage(ds);
  await expectAboutContent(ds, DS);
  await expectVersion(ds);
});

test('the page has no accessibility violations', async () => {
  await expectAccessible(ds, 'informazioni');
});

test('the signature is not printed', async () => {
  await expect(signature(ds)).toBeVisible();
  await ds.emulateMedia({ media: 'print' });
  try {
    await expect(signature(ds)).toBeHidden();
  } finally {
    await ds.emulateMedia({ media: null });
  }
  await expect(signature(ds)).toBeVisible();
});

test('the logo in the side bar leads to the dashboard, with the keys still unlocked', async () => {
  await signature(ds).click();
  await expectAboutPage(ds);
  await link(ds, LOGO).click();
  await expect(ds).toHaveURL(/\/dashboard$/);
  await expect(ds).toHaveTitle('Dashboard · Scrinium');
  // Loading the page again would lock the keys and ask for the password.
  await expect(panel(ds, SCHOOL_PANEL)).toBeVisible();
  await expect(ds.getByRole('heading', { level: 1, name: 'Sblocca le chiavi' })).toHaveCount(0);
  await expectShell(ds);
});

test('without the answer of the server only the version is missing', async () => {
  const health = (url: URL) => url.pathname === '/api/v1/health';
  await ds.route(health, (route) =>
    route.fulfill({
      status: 503,
      contentType: 'application/json',
      body: JSON.stringify({ error: { code: 'db_unavailable', message: 'x' } }),
    }),
  );
  try {
    const failed = ds.waitForResponse((r) => health(new URL(r.url())));
    await loadAboutPage(ds, DS);
    expect((await failed).status()).toBe(503);
    await expectAboutContent(ds, DS);
    await expect(ds.getByText(/Versione/)).toHaveCount(0);
  } finally {
    await ds.unroute(health);
  }
  await loadAboutPage(ds, DS);
  await expectVersion(ds);
});

test('a teacher reads the page, also while waiting for the keys', async () => {
  const code = await invite(ds, TEACHER, 'Docente');
  await teacher.goto('/attiva');
  await submitActivationCode(teacher, code);
  await teacher.getByLabel('Username', { exact: true }).fill(TEACHER.username);
  await finishActivation(teacher, TEACHER);
  await submitLoginAs(teacher, TEACHER);
  const waiting = teacher.getByRole('heading', { level: 1, name: 'In attesa delle chiavi' });
  await expect(waiting).toBeVisible();

  await loadAboutPage(teacher, TEACHER);
  await expectAboutContent(teacher, TEACHER);
  await expectVersion(teacher);

  // The list is read again after the activation.
  await openSection(ds, 'Studenti e classi');
  await openSection(ds, 'Utenti');
  await button(staffRow(ds, TEACHER), 'Consegna le chiavi').click();
  const deliver = ds.getByRole('dialog', { name: /^Consegna le chiavi a / });
  await deliver.getByRole('checkbox').check();
  await button(deliver, 'Consegna').click();
  await expect(deliver).toBeHidden();
  await expect(staffRow(ds, TEACHER)).toContainText('Consegnato');

  await teacher.goto('/dashboard');
  await unlock(teacher, TEACHER.password);
  await expectShell(teacher);
  await signature(teacher).click();
  await expectAboutPage(teacher);
  await expectAboutContent(teacher, TEACHER);
  await expectVersion(teacher);
});

// ---------- card of the dashboard ----------

test('the card closes the dashboard of the principal and of a teacher', async () => {
  for (const page of [ds, teacher]) {
    await openDashboard(page);
    await expectCard(page);
  }
  await link(card(teacher), 'Scopri di più').click();
  await expectAboutPage(teacher);
});

test('the panels of the principal lead to the students and to the teachers', async () => {
  await openDashboard(ds);
  await expectPanels(ds, [
    ["Vai all'elenco di studenti e classi", '/studenti'],
    [TEACHERS_LINK, '/utenti'],
  ]);
  await link(panel(ds, PEOPLE_PANEL), TEACHERS_LINK).click();
  await expect(ds).toHaveURL(/\/utenti$/);
  await expect(ds.getByRole('heading', { level: 1, name: 'Utenti', exact: true })).toBeVisible();
  await openDashboard(ds);
});

test('a teacher has the same panels, without the link to the teachers', async () => {
  await openDashboard(teacher);
  await expectPanels(teacher, [["Vai all'elenco di studenti e classi", '/studenti']]);
  await expect(link(teacher, TEACHERS_LINK)).toHaveCount(0);
});

test('the panels are on two columns, or on one in a narrow window', async () => {
  await inWindow(teacher, { width: 1280, height: 900 }, async () => {
    const [first, second, third, fourth] = await panelBoxes(teacher);
    for (const [left, right] of [
      [first, second],
      [third, fourth],
    ]) {
      expect(Math.abs(left.y - right.y), 'same row').toBeLessThanOrEqual(1);
      expect(right.x, 'side by side').toBeGreaterThanOrEqual(left.x + left.width);
    }
    expect(Math.abs(first.x - third.x), 'left column').toBeLessThanOrEqual(1);
    expect(Math.abs(second.x - fourth.x), 'right column').toBeLessThanOrEqual(1);
    expect(third.y, 'second row').toBeGreaterThanOrEqual(Math.max(bottom(first), bottom(second)));
  });
  await inWindow(teacher, { width: 375, height: 900 }, async () => {
    const boxes = await panelBoxes(teacher);
    boxes.slice(1).forEach((box, i) => {
      expect(Math.abs(box.x - boxes[i].x), 'one column').toBeLessThanOrEqual(1);
      expect(box.y, 'one under the other').toBeGreaterThanOrEqual(bottom(boxes[i]));
    });
  });
});

test('in a tall window the card stays at the bottom and the page does not scroll', async () => {
  const height = 1400;
  await inWindow(teacher, { width: 1280, height }, async () => {
    const margin = height - bottom(await boxOf(card(teacher)));
    expect(Math.abs(margin - 32), `margin of ${margin} px, not 2rem`).toBeLessThanOrEqual(2);
    expect(await gapAboveCard(teacher)).toBeGreaterThan(0);
    expect(await scrollPage(teacher, 'top'), 'pixels to scroll').toBeLessThanOrEqual(1);
  });
});

test('in a short window the card follows the panels and is reached by scrolling', async () => {
  // Short enough for the content not to fit, whatever the exact size of the panels.
  const height = 400;
  await inWindow(teacher, { width: 1280, height }, async () => {
    expect(await scrollPage(teacher, 'top'), 'pixels to scroll').toBeGreaterThan(1);
    const before = await boxOf(card(teacher));
    const gap = await gapAboveCard(teacher);
    expect(gap, 'no overlap').toBeGreaterThan(0);
    expect(bottom(before), 'beyond the bottom of the window').toBeGreaterThan(height);

    await scrollPage(teacher, 'end');
    const after = await boxOf(card(teacher));
    expect(after.y, 'the card scrolls').toBeLessThan(before.y);
    expect(after.y, 'top in view').toBeGreaterThanOrEqual(0);
    expect(bottom(after), 'bottom in view').toBeLessThanOrEqual(height);
    // It moves with the panels: it is not pinned to the window.
    expect(Math.abs((await gapAboveCard(teacher)) - gap)).toBeLessThanOrEqual(1);
  });
});

test('in a narrow window the card follows the panels directly', async () => {
  await inWindow(teacher, { width: 700, height: 1400 }, async () => {
    const gap = await gapAboveCard(teacher);
    expect(gap, 'under the panels').toBeGreaterThan(0);
    expect(gap, 'about 1rem, at most 2rem').toBeLessThanOrEqual(32);
  });
});

test('«Non mostrare più» hides the card at once and moves the focus to the title', async () => {
  await button(card(ds), 'Non mostrare più').click();
  await expect(card(ds)).toHaveCount(0);
  await expect(h1(ds)).toBeFocused();
  await expectNoCard(ds);

  const saved = await ds.evaluate((key) => localStorage.getItem(key), CARD_KEY);
  const ids = JSON.parse(saved ?? 'null') as unknown[];
  expect(ids).toEqual([expect.any(String)]);
  for (const personal of [DS.username, DS.lastName, DS.firstName]) {
    expect(saved!.toLowerCase()).not.toContain(personal.toLowerCase());
  }
});

test('on the same browser the card is hidden for that user only, also after a new login', async () => {
  await logOut(ds);
  await logIn(ds, TEACHER);
  await expectCard(ds);

  await logOut(ds);
  await logIn(ds, DS);
  await expectNoCard(ds);
});

// ---------- delivery slips ----------

test('the printed delivery slips do not name Onlitest', async () => {
  await importStudents(ds, currentSchoolYearLabel(), [STUDENT]);
  await createInitiative(ds, INITIATIVE, 'tut-');
  const student = fullName(STUDENT);
  await generateCredentials(ds, [student]);
  await ds.getByRole('row').filter({ hasText: student }).getByRole('checkbox').check();
  await button(ds, 'Stampa tagliandi (1)').click();
  await confirmAction(ds, CONFIRM.print(1));
  const preview = ds.getByRole('heading', { level: 2, name: 'Tagliandi da consegnare' });
  await stepUpIfAsked(ds, preview.waitFor({ timeout: 120_000 }), DS);

  await withPrintLayout(ds, async () => {
    await expect(slips(ds)).toHaveCount(1);
    await expect(slips(ds)).toBeVisible();
    await expect(signature(ds)).toBeHidden();
    await expect(ds.locator('body')).not.toContainText(/onlitest/i, { useInnerText: true });
  });
  await button(ds, 'Chiudi').click();
});

// ---------- network ----------

test('no page has asked anything outside the origin', () => {
  expect(outside).toEqual([]);
});

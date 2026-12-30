import { expect, test, type Page, type Response } from '@playwright/test';
import {
  expectShell,
  loginAsPrincipal,
  nextTotp,
  requireTotpSecret,
  submitLogin,
  unlock,
} from './helpers/app';
import { WRONG_CHECKSUM_WORDS, pasteWords, wordField, wordGroup } from './helpers/recovery';
import { requiredNote } from './helpers/required';

/**
 * Login with the embedded OP, logout, and key unlock after a reload
 * (docs/specs/fetta-1.md §6 «Login», «Sblocco», «Struttura»). The session is a
 * bearer token kept in sessionStorage (`scrinium.session`): no cookies at all
 * (§3.2, §3.4, §5 «Servizi con stato»). Way back to the login from the first step
 * of `/attiva` (docs/specs/fetta-3.md §6) and `/recupero` (docs/specs/fetta-4.md §8.3);
 * the later steps need an activation code or the recovery sheet and are not covered here.
 */
test.describe.configure({ mode: 'serial' });

const TOKEN_KEY = 'scrinium.session';

/** Records every response of the page that tries to set a cookie. */
function watchSetCookie(page: Page): () => Promise<string[]> {
  const pending: Promise<string | null>[] = [];
  page.on('response', (res: Response) => {
    pending.push(
      res
        .headerValue('set-cookie')
        .then((v) => (v ? `${res.request().method()} ${res.url()} → ${v}` : null))
        .catch(() => null),
    );
  });
  return async () => (await Promise.all(pending)).filter((v): v is string => v !== null);
}

/** Records how same-origin API requests authenticate. */
function watchAuth(page: Page): { bearer: string[]; cookie: string[] } {
  const seen = { bearer: [] as string[], cookie: [] as string[] };
  page.on('request', async (req) => {
    const u = new URL(req.url());
    if (!/^\/(api\/v1|auth)\//.test(u.pathname)) return;
    const h = await req.allHeaders();
    if (h['authorization']) seen.bearer.push(`${u.pathname} ${h['authorization'].split(' ')[0]}`);
    if (h['cookie']) seen.cookie.push(`${u.pathname} ${h['cookie']}`);
  });
  return seen;
}

const storedToken = (page: Page) =>
  page.evaluate(
    (k) => ({ session: sessionStorage.getItem(k), local: localStorage.getItem(k) }),
    TOKEN_KEY,
  );

/** Follows a link of the login page to the first step of a page without session. */
async function openFromLogin(page: Page, link: string, url: RegExp, title: string): Promise<void> {
  await page.getByRole('link', { name: link, exact: true }).click();
  await expect(page).toHaveURL(url);
  await expect(page.getByRole('heading', { level: 1, name: title, exact: true })).toBeVisible();
}

async function backToLogin(page: Page): Promise<void> {
  await page.getByRole('button', { name: "Torna all'accesso", exact: true }).click();
  await expect(page).toHaveURL(/\/login\?auth_request=/);
  await expect(page.getByRole('heading', { level: 1, name: 'Accedi', exact: true })).toBeVisible();
}

test('logout, wrong credentials, login without retyping the password, unlock after reload', async ({
  page,
}) => {
  const setCookies = watchSetCookie(page);
  const auth = watchAuth(page);
  await loginAsPrincipal(page);

  // The session is a bearer token in sessionStorage; no cookie is ever set.
  const afterLogin = await storedToken(page);
  expect(afterLogin.session, 'token in sessionStorage').toBeTruthy();
  expect(afterLogin.local, 'token never in localStorage').toBeNull();
  expect(await page.evaluate(() => document.cookie)).toBe('');
  expect(await page.context().cookies()).toEqual([]);
  expect(await page.evaluate(() => JSON.stringify(localStorage))).not.toContain(
    afterLogin.session!,
  );
  await expect.poll(() => auth.bearer.some((b) => b.endsWith(' Bearer'))).toBe(true);

  // Logout closes the session, forgets the token and locks the keys.
  const logout = page.waitForResponse(
    (r) => r.request().method() === 'POST' && new URL(r.url()).pathname === '/auth/logout',
  );
  await page.getByRole('button', { name: 'Esci e richiudi le chiavi', exact: true }).click();
  expect((await logout).status()).toBe(204);
  await expect(page.getByRole('navigation', { name: 'Sezioni' })).toHaveCount(0);
  await expect.poll(async () => (await storedToken(page)).session).toBeNull();
  await page.goto('/');
  await expect(page).toHaveURL(/\/login\?auth_request=/);

  // Everything is needed to log in: no asterisks to explain.
  await expect(page.getByLabel('Username', { exact: true })).toBeVisible();
  await expect(requiredNote(page)).toHaveCount(0);
  await expect(page.locator('[aria-required]')).toHaveCount(0);
  await page.getByRole('button', { name: 'Accedi', exact: true }).click();
  await expect(page.getByText('Compila username, password e codice a 6 cifre')).toBeVisible();

  // Wrong password → generic error; the TOTP window is not consumed by a failed attempt.
  const secret = requireTotpSecret();
  await submitLogin(page, {
    password: 'password sbagliata di prova',
    totpCode: await nextTotp(secret, false),
  });
  await expect(page.getByRole('alert')).toContainText(
    'Credenziali non valide. Se hai già usato questo codice, aspetta 30 secondi e inserisci quello nuovo.',
  );
  await expect(page.getByRole('navigation', { name: 'Sezioni' })).toHaveCount(0);

  // «Torna all'accesso» leaves /attiva and /recupero, and what was typed there is dropped.
  const openActivation = () =>
    openFromLogin(page, 'Ho un codice di attivazione', /\/attiva/, 'Attiva il tuo account');
  const activationCode = page.getByLabel('Codice di attivazione', { exact: true });
  await openActivation();
  await activationCode.fill('ABCD');
  await backToLogin(page);
  await openActivation();
  await expect(activationCode).toHaveValue('');
  await backToLogin(page);

  const openRecovery = () =>
    openFromLogin(page, 'Non riesci a entrare?', /\/recupero/, 'Usa il foglio di recupero');
  const sheet = wordGroup(page, 'Chiave di recupero');
  await openRecovery();
  await pasteWords(sheet, WRONG_CHECKSUM_WORDS);
  await backToLogin(page);
  await openRecovery();
  for (let n = 1; n <= 24; n++) await expect(wordField(sheet, n)).toHaveValue('');
  await backToLogin(page);

  // Correct login, on the page reached with «Torna all'accesso»:
  // lands in the app with the keys already unlocked (no /sblocca).
  await submitLogin(page);
  await expectShell(page);
  await expect(page).not.toHaveURL(/\/sblocca/);
  await page
    .getByRole('navigation', { name: 'Sezioni' })
    .getByRole('link', { name: 'Studenti e classi', exact: true })
    .click();
  await expect(page).toHaveURL(/\/studenti/);
  await expect(page.getByRole('heading', { level: 1, name: 'Studenti e classi' })).toBeVisible();

  // A reload keeps the session (token in this tab's sessionStorage) but wipes the in-memory keys.
  await page.reload();
  await expect(page).toHaveURL(/\/sblocca/);
  await expect(page.getByRole('heading', { level: 1, name: 'Sblocca le chiavi' })).toBeVisible();
  expect((await storedToken(page)).session).toBeTruthy();

  await unlock(page, 'non è la mia password davvero');
  await expect(page.getByRole('alert')).toContainText('Password errata');
  await expect(page).toHaveURL(/\/sblocca/);

  await unlock(page);
  await expectShell(page);
  await expect(page).not.toHaveURL(/\/sblocca/);

  // The token belongs to this tab only: a new tab of the same browser starts at the login.
  const tab = await page.context().newPage();
  await tab.goto('/dashboard');
  await expect(tab).toHaveURL(/\/login\?auth_request=/);
  await expect(tab.getByRole('heading', { level: 1, name: 'Accedi' })).toBeVisible();
  expect((await storedToken(tab)).session).toBeNull();
  await tab.close();
  // The original tab is still logged in.
  await page.reload();
  await expect(page).toHaveURL(/\/sblocca/);

  expect(await page.evaluate(() => document.cookie)).toBe('');
  expect(await page.context().cookies()).toEqual([]);
  expect(await setCookies(), 'responses setting cookies').toEqual([]);
  expect(auth.cookie, 'requests carrying cookies').toEqual([]);
});

test('a new browser context without the token lands on the login page', async ({ browser }) => {
  const context = await browser.newContext();
  const page = await context.newPage();
  const setCookies = watchSetCookie(page);
  for (const path of ['/dashboard', '/studenti', '/sblocca']) {
    await page.goto(path);
    await expect(page).toHaveURL(/\/login\?auth_request=/);
    await expect(page.getByRole('heading', { level: 1, name: 'Accedi' })).toBeVisible();
  }
  // A cookie named like the old session does not authenticate.
  await context.addCookies([{ name: 'scrinium_session', value: 'forged', url: page.url() }]);
  await page.goto('/dashboard');
  await expect(page).toHaveURL(/\/login\?auth_request=/);
  expect(await setCookies()).toEqual([]);
  await context.close();
});

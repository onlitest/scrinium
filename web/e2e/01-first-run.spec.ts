import { expect, test } from '@playwright/test';
import {
  PRINCIPAL,
  SCHOOL,
  currentSchoolYearLabel,
  expectShell,
  nextTotp,
  submitLogin,
  writeState,
} from './helpers/app';
import { SECOND_FACTOR, readSheetWords } from './helpers/recovery';
import { expectRequiredFields } from './helpers/required';

/**
 * First run (US-02, US-03, US-05, US-09, US-10) — docs/specs/fetta-1.md §6 «Primo avvio».
 * One continuous flow on a fresh server: it creates the school and the principal
 * used by the following spec files.
 */
test.describe.configure({ mode: 'serial' });

const TOTP_INSTRUCTIONS = [
  "Apri sul telefono un'app di autenticazione. Se non ne hai una, scaricala dallo store del telefono: per esempio Google Authenticator, Microsoft Authenticator o FreeOTP.",
  "Dall'app, aggiungi un account e inquadra il codice QR. Se non riesci, scrivi a mano la chiave segreta.",
  "Scrivi qui sotto il codice a 6 cifre che l'app mostra.",
];
const CAMERA_ADVICE =
  "Inquadra il codice dall'app, non dalla fotocamera del telefono: potresti non ritrovare più i codici. L'app ti servirà a ogni accesso.";

/** Passwords that break a rule, with the text of the strength indicator. */
const REFUSED_PASSWORDS = [
  ['corta', 'Troppo corta'],
  // 13 characters with everything else.
  ['Tredici car 1', 'Troppo corta'],
  // 14 as typed, 13 after NFC.
  ['Tredici ca\u0300ra1', 'Troppo corta'],
  ['cavallo azzurro 26', 'Manca una maiuscola'],
  ['CAVALLO AZZURRO 26', 'Manca una minuscola'],
  ['Cavallo azzurro mangia mele', 'Manca un numero'],
  ['cavallo azzurro mangia mele', 'Manca una maiuscola e un numero'],
  ['1234 5678 9012 3456', 'Manca una maiuscola e una minuscola'],
  ['CAVALLO AZZURRO', 'Manca una minuscola e un numero'],
  ['-- ?! -- ?! -- ?!', 'Manca una maiuscola, una minuscola e un numero'],
] as const;
const ACCEPTED_PASSWORDS = [
  ['Cavallo-azzurro-2026', 'Accettabile'],
  // Accented letters count, symbols and spaces are not required.
  ['ÀÈÌÒÙàèìòù2026', 'Accettabile'],
  [PRINCIPAL.password, 'Robusta'],
] as const;

test('first run: notice, school, account, TOTP, login, recovery sheet, ready', async ({ page }) => {
  const yearLabel = currentSchoolYearLabel();
  const next = page.getByRole('button', { name: 'Avanti', exact: true });
  const h1 = (name: string) => page.getByRole('heading', { level: 1, name, exact: true });

  // Unconfigured school → wizard.
  await page.goto('/');
  await expect(page).toHaveURL(/\/primo-avvio/);

  // Step 1 · «Prima di iniziare» (US-03): the notice must be acknowledged.
  await expect(h1('Prima di iniziare')).toBeVisible();
  const ack = page.getByLabel('Ho letto e compreso', { exact: true });
  await expect(ack).not.toBeChecked();
  await expect(next).toBeDisabled();
  await ack.check();
  await expect(next).toBeEnabled();
  await next.click();

  // Step 2 · «La scuola» (US-02).
  await expect(h1('La scuola')).toBeVisible();
  await expectRequiredFields(page, ['Codice meccanografico', 'Denominazione']);
  await page.getByLabel('Codice meccanografico', { exact: true }).fill(SCHOOL.code);
  await page.getByLabel('Denominazione', { exact: true }).fill(SCHOOL.name);
  await next.click();

  // Step 3 · «Il tuo account» (US-02, US-05).
  await expect(h1('Il tuo account')).toBeVisible();
  await expectRequiredFields(page, [
    'Cognome',
    'Nome',
    'Username',
    'Password',
    'Ripeti la password',
  ]);
  await expect(page.getByRole('textbox', { name: 'Cognome', exact: true })).toBeVisible();
  await page.getByLabel('Cognome', { exact: true }).fill(PRINCIPAL.lastName);
  await page.getByLabel('Nome', { exact: true }).fill(PRINCIPAL.firstName);
  await page.getByLabel('Username', { exact: true }).fill(PRINCIPAL.username);

  const pass = page.getByLabel('Password', { exact: true });
  const repeat = page.getByLabel('Ripeti la password', { exact: true });
  await expect(
    page.getByText(
      "Almeno 14 caratteri, con maiuscole, minuscole e numeri: è l'unica chiave dei dati, non si può reimpostare.",
    ),
  ).toBeVisible();
  for (const [value, indicator] of REFUSED_PASSWORDS) {
    await pass.fill(value);
    await repeat.fill(value);
    await expect(page.getByText(indicator, { exact: true }), `«${value}»`).toBeVisible();
    await expect(next, `«${value}»`).toBeDisabled();
  }
  for (const [value, indicator] of ACCEPTED_PASSWORDS) {
    await pass.fill(value);
    await repeat.fill(value);
    await expect(page.getByText(indicator, { exact: true }), `«${value}»`).toBeVisible();
    await expect(next, `«${value}»`).toBeEnabled();
  }

  // A mismatching repetition blocks the step.
  await repeat.fill(`${PRINCIPAL.password} x`);
  if (await next.isEnabled()) await next.click();
  await expect(h1('Il tuo account')).toBeVisible();
  await expect(h1(SECOND_FACTOR)).toHaveCount(0);

  await repeat.fill(PRINCIPAL.password);
  await expect(next).toBeEnabled();
  const totpResponse = page.waitForResponse(
    (r) =>
      r.request().method() === 'POST' &&
      /\/api\/v1\/activation\/[^/]+\/totp$/.test(new URL(r.url()).pathname),
  );
  await next.click();

  // Step 4 · second factor (US-05).
  await expect(h1(SECOND_FACTOR)).toBeVisible();
  const instructions = page.getByRole('list').filter({ hasText: TOTP_INSTRUCTIONS[0] });
  await expect(instructions).toHaveCount(1);
  expect(await instructions.evaluate((el) => el.tagName), 'numbered list').toBe('OL');
  await expect(instructions.getByRole('listitem')).toHaveText(TOTP_INSTRUCTIONS);
  await expect(page.getByText(CAMERA_ADVICE, { exact: true })).toBeVisible();

  // The otpauth URI (QR code) names the account with the chosen username (spec §3.3).
  const totpRes = await totpResponse;
  expect(totpRes.status()).toBe(200);
  const sentBody = totpRes.request().postDataJSON() as { username?: string } | null;
  expect(sentBody?.username?.trim().toLowerCase()).toBe(PRINCIPAL.username);
  const { otpauth_uri: otpauthUri } = (await totpRes.json()) as { otpauth_uri: string };
  const otpauth = new URL(otpauthUri);
  expect(otpauth.protocol).toBe('otpauth:');
  expect(otpauth.host).toBe('totp');
  expect(decodeURIComponent(otpauth.pathname.replace(/^\//, ''))).toBe(
    `Scrinium:${PRINCIPAL.username}`,
  );
  expect(otpauth.searchParams.get('issuer')).toBe('Scrinium');
  const secretEl = page.getByLabel('Chiave segreta TOTP', { exact: true });
  await expect(secretEl).toBeVisible();
  const rawSecret = (
    (await secretEl.textContent()) || (await secretEl.inputValue().catch(() => ''))
  ).trim();
  const secret = rawSecret.replace(/[\s-]/g, '').toUpperCase();
  expect(secret).toMatch(/^[A-Z2-7]{16,}=*$/);
  writeState({ totpSecret: secret, lastTotpStep: undefined });

  // A wrong code: the message says to wait for the next one.
  const totpField = page.getByLabel('Codice a 6 cifre', { exact: true });
  const right = await nextTotp(secret);
  await totpField.fill(right === '000000' ? '000001' : '000000');
  await page.getByRole('button', { name: 'Attiva', exact: true }).click();
  await expect(page.getByRole('alert')).toContainText(
    'Se hai già usato questo codice, aspetta 30 secondi e inserisci quello nuovo.',
  );

  await totpField.fill(right);
  await page.getByRole('button', { name: 'Attiva', exact: true }).click();
  await expect(page.getByText('Accedi per continuare')).toBeVisible();
  await page.getByRole('button', { name: 'Accedi', exact: true }).click();

  // Login through the embedded OP; the code must come from a new 30 s window.
  await submitLogin(page);

  // Step 5 · recovery sheet of the current year (US-09, US-10).
  await expect(page).toHaveURL(/\/primo-avvio/);
  await expect(h1(`Foglio di recupero dell'anno ${yearLabel}`)).toBeVisible();
  const yearField = page.getByLabel('Anno scolastico', { exact: true });
  await expect(yearField).toHaveValue(yearLabel);

  const generate = page.getByRole('button', { name: 'Genera il foglio', exact: true });
  await yearField.fill('2026-27');
  await yearField.blur();
  if (await generate.isEnabled()) await generate.click();
  await expect(page.getByText("Scrivi l'anno nella forma AAAA/AAAA")).toBeVisible();
  await expect(page.getByLabel('Codice di controllo del foglio', { exact: true })).toHaveCount(0);

  await yearField.fill(yearLabel);
  await expect(page.getByText("Scrivi l'anno nella forma AAAA/AAAA")).toHaveCount(0);
  await generate.click();

  // Sheet preview: 24 recovery words + 24 epoch words, and the check code.
  const checkEl = page.getByLabel('Codice di controllo del foglio', { exact: true });
  await expect(checkEl).toBeVisible({ timeout: 60_000 });
  await expect(page.getByRole('button', { name: 'Stampa il foglio', exact: true })).toBeVisible();

  const listSizes = await page
    .getByRole('list')
    .evaluateAll((lists) =>
      lists.map((l) => l.querySelectorAll(':scope > li, :scope > [role="listitem"]').length),
    );
  expect(listSizes.filter((n) => n === 24).length).toBeGreaterThanOrEqual(2);

  // Used by 08 (restore) and 09 (recovery).
  writeState(await readSheetWords(page));

  const shownCode = ((await checkEl.textContent()) ?? '').trim();
  expect(shownCode).toMatch(/^[0-9ABCDEFGHJKMNPQRSTVWXYZ]{4}-[0-9ABCDEFGHJKMNPQRSTVWXYZ]{4}$/);
  const code = shownCode.replace('-', '');

  // Wrong code: change the first character to another Crockford symbol.
  const wrong = (code[0] === '0' ? '1' : '0') + code.slice(1);
  const codeInput = page.getByLabel('Codice di controllo', { exact: true });
  await expect(codeInput).toHaveAccessibleDescription(
    '8 caratteri. Il trattino è facoltativo, maiuscole e minuscole sono uguali.',
  );
  const verify = page.getByRole('button', { name: 'Verifica', exact: true });
  await codeInput.fill(wrong);
  await verify.click();
  await expect(page.getByText('Il codice non corrisponde al foglio')).toBeVisible();

  // Right code, typed in lowercase with the dash; 07-backup-keys types it without.
  await codeInput.fill(`${code.slice(0, 4).toLowerCase()}-${code.slice(4).toLowerCase()}`);
  await verify.click();

  // Step 6 · «Tutto pronto».
  await expect(h1('Tutto pronto')).toBeVisible();
  await page.getByRole('link', { name: 'Vai alla dashboard', exact: true }).click();
  await expect(page).toHaveURL(/\/dashboard/);

  // Shell: navigation, user, current year (status shown only when not open).
  await expectShell(page);
  await expect(page.getByText(PRINCIPAL.displayName, { exact: true })).toBeVisible();
  await expect(page.getByText(yearLabel).first()).toBeVisible();
  await expect(
    page.getByText(new RegExp(`${yearLabel.replace('/', '\\/')}\\s*·\\s*aperto`, 'i')),
  ).toHaveCount(0);
  await expect(
    page.getByRole('button', { name: 'Esci e richiudi le chiavi', exact: true }),
  ).toBeVisible();
});

test('after setup the wizard is no longer reachable', async ({ page }) => {
  // No session in this fresh context: the configured app sends the user to the login page.
  await page.goto('/primo-avvio');
  await expect(page).toHaveURL(/\/login\?auth_request=/);
  await expect(page.getByRole('heading', { level: 1, name: 'Prima di iniziare' })).toHaveCount(0);
});

import { expect, test, type Locator, type Page } from '@playwright/test';
import {
  PRINCIPAL,
  expectShell,
  readState,
  requireTotpSecret,
  selectedOptionText,
} from './helpers/app';
import {
  SECOND_FACTOR,
  expectWordChecks,
  pasteWords,
  readTotpSecret,
  requireSheetWords,
  wordGroup,
} from './helpers/recovery';
import { openTab } from './helpers/tabs';
import {
  LASTING_TEACHER,
  StaffAccount,
  choosePassword,
  openInitiative,
  openSection,
  submitLoginAs,
} from './helpers/teachers';
import { totp } from './helpers/totp';

/**
 * Recovery of the access with the recovery sheet (US-34) — docs/specs/fetta-4.md §5, §8.3.
 * LAST file on the shared server: it changes the credentials of the principal, then replaces the
 * account with the one of a new principal. Uses the sheet made in 07.
 */
test.describe.configure({ mode: 'serial' });

/** The same principal, with the password and the phone chosen during the recovery. */
const OWNER = new StaffAccount(
  PRINCIPAL.lastName,
  PRINCIPAL.firstName,
  PRINCIPAL.username,
  'Treno rosso attraversa 9 colline e vigneti',
);
const SUCCESSOR = new StaffAccount(
  'Conti',
  'Andrea',
  'a.conti',
  'Biblioteca aperta sotto 5 portici antichi',
);
const OLD_PRINCIPAL = OWNER.fullName;
const OLD_OPTION = `${OLD_PRINCIPAL} (${PRINCIPAL.username})`;

const RESET = 'Recuperare il mio account';
const RESET_TEXT =
  'Hai perso la password o il telefono. Scegli una nuova password e registri un nuovo telefono. Username, iniziative e registro restano gli stessi. Nessun account viene revocato.';
const TAKEOVER = 'Subentrare come nuovo dirigente';
const TAKEOVER_TEXT =
  'Prendi servizio al posto di un altro DS. Crei un account tuo e quello del DS precedente viene revocato subito.';
const CONSEQUENCES_TITLE = `Che cosa succede all'account di ${OLD_PRINCIPAL}`;
const CONSEQUENCES = [
  'Viene revocato subito, appena completi il subentro.',
  'Non potrà più entrare e perde tutte le chiavi.',
  'Non si può annullare: per farlo rientrare servirà un nuovo invito.',
  'Il registro conserva le operazioni di entrambi, ciascuna con il suo nome.',
  'Studenti, iniziative, credenziali e docenti abilitati restano come sono.',
];
const NEW_SHEET_ADVICE =
  'Il foglio che hai usato è stato aperto: creane uno nuovo da «Backup e chiavi» e distruggi il vecchio.';
const UNKNOWN_SHEET = 'Questo foglio non è valido per nessun anno aperto.';

/** The recovered principal, then the successor. */
let owner: Page;
let successor: Page;

test.beforeAll(async ({ browser }) => {
  owner = await browser.newPage();
  successor = await browser.newPage();
});

test.afterAll(async () => {
  await owner?.close();
  await successor?.close();
});

// ---------- locators and small helpers ----------

const h1 = (page: Page, name: string) => page.getByRole('heading', { level: 1, name, exact: true });
const button = (scope: Page | Locator, name: string) =>
  scope.getByRole('button', { name, exact: true });
/** The explanation may be part of the label. */
const choice = (page: Page, name: string) =>
  page.getByRole('radio', { name: new RegExp(`^\\s*${name}`) });
const account = (page: Page, name: string) => page.getByRole('combobox', { name, exact: true });
const sheet = (page: Page) => wordGroup(page, 'Chiave di recupero');

/** From the login to the first step. */
async function openRecovery(page: Page): Promise<void> {
  await page.goto('/');
  await expect(page).toHaveURL(/\/login\?auth_request=/);
  await page.getByRole('link', { name: 'Non riesci a entrare?', exact: true }).click();
  await expect(page).toHaveURL(/\/recupero/);
  await expect(h1(page, 'Usa il foglio di recupero')).toBeVisible();
}

/** Types the current sheet and reaches the choice, whose explanations are both on screen. */
async function useSheet(page: Page): Promise<void> {
  await pasteWords(sheet(page), requireSheetWords().recoveryWords);
  await button(page, 'Avanti').click();
  await expect(h1(page, 'Che cosa devi fare?')).toBeVisible();
  await expectExplanations(page);
}

async function expectExplanations(page: Page): Promise<void> {
  await expect(choice(page, RESET)).toBeVisible();
  await expect(choice(page, TAKEOVER)).toBeVisible();
  await expect(page.getByText(RESET_TEXT)).toBeVisible();
  await expect(page.getByText(TAKEOVER_TEXT)).toBeVisible();
}

/** The box that explains what the takeover does to the account it replaces. */
async function expectConsequences(page: Page): Promise<void> {
  await expect(page.getByText(CONSEQUENCES_TITLE, { exact: true })).toBeVisible();
  const list = page.getByRole('list').filter({ hasText: CONSEQUENCES[0]! });
  await expect(list.getByRole('listitem')).toHaveText(CONSEQUENCES);
  for (const text of CONSEQUENCES) await expect(page.getByText(text)).toBeVisible();
}

async function expectNoConsequences(page: Page): Promise<void> {
  await expect(page.getByText(CONSEQUENCES_TITLE)).toHaveCount(0);
  await expect(page.getByText(CONSEQUENCES[0]!)).toHaveCount(0);
}

/** «Accedi» on the last step; the login leads to «Backup e chiavi». */
async function loginToBackup(page: Page, who: StaffAccount): Promise<void> {
  await submitLoginAs(page, who);
  await expect(page).toHaveURL(/\/backup$/);
  await expect(h1(page, 'Backup e chiavi')).toBeVisible();
  await expectShell(page);
}

async function expectStudentsAndInitiatives(page: Page): Promise<void> {
  await openSection(page, 'Studenti e classi');
  await expect(
    page.getByRole('heading', { level: 2, name: 'Tutti gli studenti · 127', exact: true }),
  ).toBeVisible();
  await expect(page.getByRole('link', { name: 'Bianchi Luca', exact: true })).toBeVisible();
  // The teacher enabled in 07 is still enabled.
  await openInitiative(page, 'Tutor di scienze');
  await openTab(page, 'Docenti');
  await expect(page.getByRole('row').filter({ hasText: LASTING_TEACHER.fullName })).toContainText(
    'Attiva',
  );
}

// ---------- sheet ----------

test('the sheet is checked word by word, and the replaced one is refused', async () => {
  await openRecovery(owner);
  await expect(
    owner.getByText(
      'Serve il foglio conservato in cassaforte. Lo può usare solo il dirigente. Se sei un docente, chiedi al dirigente un nuovo invito.',
    ),
  ).toBeVisible();
  await expectWordChecks(owner, sheet(owner));

  const { replacedRecoveryWords } = readState();
  expect(replacedRecoveryWords, 'saved by 07-backup-keys').toHaveLength(24);
  await pasteWords(sheet(owner), replacedRecoveryWords!);
  await button(owner, 'Avanti').click();
  await expect(owner.getByText(UNKNOWN_SHEET)).toBeVisible();
  await expect(h1(owner, 'Usa il foglio di recupero')).toBeVisible();
});

// ---------- the two choices ----------

test('the two choices are explained before anything happens', async () => {
  await useSheet(owner);

  await choice(owner, TAKEOVER).check();
  const replaced = account(owner, 'DS da sostituire');
  await expect(replaced).toBeVisible();
  expect(await selectedOptionText(replaced)).toBe(OLD_OPTION);
  await expect(account(owner, 'Il tuo account')).toHaveCount(0);
  await expectConsequences(owner);
  await expectExplanations(owner);

  // Recovering one's own account revokes nobody: no such box.
  await choice(owner, RESET).check();
  const own = account(owner, 'Il tuo account');
  await expect(own).toBeVisible();
  expect(await selectedOptionText(own)).toBe(OLD_OPTION);
  await expect(account(owner, 'DS da sostituire')).toHaveCount(0);
  await expectNoConsequences(owner);
  await expectExplanations(owner);
});

// ---------- reset ----------

test('the principal recovers the account with a new password and phone', async () => {
  await button(owner, 'Avanti').click();
  await expect(h1(owner, 'Il tuo account')).toBeVisible();
  // The name does not change; the username is shown and cannot be edited.
  for (const name of ['Cognome', 'Nome']) {
    await expect(owner.getByRole('textbox', { name, exact: true })).toHaveCount(0);
  }
  const username = owner.getByLabel('Username', { exact: true });
  await expect(username).toBeVisible();
  expect(
    await username.evaluate((el) =>
      ((el instanceof HTMLInputElement ? el.value : el.textContent) ?? '').trim(),
    ),
  ).toBe(PRINCIPAL.username);
  await expect(username.and(owner.locator('input:not([readonly]):not([disabled])'))).toHaveCount(0);
  // The rules of the first run.
  await owner.getByLabel('Password', { exact: true }).fill('treno rosso tra le colline');
  await expect(owner.getByText('Manca una maiuscola e un numero', { exact: true })).toBeVisible();
  await choosePassword(owner, OWNER.password);

  OWNER.setTotpSecret(await readTotpSecret(owner));
  // Nobody is revoked, so there is nothing to confirm.
  await expect(owner.getByRole('checkbox')).toHaveCount(0);
  await owner.getByLabel('Codice a 6 cifre', { exact: true }).fill(await OWNER.nextCode());
  await button(owner, "Recupera l'account").click();

  await expect(h1(owner, 'Accesso recuperato')).toBeVisible();
  await expect(owner.getByText(NEW_SHEET_ADVICE)).toBeVisible();
  await expect(owner.getByText(/è stato revocato/)).toHaveCount(0);
  await button(owner, 'Accedi').click();

  // The old password and the old phone no longer work.
  await expect(owner).toHaveURL(/\/login\?auth_request=/);
  await owner.getByLabel('Username', { exact: true }).fill(PRINCIPAL.username);
  await owner.getByLabel('Password', { exact: true }).fill(PRINCIPAL.password);
  await owner.getByLabel('Codice a 6 cifre', { exact: true }).fill(totp(requireTotpSecret()));
  await button(owner, 'Accedi').click();
  await expect(owner.getByRole('alert')).toContainText('Credenziali non valide');

  await loginToBackup(owner, OWNER);
  await expect(owner.getByText(PRINCIPAL.displayName, { exact: true })).toBeVisible();
  await expectStudentsAndInitiatives(owner);
});

// ---------- takeover ----------

test('a new principal takes over only after an explicit confirmation', async () => {
  const completions: string[] = [];
  successor.on('request', (req) => {
    if (/\/api\/v1\/recovery\/[^/]+\/complete$/.test(new URL(req.url()).pathname)) {
      completions.push(req.method());
    }
  });

  await openRecovery(successor);
  await useSheet(successor);
  await choice(successor, TAKEOVER).check();
  expect(await selectedOptionText(account(successor, 'DS da sostituire'))).toBe(OLD_OPTION);
  await expectConsequences(successor);
  await button(successor, 'Avanti').click();

  await expect(h1(successor, 'Il tuo account')).toBeVisible();
  await successor.getByLabel('Cognome', { exact: true }).fill(SUCCESSOR.lastName);
  await successor.getByLabel('Nome', { exact: true }).fill(SUCCESSOR.firstName);
  await successor.getByLabel('Username', { exact: true }).fill(SUCCESSOR.username);
  await choosePassword(successor, SUCCESSOR.password);

  SUCCESSOR.setTotpSecret(await readTotpSecret(successor));
  const code = successor.getByLabel('Codice a 6 cifre', { exact: true });
  const understood = successor.getByRole('checkbox', {
    name: `Ho capito: l'account di ${OLD_PRINCIPAL} viene revocato subito e non potrà più entrare`,
    exact: true,
  });
  const confirm = button(successor, `Subentra e revoca ${OLD_PRINCIPAL}`);
  await expect(button(successor, "Recupera l'account")).toHaveCount(0);
  await expect(understood).not.toBeChecked();

  // Without the checkbox nothing is sent, whether the button is disabled or reports it.
  await code.fill(await SUCCESSOR.nextCode());
  if (await confirm.isEnabled()) {
    await confirm.click();
    await expect(understood).toHaveAttribute('aria-invalid', 'true');
  }
  await expect(h1(successor, SECOND_FACTOR)).toBeVisible();
  expect(completions).toEqual([]);

  await understood.check();
  await confirm.click();
  await expect(h1(successor, 'Subentro completato')).toBeVisible();
  expect(completions).toEqual(['POST']);
  await expect(
    successor.getByText(`L'account di ${OLD_PRINCIPAL} è stato revocato.`),
  ).toBeVisible();
  await expect(successor.getByText(NEW_SHEET_ADVICE)).toBeVisible();
});

test('the replaced principal is out at once', async () => {
  // The session opened by the reset is over, and the right credentials no longer work.
  await owner.goto('/dashboard');
  await submitLoginAs(owner, OWNER);
  await expect(owner.getByRole('alert')).toContainText('Credenziali non valide');
  await expect(owner.getByRole('navigation', { name: 'Sezioni' })).toHaveCount(0);
});

test('the new principal finds everything as it was', async () => {
  await button(successor, 'Accedi').click();
  await loginToBackup(successor, SUCCESSOR);
  await expect(successor.getByText(`${SUCCESSOR.fullName} · DS`, { exact: true })).toBeVisible();
  // The replaced principal had every key: changing them is suggested.
  for (const name of ['Anagrafica degli studenti', 'Tutor di scienze']) {
    const row = successor.getByRole('row').filter({ hasText: name });
    await expect(row).toContainText(`Consigliata: revocato ${OLD_PRINCIPAL}`);
    await expect(button(row, 'Cambia chiave')).toBeEnabled();
  }

  await expectStudentsAndInitiatives(successor);
  await openSection(successor, 'Utenti');
  await expect(successor.getByRole('row').filter({ hasText: OLD_PRINCIPAL })).toContainText(
    'Revocato',
  );
  await expect(successor.getByRole('row').filter({ hasText: SUCCESSOR.fullName })).toContainText(
    'Attivo',
  );
});

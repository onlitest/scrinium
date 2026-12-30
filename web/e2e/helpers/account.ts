import { expect, type Locator, type Page } from '@playwright/test';
import type { Confirmation } from './confirmations';
import { itDate } from './initiatives';
import { readTotpSecret } from './recovery';
import { openTab } from './tabs';
import {
  StaffAccount,
  choosePassword,
  openInitiative,
  openSection,
  readFingerprint,
  takeActivationCode,
} from './teachers';

/** «Il tuo account», reactivation of a teacher, grants without a key (docs/specs/fetta-6.md §5). */

/** A staff account whose password changes during the tests. */
export class ChangingAccount extends StaffAccount {
  setPassword(password: string): void {
    (this as { password: string }).password = password;
  }
}

const button = (scope: Page | Locator, name: string) =>
  scope.getByRole('button', { name, exact: true });

// ---------- /account ----------

export const ACCOUNT_PAGE = 'Il tuo account';

export const ACCOUNT_ERRORS = {
  tooShort: 'La nuova password deve avere almeno 14 caratteri.',
  incomplete: 'Nella nuova password manca una maiuscola e un numero.',
  different: 'Le due password non coincidono.',
  same: 'La nuova password è uguale a quella attuale.',
  refused:
    'Password attuale o codice non validi. Se hai già usato questo codice, aspetta 30 secondi e inserisci quello nuovo.',
} as const;

export const NEW_PASSWORD_HINT =
  'Almeno 14 caratteri, con maiuscole, minuscole e numeri: meglio più parole.';
export const CHANGED = 'Password cambiata.';
export const BACKUP_NOTE =
  'I backup fatti finora si aprono ancora con la password precedente. Se temi che qualcuno la conosca, fanne uno nuovo e cancella quelli vecchi.';
export const TEACHER_NOTE =
  'Se temi che qualcuno conoscesse la password precedente, avvisa il dirigente.';

export const accountForm = (page: Page) => ({
  current: page.getByLabel('Password attuale', { exact: true }),
  next: page.getByLabel('Nuova password', { exact: true }),
  repeat: page.getByLabel('Ripeti la nuova password', { exact: true }),
  code: page.getByLabel('Codice a 6 cifre', { exact: true }),
});

/** The page is open and shows who the user is. */
export async function expectAccountPage(page: Page, who: StaffAccount): Promise<void> {
  await expect(page).toHaveURL(/\/account$/);
  await expect(
    page.getByRole('heading', { level: 1, name: ACCOUNT_PAGE, exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { level: 2, name: 'Cambia la password', exact: true }),
  ).toBeVisible();
  await expect(page.locator('body')).toContainText(who.fullName);
  await expect(page.locator('body')).toContainText(who.username);
}

/** Opens the page from the name of the user in the side bar. */
export async function openAccount(page: Page, who: StaffAccount): Promise<void> {
  await page.getByRole('link', { name: `${ACCOUNT_PAGE}: ${who.fullName}`, exact: true }).click();
  await expectAccountPage(page, who);
}

/** Fills the form and submits it; `repeat` is `next` unless given. */
export async function submitPasswordChange(
  page: Page,
  values: { current: string; next: string; repeat?: string; code: string },
): Promise<void> {
  const form = accountForm(page);
  await form.current.fill(values.current);
  await form.next.fill(values.next);
  await form.repeat.fill(values.repeat ?? values.next);
  await form.code.fill(values.code);
  await button(page, 'Cambia la password').click();
}

/** The change went through: message, empty fields, no dialog. */
export async function expectPasswordChanged(page: Page): Promise<void> {
  await expect(page.getByRole('status').filter({ hasText: CHANGED })).toBeVisible();
  for (const field of Object.values(accountForm(page))) await expect(field).toHaveValue('');
  await expect(page.getByRole('alert').filter({ hasText: /password/i })).toHaveCount(0);
  await expect(page.getByRole('dialog')).toHaveCount(0);
}

/** Fills and submits the login page with the given password and code. */
export async function submitLoginWith(
  page: Page,
  who: StaffAccount,
  password: string,
  code: string,
): Promise<void> {
  await expect(page).toHaveURL(/\/login\?auth_request=/);
  await page.getByLabel('Username', { exact: true }).fill(who.username);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByLabel('Codice a 6 cifre', { exact: true }).fill(code);
  await button(page, 'Accedi').click();
}

export async function expectLoginRefused(page: Page): Promise<void> {
  await expect(page.getByRole('alert')).toContainText(
    'Credenziali non valide. Se hai già usato questo codice, aspetta 30 secondi e inserisci quello nuovo.',
  );
  await expect(page.getByRole('navigation', { name: 'Sezioni' })).toHaveCount(0);
}

// ---------- /utenti ----------

export const FORGOTTEN = 'Password dimenticata';
export const REACTIVATING = 'In riattivazione';

export const REACTIVATE = (teacher: string): Confirmation => ({
  title: "Riattiva l'account",
  text: `${teacher} non potrà più accedere con le vecchie credenziali e le sue chiavi non saranno recuperabili. Con il nuovo codice sceglierà una nuova password e un nuovo secondo fattore; poi dovrai riconsegnare le chiavi. Le abilitazioni restano.`,
  confirm: 'Crea il codice',
});

export const staffRow = (page: Page, who: StaffAccount): Locator =>
  page
    .getByRole('table')
    .filter({ has: page.getByRole('columnheader', { name: 'Accesso ai dati', exact: true }) })
    .getByRole('row')
    .filter({ hasText: who.fullName });

/** Opens «Utenti», leaving it first so that the list is read again. */
export async function reopenStaff(page: Page): Promise<void> {
  await openSection(page, 'Studenti e classi');
  await openSection(page, 'Utenti');
}

/** Invites someone from «Utenti» and returns the activation code. */
export async function invite(
  page: Page,
  who: StaffAccount,
  role: 'Docente' | 'Dirigente',
): Promise<string> {
  await openSection(page, 'Utenti');
  await button(page, 'Invita un utente').click();
  const dialog = page.getByRole('dialog', { name: 'Invita un utente', exact: true });
  await dialog.getByLabel('Cognome', { exact: true }).fill(who.lastName);
  await dialog.getByLabel('Nome', { exact: true }).fill(who.firstName);
  await dialog.getByRole('combobox', { name: 'Ruolo', exact: true }).selectOption({ label: role });
  await button(dialog, 'Invita').click();
  return takeActivationCode(page);
}

// ---------- /attiva ----------

/** Types the activation code on the first step. */
export async function submitActivationCode(page: Page, code: string): Promise<void> {
  await page.getByLabel('Codice di attivazione', { exact: true }).fill(code);
  await button(page, 'Avanti').click();
}

/** The user name of a reactivation is shown and cannot be changed: a read-only field or plain text. */
export async function expectFixedUsername(page: Page, username: string): Promise<void> {
  await expect(
    page.getByRole('heading', { level: 1, name: ACCOUNT_PAGE, exact: true }),
  ).toBeVisible();
  const field = page.getByRole('textbox', { name: 'Username', exact: true });
  const text = page.getByText(username, { exact: true });
  await expect(field.or(text).first()).toBeVisible();
  if ((await field.count()) > 0) {
    await expect(field).toHaveValue(username);
    await expect(field).not.toBeEditable();
  }
}

/**
 * From the password to «Account attivato», with a new second factor; the user
 * name must be there already. Returns the fingerprint and ends on the login.
 */
export async function finishActivation(page: Page, who: StaffAccount): Promise<string> {
  await choosePassword(page, who.password);
  who.setTotpSecret(await readTotpSecret(page));
  await page.getByLabel('Codice a 6 cifre', { exact: true }).fill(await who.nextCode());
  await button(page, 'Attiva').click();
  await expect(
    page.getByRole('heading', { level: 1, name: 'Account attivato', exact: true }),
  ).toBeVisible();
  const fingerprint = await readFingerprint(
    page.getByLabel('Impronta della tua chiave', { exact: true }),
  );
  await button(page, 'Accedi').click();
  await expect(page).toHaveURL(/\/login\?auth_request=/);
  return fingerprint;
}

// ---------- grants ----------

export const KEY_MISSING = 'Chiave da riconsegnare';

/** Enables a teacher who has the keys, for the default period. */
export async function enableTeacher(
  page: Page,
  initiative: string,
  who: StaffAccount,
): Promise<void> {
  await openInitiative(page, initiative);
  await openTab(page, 'Docenti');
  await button(page, 'Abilita un docente').click();
  const dialog = page.getByRole('dialog', { name: 'Abilita un docente', exact: true });
  await dialog
    .getByRole('combobox', { name: 'Docente', exact: true })
    .selectOption({ label: who.fullName });
  await button(dialog, 'Abilita').click();
  await expect(dialog).toBeHidden();
}

/** Period and state of a teacher in the «Docenti» tab of the initiative. */
export async function expectGrant(
  page: Page,
  initiative: string,
  who: StaffAccount,
  [from, to]: [string, string],
  state: string,
): Promise<void> {
  await openInitiative(page, initiative);
  await openTab(page, 'Docenti');
  const row = page
    .getByRole('table')
    .filter({ has: page.getByRole('columnheader', { name: 'Dal', exact: true }) })
    .getByRole('row')
    .filter({ hasText: who.fullName });
  await expect(row).toHaveCount(1);
  await expect(row).toContainText(new RegExp(`${itDate(from)}\\s*${itDate(to)}\\s*${state}`));
}

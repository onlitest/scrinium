import { expect, type Locator, type Page } from '@playwright/test';

/**
 * Confirmation of the actions recorded in the audit log
 * (docs/specs/fetta-2.md §6 «Conferme»).
 */

export const RECORDED = "L'operazione viene registrata.";

export interface Confirmation {
  title: string;
  text: string;
  confirm: string;
}

/** The table of the spec; students are «Cognome Nome». */
export const CONFIRM = {
  suspend: {
    title: "Sospendi l'iniziativa",
    text: 'Finché è sospesa nessuno può generare, consultare, esportare o stampare le sue credenziali.',
    confirm: 'Sospendi',
  },
  resume: {
    title: "Riattiva l'iniziativa",
    text: 'Le sue credenziali si potranno di nuovo generare, consultare, esportare e stampare.',
    confirm: 'Riattiva',
  },
  generate: (n: number) => ({
    title: 'Genera le credenziali',
    text: `Studenti selezionati senza credenziale attiva: ${n}. Ognuno ne riceve una nuova.`,
    confirm: 'Genera',
  }),
  print: (n: number) => ({
    title: 'Stampa i tagliandi',
    text: `Tagliandi: ${n}. L'anteprima mostra in chiaro nomi utente IA e password.`,
    confirm: 'Mostra i tagliandi',
  }),
  newPassword: (student: string) => ({
    title: 'Crea una nuova password',
    text: `Studente: ${student}. La password attuale viene sostituita: andrà aggiornata anche sulla piattaforma IA.`,
    confirm: 'Crea la password',
  }),
  replace: (student: string) => ({
    title: 'Sostituisci la credenziale',
    text: `Studente: ${student}. La credenziale attuale viene revocata e ne viene creata una nuova, con un nuovo nome utente IA.`,
    confirm: 'Sostituisci',
  }),
  newCode: (teacher: string) => ({
    title: 'Nuovo codice di attivazione',
    text: `Il codice dato prima a ${teacher} non funzionerà più.`,
    confirm: 'Crea il codice',
  }),
  review: {
    title: 'Riesame delle abilitazioni',
    text: 'Confermi di aver controllato chi può lavorare su questa iniziativa e fino a quando?',
    confirm: 'Registra il riesame',
  },
  sheetDestroyed: (year: string) => ({
    title: 'Distruzione del foglio di recupero',
    text: `Confermi che il foglio dell'anno ${year} e ogni sua copia sono stati distrutti? La dichiarazione non si può annullare.`,
    confirm: 'Conferma la distruzione',
  }),
} as const;

export const confirmationDialog = (page: Page, c: Confirmation): Locator =>
  page.getByRole('dialog', { name: c.title, exact: true });

/** The dialog is open with the texts of the spec and both buttons; returns it. */
export async function expectConfirmation(page: Page, c: Confirmation): Promise<Locator> {
  const dialog = confirmationDialog(page, c);
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText(c.text);
  await expect(dialog).toContainText(RECORDED);
  await expect(dialog.getByRole('button', { name: 'Annulla', exact: true })).toBeVisible();
  await expect(dialog.getByRole('button', { name: c.confirm, exact: true })).toBeVisible();
  return dialog;
}

/**
 * Checks the dialog and presses its confirm button, which may have the same name
 * as the button behind. Does not wait for the outcome: a step-up may come next.
 */
export async function confirmAction(page: Page, c: Confirmation): Promise<Locator> {
  const dialog = await expectConfirmation(page, c);
  await dialog.getByRole('button', { name: c.confirm, exact: true }).click();
  return dialog;
}

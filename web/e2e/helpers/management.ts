import { expect, type Locator, type Page } from '@playwright/test';
import { TECHNICAL_SHEET, documentButton } from './compliance';

/** Who manages Scrinium, in «Scheda tecnica» on /anno (docs/specs/fetta-8.md §2.8). */

export type Manager = 'school' | 'partner';

const OPTIONS: Record<Manager, string> = {
  school: 'La scuola',
  partner: 'Un partner tecnologico',
};
/** What the sheet will contain, shown with each option. */
const CONSEQUENCES: Record<Manager, string> = {
  school:
    "La scheda conterrà un'auto-attestazione della scuola, che firma il Dirigente Scolastico. Il decreto non prevede questo caso: chiedi prima il parere dell'RPD.",
  partner: 'La scheda conterrà la dichiarazione del partner, che la firma.',
};
export const PARTNER_FIELDS = {
  name: 'Denominazione',
  taxCode: 'Codice fiscale o partita IVA',
  address: 'Sede',
  representative: 'Rappresentante che firma',
  email: 'Email o PEC',
} as const;

export type PartnerField = keyof typeof PARTNER_FIELDS;
export type Partner = Record<PartnerField, string>;
const FIELD_KEYS = Object.keys(PARTNER_FIELDS) as PartnerField[];
export const NO_PARTNER: Partner = {
  name: '',
  taxCode: '',
  address: '',
  representative: '',
  email: '',
};

export const MANAGEMENT_OPERATION = 'Gestione di Scrinium indicata';
export const REQUIRED_FIELD = 'Campo obbligatorio.';
export const WRONG_TAX_CODE = 'Scrivi da 8 a 16 lettere o cifre.';
export const WRONG_EMAIL = 'Scrivi un indirizzo email valido.';
const ASSISTANCE_NOTE =
  'È un partner tecnologico anche chi fa solo assistenza, se può accedere ai dati.';
const SAVE_FIRST = 'Salva chi gestisce Scrinium per scaricare la scheda.';
const LOAD_FAILED = 'Non è stato possibile caricare i dati.';

/** A `fieldset` or a `radiogroup`. */
const optionGroup = (page: Page): Locator => {
  const name = { name: 'Chi installa e gestisce Scrinium?', exact: true };
  return page.getByRole('radiogroup', name).or(page.getByRole('group', name));
};
export const managementOption = (page: Page, manager: Manager): Locator =>
  optionGroup(page).getByRole('radio', { name: OPTIONS[manager], exact: true });
export const partnerField = (page: Page, field: PartnerField): Locator =>
  page.getByLabel(PARTNER_FIELDS[field], { exact: true });
export const saveButton = (page: Page): Locator =>
  page.getByRole('button', { name: 'Salva', exact: true });

/** The option selected on screen, if any, with its text; the fields only with a partner. */
export async function expectManagement(page: Page, selected: Manager | null): Promise<void> {
  await expect(page.getByText(ASSISTANCE_NOTE, { exact: true })).toBeVisible();
  for (const manager of ['school', 'partner'] as const) {
    const chosen = manager === selected;
    await expect(managementOption(page, manager)).toBeChecked({ checked: chosen });
    await expect(page.getByText(CONSEQUENCES[manager], { exact: true })).toBeVisible({
      visible: chosen,
    });
  }
  for (const field of FIELD_KEYS) {
    await expect(partnerField(page, field)).toBeVisible({ visible: selected === 'partner' });
  }
}

/** «Salva» works only with changes, the download only with a saved choice and no changes. */
export async function expectSheetState(
  page: Page,
  state: 'unset' | 'unsaved' | 'saved',
): Promise<void> {
  const saved = state === 'saved';
  await expect(saveButton(page)).toBeEnabled({ enabled: state === 'unsaved' });
  await expect(documentButton(page, TECHNICAL_SHEET)).toBeEnabled({ enabled: saved });
  await expect(page.getByText(SAVE_FIRST, { exact: true })).toBeVisible({ visible: !saved });
}

export async function saveManagement(page: Page): Promise<void> {
  await saveButton(page).click();
  await expect(page.getByRole('status').filter({ hasText: 'Dati salvati.' })).toBeVisible();
  await expectSheetState(page, 'saved');
}

export async function fillPartner(page: Page, partner: Partner): Promise<void> {
  for (const field of FIELD_KEYS) await partnerField(page, field).fill(partner[field]);
}

export async function expectPartner(page: Page, partner: Partner): Promise<void> {
  for (const field of FIELD_KEYS) {
    await expect(partnerField(page, field)).toHaveValue(partner[field]);
  }
}

/** Saving with a wrong value marks that field alone, with its message. */
export async function expectPartnerError(
  page: Page,
  wrong: PartnerField,
  value: string,
  message: string,
): Promise<void> {
  await partnerField(page, wrong).fill(value);
  await saveButton(page).click();
  await expect(page.getByText(message, { exact: true })).toBeVisible();
  for (const field of FIELD_KEYS) {
    const invalid = expect(partnerField(page, field));
    if (field === wrong) await invalid.toHaveAttribute('aria-invalid', 'true');
    else await invalid.not.toHaveAttribute('aria-invalid', 'true');
  }
}

/** `open` shows the page while the data cannot be read; then «Riprova» works. */
export async function expectLoadFailureThenRetry(
  page: Page,
  open: () => Promise<void>,
): Promise<void> {
  const isManagement = (url: URL) => url.pathname === '/api/v1/school/management';
  const failed = page.getByText(LOAD_FAILED, { exact: true });
  await page.route(isManagement, (route) =>
    route.fulfill({
      status: 500,
      json: { error: { code: 'internal', message: 'internal error' } },
    }),
  );
  await open();
  await expect(failed).toBeVisible();
  await page.unroute(isManagement);
  await page.getByRole('button', { name: 'Riprova', exact: true }).click();
  await expect(failed).toHaveCount(0);
}

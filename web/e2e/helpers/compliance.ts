import { expect, type Locator, type Page } from '@playwright/test';
import { downloadPdf } from './years';

/**
 * «Fascicolo» of an initiative and «Scheda tecnica» on /anno, and the sheet of a
 * new year (docs/specs/fetta-8.md §2.7).
 */

export interface ComplianceDocument {
  heading: string;
  text: string;
  button: string;
  route: RegExp;
  /** Name and type of the operation in the register. */
  operation: string;
  type: string;
}

export const DOSSIER: ComplianceDocument = {
  heading: "Fascicolo dell'iniziativa",
  text: "L'Allegato tecnico (§6) chiede di avere questi documenti prima di avviare l'iniziativa. Il PDF contiene l'elenco dei documenti da conservare, la checklist per il DS (§15.3), i docenti autorizzati e la checklist da trasmettere al fornitore dell'IA (§15.5). Scrinium compila ciò che può verificare; il resto lo completi e lo firmi tu, con il parere dell'RPD.",
  button: 'Scarica il fascicolo',
  route: /^\/api\/v1\/initiatives\/[^/]+\/dossier$/,
  operation: "Fascicolo dell'iniziativa scaricato",
  type: 'Iniziative IA',
};

export const TECHNICAL_SHEET: ComplianceDocument = {
  heading: 'Scheda tecnica',
  text: 'Un PDF che vale per tutte le iniziative: la checklist tecnica (§15.4), la dichiarazione da firmare (§13) e i limiti dichiarati. Allegalo al fascicolo di ogni iniziativa.',
  button: 'Scarica la scheda tecnica',
  route: /^\/api\/v1\/technical-sheet$/,
  operation: 'Scheda tecnica scaricata',
  type: 'Scheda tecnica',
};

const RECORDED_DOWNLOAD = 'Il download viene registrato.';
const FAILED_DOWNLOAD = 'Non è stato possibile scaricare il PDF: riprova tra poco.';

export const documentHeading = (page: Page, doc: ComplianceDocument): Locator =>
  page.getByRole('heading', { level: 2, name: doc.heading, exact: true });
export const documentButton = (page: Page, doc: ComplianceDocument): Locator =>
  page.getByRole('button', { name: doc.button, exact: true });

/** The section with its texts and its button, which works unless `ready` is false. */
export async function expectDocument(
  page: Page,
  doc: ComplianceDocument,
  ready = true,
): Promise<void> {
  await expect(documentHeading(page, doc)).toBeVisible();
  await expect(page.getByText(doc.text, { exact: true })).toBeVisible();
  await expect(page.getByText(RECORDED_DOWNLOAD, { exact: true })).toBeVisible();
  await expect(documentButton(page, doc)).toBeEnabled({ enabled: ready });
}

export async function expectNoDocument(page: Page, doc: ComplianceDocument): Promise<void> {
  await expect(documentHeading(page, doc)).toHaveCount(0);
  await expect(documentButton(page, doc)).toHaveCount(0);
}

/** Downloads the PDF, without a dialog or a step-up; returns the path of the request. */
export async function downloadDocument(
  page: Page,
  doc: ComplianceDocument,
  fileName: RegExp,
): Promise<string> {
  const answered = page.waitForResponse((r) => doc.route.test(new URL(r.url()).pathname));
  await downloadPdf(page, documentButton(page, doc), fileName);
  const response = await answered;
  expect(response.request().method()).toBe('POST');
  expect(response.status()).toBe(200);
  await expect(page.getByRole('dialog')).toHaveCount(0);
  return new URL(response.url()).pathname;
}

/** A request that fails is reported; the next download works and the message goes away. */
export async function expectFailureThenRetry(
  page: Page,
  doc: ComplianceDocument,
  fileName: RegExp,
): Promise<void> {
  const error = page.getByRole('alert').filter({ hasText: FAILED_DOWNLOAD });
  const isDocument = (url: URL) => doc.route.test(url.pathname);
  await expect(error).toHaveCount(0);
  await page.route(isDocument, (route) =>
    route.fulfill({
      status: 500,
      json: { error: { code: 'internal', message: 'internal error' } },
    }),
  );
  await documentButton(page, doc).click();
  await expect(error).toBeVisible();
  await page.unroute(isDocument);
  await downloadDocument(page, doc, fileName);
  await expect(error).toHaveCount(0);
}

const shownCode = (page: Page) =>
  page.getByLabel('Codice di controllo del foglio', { exact: true });

/** From /anno to the recovery sheet of the new year, still on screen. */
export async function showNewYearSheet(page: Page, label: string): Promise<void> {
  await page.getByRole('textbox', { name: 'Anno scolastico', exact: true }).fill(label);
  await page.getByRole('button', { name: "Apri l'anno", exact: true }).click();
  await expect(shownCode(page)).toBeVisible({ timeout: 60_000 });
}

/** Types the check code of the sheet on screen. */
export async function verifyShownSheet(page: Page): Promise<void> {
  const code = ((await shownCode(page).textContent()) ?? '').replace(/[^0-9A-Za-z]/g, '');
  await page.getByLabel('Codice di controllo', { exact: true }).fill(code);
  await page.getByRole('button', { name: 'Verifica', exact: true }).click();
}

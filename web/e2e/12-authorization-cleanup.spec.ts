import { expect, test, type Locator, type Page } from '@playwright/test';
import * as fs from 'node:fs';
import * as path from 'node:path';
import { PRINCIPAL, currentSchoolYearLabel, unlock } from './helpers/app';
import { expectAccessible } from './helpers/axe';
import { expectDateValue, fillDate, itDate, stepUpIfAsked, todayRome } from './helpers/initiatives';
import { answerTo } from './helpers/keys';
import { e2eDir, startServer, type ServerProcess } from './helpers/server';
import { setUpSchool } from './helpers/setup';
import { expectTab, openTab } from './helpers/tabs';
import {
  StaffAccount,
  createInitiative,
  credentialRow,
  generateCredentials,
  openInitiative,
  openSection,
} from './helpers/teachers';
import {
  YEAR_PAGE,
  action,
  addDays,
  downloadPdf,
  fullName,
  importStudents,
  reportRow,
} from './helpers/years';

/**
 * Authorization report (US-17) and cleanup of the students (US-15) —
 * docs/specs/fetta-5.md §5, §6, §8.2, §8.3.
 * A server of its own, with its own backup folder: this file needs no other.
 * The school is prepared in `beforeAll`, so the two parts do not depend on each
 * other: after a failure the other one starts from a new school.
 */
const PORT = 18769;
const DS = new StaffAccount(
  PRINCIPAL.lastName,
  PRINCIPAL.firstName,
  PRINCIPAL.username,
  PRINCIPAL.password,
);
const INITIATIVE = 'Tutor di scienze';
const OTHER = 'Tutor di inglese';
/** An active credential and a revoked one: both students stay. */
const KEPT = [
  { lastName: 'Rossi', firstName: 'Maria', code: 'R001' },
  { lastName: 'Bianchi', firstName: 'Luca', code: 'R002' },
];
/** No credentials; two of them are in a class. */
const REMOVED = [
  { lastName: 'Verdi', firstName: 'Anna', code: 'R003' },
  { lastName: 'Sintetico', firstName: 'Primo', code: 'R004' },
  { lastName: 'Fittizio', firstName: 'Terzo', code: 'R005', enrolled: false },
];

let backups: string;
let server: ServerProcess | undefined;
let page: Page;

test.beforeAll(async ({ browser }) => {
  backups = fs.mkdtempSync(path.join(e2eDir(), 'copie-pulizia-'));
  server = await startServer(PORT, 'cleanup-data', backups);
  page = await browser.newPage({ baseURL: server.baseURL });
  await setUpSchool(page, DS);
  await importStudents(page, currentSchoolYearLabel(), [...KEPT, ...REMOVED]);
  await createInitiative(page, OTHER, 'ing-');
  await createInitiative(page, INITIATIVE, 'tut-');
  await generateCredentials(page, KEPT.map(fullName));
});

test.afterAll(async () => {
  await page?.close();
  await server?.stop();
});

// ---------- locators and small helpers ----------

const button = (scope: Page | Locator, name: string) =>
  scope.getByRole('button', { name, exact: true });
const alert = (text: string) => page.getByRole('alert').filter({ hasText: text });

// ---------- authorization report ----------

test.describe('authorization report (US-17)', () => {
  test.describe.configure({ mode: 'serial' });

  const DPO = 'Studio Sintetico, rpd@example.org';
  const TRAINING_INFO = 'Circolare e incontro con le classi.';
  const NOTES = 'Incontro di prova del primo quadrimestre.';
  const OPINION = 'Parere favorevole di prova.';
  const REVIEW_ON = addDays(todayRome(), 60);
  const PDF_NAME = /^verbale-autorizzazione-.*\.pdf$/;

  const UNSAVED = 'Salva le modifiche per scaricare il verbale aggiornato.';

  interface Report {
    panel: Locator;
    dpo: Locator;
    trainingInfo: Locator;
    notes: Locator;
    opinion: Locator;
    reviewOn: Locator;
  }

  /** The form in the «Verbale» tab, which must be open. */
  async function reportForm(): Promise<Report> {
    const panel = await expectTab(page, 'Verbale');
    const school = panel.getByRole('group', { name: 'Per tutta la scuola', exact: true });
    const own = panel.getByRole('group', { name: 'Per questa iniziativa', exact: true });
    return {
      panel,
      dpo: school.getByLabel('RPD/DPO: nome e contatti', { exact: true }),
      trainingInfo: school.getByLabel('Come informate docenti e studenti', { exact: true }),
      notes: own.getByLabel('Informativa e formazione: date e note', { exact: true }),
      opinion: own.getByLabel("Parere dell'RPD/DPO o DPIA", { exact: true }),
      reviewOn: own.getByLabel('Data di riesame', { exact: true }),
    };
  }

  /** «Salva» works only with changes, «Scarica il verbale» only without. */
  async function expectUnsaved(panel: Locator, unsaved: boolean): Promise<void> {
    await expect(button(panel, 'Salva')).toBeEnabled({ enabled: unsaved });
    await expect(button(panel, 'Scarica il verbale')).toBeEnabled({ enabled: !unsaved });
    await expect(panel.getByText(UNSAVED)).toBeVisible({ visible: unsaved });
  }

  async function save(panel: Locator): Promise<void> {
    await button(panel, 'Salva').click();
    await expect(page.getByRole('status').filter({ hasText: 'Dati salvati.' })).toBeVisible();
    await expectUnsaved(panel, false);
  }

  test('the report can be downloaded with every field empty', async () => {
    await openInitiative(page, INITIATIVE);
    await openTab(page, 'Verbale');
    const { panel, dpo, trainingInfo, notes, opinion, reviewOn } = await reportForm();
    for (const field of [dpo, trainingInfo, notes, opinion, reviewOn]) {
      await expect(field).toHaveValue('');
    }
    await expect(panel).toContainText('Valgono per tutte le iniziative.');
    await expect(panel).toContainText(
      'I campi sono facoltativi: quelli vuoti restano in bianco, da compilare a mano.',
    );
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await expectUnsaved(panel, false);
    await downloadPdf(page, button(panel, 'Scarica il verbale'), PDF_NAME);
  });

  test('unsaved changes block the download and stay while visiting the other tabs', async () => {
    const { panel, dpo, notes } = await reportForm();
    await dpo.fill(DPO);
    await expectUnsaved(panel, true);
    await notes.fill('Da non salvare');
    for (const other of ['Studenti', 'Docenti'] as const) {
      await openTab(page, other);
      await openTab(page, 'Verbale');
      await expect(dpo).toHaveValue(DPO);
      await expect(notes).toHaveValue('Da non salvare');
      await expectUnsaved(panel, true);
    }

    // Back to the saved values: nothing to save.
    await notes.fill('');
    await expectUnsaved(panel, true);
    await dpo.fill('');
    await expectUnsaved(panel, false);
  });

  test('the data are saved for the school and for the initiative', async () => {
    const first = await reportForm();
    // Nothing is required: one field alone can be saved.
    await first.dpo.fill(DPO);
    await save(first.panel);
    await first.trainingInfo.fill(TRAINING_INFO);
    await first.notes.fill(NOTES);
    await first.opinion.fill(OPINION);
    await fillDate(first.reviewOn, REVIEW_ON);
    await expectUnsaved(first.panel, true);
    await save(first.panel);
    await downloadPdf(page, button(first.panel, 'Scarica il verbale'), PDF_NAME);

    // The reload comes back to the same tab.
    await page.reload();
    await unlock(page, DS.password);
    const saved = await reportForm();
    await expect(saved.dpo).toHaveValue(DPO);
    await expect(saved.trainingInfo).toHaveValue(TRAINING_INFO);
    await expect(saved.notes).toHaveValue(NOTES);
    await expect(saved.opinion).toHaveValue(OPINION);
    await expectDateValue(saved.reviewOn, REVIEW_ON);
    await expectUnsaved(saved.panel, false);

    // Another initiative: the data of the school are there, its own are empty.
    await openInitiative(page, OTHER);
    await openTab(page, 'Verbale');
    const other = await reportForm();
    await expect(other.dpo).toHaveValue(DPO);
    await expect(other.trainingInfo).toHaveValue(TRAINING_INFO);
    for (const field of [other.notes, other.opinion, other.reviewOn]) {
      await expect(field).toHaveValue('');
    }
    await expectUnsaved(other.panel, false);
  });
});

// ---------- cleanup of the students ----------

test.describe('cleanup of the students (US-15)', () => {
  test.describe.configure({ mode: 'serial' });

  const TITLE = 'Pulisci gli studenti';
  const CONFIRM = `Cancella ${REMOVED.length} studenti`;
  const CLEANUP = /^\/api\/v1\/students\/cleanup$/;
  /** Without it the principal could think that the deletion is over. */
  const COMPLIANCE =
    'Cancella i backup precedenti per completare la pulizia. Contengono ancora i dati degli studenti cancellati: finché esistono, la cancellazione richiesta dal DM 215/2026 e dal GDPR non è completa. Le copie su chiavette o altri dischi vanno cancellate a mano.';

  const studentLink = (s: { lastName: string; firstName: string }) =>
    page.getByRole('link', { name: fullName(s), exact: true });

  async function openCleanup(): Promise<Locator> {
    await openSection(page, 'Studenti e classi');
    await button(page, TITLE).click();
    const dialog = page.getByRole('dialog', { name: TITLE, exact: true });
    await expect(dialog).toBeVisible();
    return dialog;
  }

  async function expectOnlyKept(): Promise<void> {
    await openSection(page, 'Studenti e classi');
    await expect(
      page.getByRole('heading', {
        level: 2,
        name: `Tutti gli studenti · ${KEPT.length}`,
        exact: true,
      }),
    ).toBeVisible();
    for (const s of KEPT) await expect(studentLink(s)).toBeVisible();
    for (const s of REMOVED) await expect(studentLink(s)).toHaveCount(0);
  }

  test('the principal sees who will be deleted before confirming', async () => {
    // A revoked credential of a running initiative still protects its student.
    await openInitiative(page, INITIATIVE);
    await button(credentialRow(page, fullName(KEPT[1]!)), 'Revoca').click();
    const revocation = page.getByRole('dialog', { name: 'Revoca la credenziale', exact: true });
    await revocation.getByLabel('Motivo della revoca', { exact: true }).fill('Prova di revoca.');
    await button(revocation, 'Revoca').click();
    await stepUpIfAsked(
      page,
      page.getByText('Credenziale revocata.').first().waitFor({ state: 'visible' }),
      DS,
    );

    const requests: string[] = [];
    page.on('request', (r) => {
      if (r.method() === 'POST' && CLEANUP.test(new URL(r.url()).pathname)) requests.push(r.url());
    });
    const dialog = await openCleanup();
    await expect(dialog).toContainText(
      `Verranno cancellati ${REMOVED.length} studenti che non partecipano a iniziative in corso. Ne restano ${KEPT.length}.`,
    );
    for (const s of REMOVED) {
      await expect(dialog).toContainText(new RegExp(`${s.lastName},?\\s+${s.firstName}`));
    }
    for (const s of KEPT) await expect(dialog).not.toContainText(s.lastName);
    await expect(
      dialog.getByRole('alert').filter({
        hasText:
          "2 di questi sono iscritti a una classe dell'anno in corso: se devono ancora partecipare a un'iniziativa, crea prima le loro credenziali.",
      }),
    ).toBeVisible();

    // Nothing starts without the checkbox, nor with «Annulla».
    const confirm = button(dialog, CONFIRM);
    await expect(
      dialog.getByRole('checkbox', {
        name: "Ho controllato l'elenco: questi studenti vanno cancellati",
        exact: true,
      }),
    ).not.toBeChecked();
    if (await confirm.isEnabled()) await confirm.click();
    await expect(dialog).toBeVisible();
    await button(dialog, 'Annulla').click();
    await expect(dialog).toBeHidden();
    expect(requests).toEqual([]);
    for (const s of KEPT) await expect(studentLink(s)).toBeVisible();
    await expect(studentLink(REMOVED[0]!)).toBeVisible();
  });

  test('the cleanup deletes them and asks to delete the previous backups', async () => {
    const before = fs.readdirSync(backups);
    const dialog = await openCleanup();
    await dialog
      .getByRole('checkbox', {
        name: "Ho controllato l'elenco: questi studenti vanno cancellati",
        exact: true,
      })
      .check();
    const answered = answerTo(page, 'POST', CLEANUP);
    await button(dialog, CONFIRM).click();
    const response = await stepUpIfAsked(page, answered, DS);
    expect(response.status()).toBe(200);
    const result = (await response.json()) as {
      deleted: number;
      backup: { file_name: string } | null;
    };
    expect(result.deleted).toBe(REMOVED.length);

    // Only who stays is encrypted again; no name leaves the browser.
    const body = response.request().postData() ?? '';
    const sent = JSON.parse(body) as { students: unknown[]; delete_student_ids: string[] };
    expect(sent.students).toHaveLength(KEPT.length);
    expect(sent.delete_student_ids).toHaveLength(REMOVED.length);
    for (const s of [...KEPT, ...REMOVED]) expect(body).not.toContain(s.lastName);

    // One verified backup before the deletion and one after it.
    const added = fs.readdirSync(backups).filter((file) => !before.includes(file));
    expect(added).toHaveLength(2);
    expect(added).toContain(result.backup?.file_name);

    await expect(page.getByText(`${REMOVED.length} studenti cancellati.`)).toBeVisible();
    await expect(alert(COMPLIANCE)).toBeVisible();
    await expect(button(page, 'Lo farò più tardi')).toBeVisible();
    await downloadPdf(
      page,
      action(page, 'Scarica il verbale'),
      /^verbale-pulizia-studenti-.*\.pdf$/,
    );

    const cleaned = answerTo(page, 'POST', /^\/api\/v1\/backups\/cleanup$/);
    await button(page, 'Cancella i backup precedenti').click();
    expect((await stepUpIfAsked(page, cleaned, DS)).status()).toBe(200);
    expect(fs.readdirSync(backups)).toEqual([result.backup!.file_name]);
    await expect(page.getByRole('dialog')).toHaveCount(0);
  });

  test('the others are still readable, and there is nobody left to delete', async () => {
    await expectOnlyKept();
    // Again with the new key read from the server.
    await page.reload();
    await unlock(page, DS.password);
    await expectOnlyKept();

    const dialog = await openCleanup();
    await expect(dialog).toContainText('Non ci sono studenti da cancellare.');
    await expect(dialog.getByRole('button', { name: /^Cancella \d/ })).toHaveCount(0);
    // The spec does not name the button that closes it.
    await dialog
      .getByRole('button', { name: /^(Annulla|Chiudi)$/ })
      .first()
      .click();
    await expect(dialog).toBeHidden();
  });

  test('the report of the cleanup is on /anno (US-36)', async () => {
    await openSection(page, YEAR_PAGE);
    const report = reportRow(page, 'Pulizia degli studenti');
    await expect(report).toHaveCount(1);
    await expect(report).toContainText(itDate(todayRome()));
    await expect(report).toContainText(PRINCIPAL.lastName);
    await downloadPdf(page, action(report, 'Scarica il PDF'), /^verbale-pulizia-studenti-.*\.pdf$/);
  });

  // Last: it needs new students, and the violations of axe are soft failures.
  test('accounts to suspend on Google: a notice that does not block (US-42)', async () => {
    const ADDED = [
      { lastName: 'Inventato', firstName: 'Quarto', code: 'R006', enrolled: false },
      { lastName: 'Immaginario', firstName: 'Quinto', code: 'R007', enrolled: false },
    ];
    const NOTICE = 'Account da sospendere su Google';
    const ADVICE =
      'Esporta il file per sospenderli prima di cancellare gli studenti: dopo non si può più fare.';
    const isCleanup = (url: URL) => CLEANUP.test(url.pathname);

    const idOf = async (name: string) => {
      await openInitiative(page, name);
      const id = /\/iniziative\/([^/?]+)/.exec(page.url())?.[1];
      expect(id, 'id in the address of the detail').toBeTruthy();
      return id!;
    };
    const accounts = [
      { id: await idOf(OTHER), name: OTHER, count: 1 },
      { id: await idOf(INITIATIVE), name: INITIATIVE, count: 2 },
    ];
    await importStudents(page, currentSchoolYearLabel(), ADDED);

    // The real answer: nothing to suspend, no notice.
    const real = answerTo(page, 'GET', CLEANUP);
    let dialog = await openCleanup();
    expect(await (await real).json()).toMatchObject({ to_withdraw: [] });
    const confirm = () => button(dialog, `Cancella ${ADDED.length} studenti`);
    await expect(confirm()).toBeVisible();
    await expect(dialog).not.toContainText(NOTICE);
    await expect(dialog).not.toContainText(ADVICE);
    await button(dialog, 'Annulla').click();
    await expect(dialog).toBeHidden();

    // No initiative can expire here, because the clock of the server is the real
    // one: only this field of the answer is made up.
    await page.route(isCleanup, async (route) => {
      if (route.request().method() !== 'GET') return route.fallback();
      const response = await route.fetch();
      const json = (await response.json()) as Record<string, unknown>;
      json['to_withdraw'] = accounts.map(({ id, name, count }) => ({
        initiative_id: id,
        name,
        template_id: 'google-workspace',
        credentials: count,
      }));
      await route.fulfill({ response, json });
    });
    try {
      const link = (scope: Locator, id: string) => scope.locator(`a[href*="/iniziative/${id}"]`);
      /** The smallest element with the whole notice about an initiative. */
      const noticeOf = ({ id, count }: (typeof accounts)[number]) =>
        dialog
          .locator('*')
          .filter({ hasText: new RegExp(`${NOTICE}:\\s*${count}(?!\\d)`) })
          .filter({ hasText: ADVICE })
          .filter({ has: page.locator(`a[href*="/iniziative/${id}"]`) })
          .last();

      dialog = await openCleanup();
      for (const [i, account] of accounts.entries()) {
        const notice = noticeOf(account);
        await expect(notice, `notice of ${account.name}`).toBeVisible();
        await expect(notice).toContainText(account.name);
        await expect(link(notice, account.id)).toBeVisible();
        await expect(link(notice, accounts[1 - i]!.id)).toHaveCount(0);
      }
      await link(noticeOf(accounts[1]!), accounts[1]!.id).click();
      await expect(page).toHaveURL(new RegExp(`/iniziative/${accounts[1]!.id}`));
      await expect(
        page.getByRole('heading', { level: 1, name: INITIATIVE, exact: true }),
      ).toBeVisible();
      await expect(page.getByRole('dialog')).toHaveCount(0);

      // Everything else is as without the notice, and the deletion goes on.
      dialog = await openCleanup();
      await expect(noticeOf(accounts[0]!)).toBeVisible();
      await expect(dialog).toContainText(
        `Verranno cancellati ${ADDED.length} studenti che non partecipano a iniziative in corso. Ne restano ${KEPT.length}.`,
      );
      await expectAccessible(page, `${TITLE}, con account da sospendere`);
      await dialog
        .getByRole('checkbox', {
          name: "Ho controllato l'elenco: questi studenti vanno cancellati",
          exact: true,
        })
        .check();
      await expect(confirm()).toBeEnabled();
      const answered = answerTo(page, 'POST', CLEANUP);
      await confirm().click();
      const response = await stepUpIfAsked(page, answered, DS);
      expect(response.status()).toBe(200);
      expect(await response.json()).toMatchObject({ deleted: ADDED.length });
      await expect(page.getByText(`${ADDED.length} studenti cancellati.`)).toBeVisible();
      await button(page, 'Lo farò più tardi').click();
      await expect(page.getByRole('dialog')).toHaveCount(0);
      await expectOnlyKept();
    } finally {
      await page.unroute(isCleanup);
    }
  });
});

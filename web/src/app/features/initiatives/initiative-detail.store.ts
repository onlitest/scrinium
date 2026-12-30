import { computed, inject, Injectable, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import {
  apiErrorCode,
  ClassesApi,
  CredentialsApi,
  CredentialSummary,
  Initiative,
  InitiativesApi,
  NewCredential,
  SchoolClass,
  SchoolYear,
  SchoolYearsApi,
  StudentsApi,
} from '../../core/api';
import {
  type Bytes,
  formatAiId,
  fromBase64Url,
  fromUtf8,
  generateInitialPassword,
  newCredential,
  open,
  seal,
  toBase64Url,
  utf8,
} from '../../core/crypto';
import { DownloadService } from '../../core/download/download.service';
import { KeyringService } from '../../core/session/keyring.service';
import { StepUpService } from '../../core/session/step-up.service';
import { displayName } from '../../core/students/profile';
import { readProfile } from '../../core/students/read-profile';
import { CurrentYearService } from '../../core/years/current-year.service';
import { createPager } from '../../shared/pager';
import {
  filterStudents,
  hasFilters,
  sortStudents,
  StudentFilters,
  StudentRow,
} from '../students/student-filters';
import { classLabel } from '../students/students.store';
import { accountFile } from './export/account-file';
import type { ExportRequest } from './export/export-choices';
import { todayRome } from './initiative-labels';
import { DeliveryItem } from './print/delivery-layout';

/** A student of the year with the current credential in the initiative. */
export interface CredentialRow {
  studentId: string;
  /** «Cognome Nome» (or email, or register code). */
  name: string;
  /** Label of the student's class in the year («3A · Liceo»), or null. */
  className: string | null;
  /** The active or suspended credential, else the latest one, else null. */
  credential: CredentialSummary | null;
}

/** Outcome of an export. */
export type ExportOutcome = 'saved' | 'cancelled' | 'invalid' | 'empty';

/** Maximum number of credentials of one generation or print request. */
const MAX_BATCH = 2000;

const CSV_MIME = 'text/csv;charset=utf-8';

function hasLiveCredential(row: CredentialRow): boolean {
  const s = row.credential?.status;
  return s === 'active' || s === 'suspended';
}

/** The credential to show for a student: the live one, else the most recent. */
function currentCredential(list: CredentialSummary[]): CredentialSummary | null {
  const live = list.find((c) => c.status === 'active' || c.status === 'suspended');
  if (live) return live;
  return list.reduce<CredentialSummary | null>(
    (latest, c) => (!latest || c.created_at >= latest.created_at ? c : latest),
    null,
  );
}

/**
 * State and operations of the initiative detail page (US-18, US-20 – US-25).
 * Pseudonyms and passwords are generated and sealed with the initiative key
 * in the browser; decrypted values are returned to the caller and never kept
 * here. Provided by the page component.
 */
@Injectable()
export class InitiativeDetailStore {
  private readonly initiativesApi = inject(InitiativesApi);
  private readonly credentialsApi = inject(CredentialsApi);
  private readonly studentsApi = inject(StudentsApi);
  private readonly classesApi = inject(ClassesApi);
  private readonly yearsApi = inject(SchoolYearsApi);
  private readonly currentYear = inject(CurrentYearService);
  private readonly keyring = inject(KeyringService);
  private readonly stepUp = inject(StepUpService);
  private readonly downloads = inject(DownloadService);

  private readonly studentsState = signal<StudentRow[]>([]);
  private readonly credentialsState = signal<CredentialSummary[]>([]);

  readonly state = signal<'loading' | 'ready' | 'error'>('loading');
  readonly initiative = signal<Initiative | null>(null);
  readonly year = signal<SchoolYear | null>(null);
  /** Classes of the year, sorted, for the filters. */
  readonly classes = signal<SchoolClass[]>([]);
  /** Filters of the students, separate from those of `/studenti`. */
  readonly filters = signal<StudentFilters>({});
  /** Selected student ids. */
  readonly selected = signal<ReadonlySet<string>>(new Set());

  /** True when the initiative is active (generation, export, print allowed). */
  readonly active = computed(() => this.initiative()?.status === 'active');

  /** Every student of the year with its current credential, by name. */
  readonly rows = computed<CredentialRow[]>(() => {
    const byStudent = new Map<string, CredentialSummary[]>();
    for (const c of this.credentialsState()) {
      const list = byStudent.get(c.student_id) ?? [];
      list.push(c);
      byStudent.set(c.student_id, list);
    }
    return sortStudents(this.studentsState()).map((s) => ({
      studentId: s.id,
      name: displayName(s.profile) || '—',
      className: s.classes.length ? classLabel(s.classes[0]) : null,
      credential: currentCredential(byStudent.get(s.id) ?? []),
    }));
  });

  /** Rows matching the filters, on every page. */
  readonly visibleRows = computed(() => {
    const filters = this.filters();
    if (!hasFilters(filters)) return this.rows();
    const ids = new Set(filterStudents(this.studentsState(), filters).map((s) => s.id));
    return this.rows().filter((r) => ids.has(r.studentId));
  });
  /** The page of {@link visibleRows} on screen. */
  readonly pager = createPager(this.visibleRows);

  /** Selected rows matching the filters, on every page. */
  readonly selectedRows = computed(() => {
    const selected = this.selected();
    return this.visibleRows().filter((r) => selected.has(r.studentId));
  });
  /** Selected students without an active or suspended credential. */
  readonly toGenerate = computed(() => this.selectedRows().filter((r) => !hasLiveCredential(r)));
  /** Selected students with an active credential. */
  readonly toPrint = computed(() =>
    this.selectedRows().filter((r) => r.credential?.status === 'active'),
  );
  /** True when every row matching the filters is selected (and there is at least one). */
  readonly allVisibleSelected = computed(() => {
    const rows = this.visibleRows();
    const selected = this.selected();
    return rows.length > 0 && rows.every((r) => selected.has(r.studentId));
  });

  /** Loads the initiative, the students of its year and the credentials. */
  async load(id: string): Promise<void> {
    this.state.set('loading');
    try {
      const initiative = await firstValueFrom(this.initiativesApi.get(id));
      this.initiative.set(initiative);
      const year = await this.findYear(initiative.school_year_id);
      this.year.set(year);
      const [classes, students, credentials] = await Promise.all([
        firstValueFrom(this.classesApi.list(initiative.school_year_id)),
        firstValueFrom(
          this.studentsApi.list({
            school_year_id: initiative.school_year_id,
            include_unassigned: true,
          }),
        ),
        firstValueFrom(this.credentialsApi.list(id)),
      ]);
      this.classes.set(
        [...classes].sort(
          (a, b) =>
            a.grade - b.grade ||
            a.section.localeCompare(b.section) ||
            a.track.localeCompare(b.track, 'it'),
        ),
      );
      const registryKey = this.keyring.registryKey();
      this.studentsState.set(
        await Promise.all(
          students.map(async (s) => ({
            id: s.id,
            profile: await readProfile(registryKey, s.encrypted_profile),
            classes: s.classes,
          })),
        ),
      );
      this.credentialsState.set(credentials);
      this.state.set('ready');
    } catch {
      this.state.set('error');
    }
  }

  private async findYear(id: string): Promise<SchoolYear | null> {
    const current = await this.currentYear.ensure();
    if (current?.id === id) return current;
    const years = await firstValueFrom(this.yearsApi.list());
    return years.find((y) => y.id === id) ?? null;
  }

  /** Reloads the credential list and the initiative (counts, status). */
  async refresh(): Promise<void> {
    const id = this.requireInitiative().id;
    const [initiative, credentials] = await Promise.all([
      firstValueFrom(this.initiativesApi.get(id)),
      firstValueFrom(this.credentialsApi.list(id)),
    ]);
    this.initiative.set(initiative);
    this.credentialsState.set(credentials);
  }

  /** Replaces the filters and goes back to the first page. */
  setFilters(filters: StudentFilters): void {
    this.filters.set(filters);
    this.pager.goTo(1);
  }

  toggle(studentId: string, checked: boolean): void {
    this.selected.update((s) => {
      const next = new Set(s);
      if (checked) next.add(studentId);
      else next.delete(studentId);
      return next;
    });
  }

  /** Selects or deselects every row matching the filters, on every page. */
  toggleAllVisible(checked: boolean): void {
    const ids = this.visibleRows().map((r) => r.studentId);
    this.selected.update((s) => {
      const next = new Set(s);
      for (const id of ids) {
        if (checked) next.add(id);
        else next.delete(id);
      }
      return next;
    });
  }

  clearSelection(): void {
    this.selected.set(new Set());
  }

  /** Suspends (`active`) or resumes (`suspended`) the initiative and its credentials. */
  async setSuspended(suspended: boolean): Promise<void> {
    const id = this.requireInitiative().id;
    const updated = await firstValueFrom(
      suspended ? this.initiativesApi.suspend(id) : this.initiativesApi.resume(id),
    );
    this.initiative.set(updated);
    this.credentialsState.set(await firstValueFrom(this.credentialsApi.list(id)));
  }

  /**
   * Generates credentials for the selected students without a live one: new
   * pseudonyms (and passwords) sealed with the initiative key. On
   * `409 ai_id_collision` the pseudonyms are drawn again once.
   *
   * @returns the number of credentials created.
   */
  async generate(): Promise<number> {
    const initiative = this.requireInitiative();
    const studentIds = this.toGenerate().map((r) => r.studentId);
    if (studentIds.length === 0) return 0;
    let created = 0;
    for (let i = 0; i < studentIds.length; i += MAX_BATCH) {
      const batch = studentIds.slice(i, i + MAX_BATCH);
      const result = await this.retryOnCollision(async () =>
        firstValueFrom(
          this.credentialsApi.generate(
            initiative.id,
            await Promise.all(
              batch.map(async (studentId) => ({
                student_id: studentId,
                ...(await this.newCredential()),
              })),
            ),
          ),
        ),
      );
      created += result.created;
    }
    this.clearSelection();
    await this.refresh();
    return created;
  }

  /**
   * Exports the credentials of a scope (with step-up), builds and checks the
   * file and saves it. The decrypted values live only inside this call.
   */
  async exportAccounts(request: ExportRequest): Promise<ExportOutcome> {
    const initiative = this.requireInitiative();
    const { rows } = await this.stepUp.run(() =>
      firstValueFrom(
        this.credentialsApi.export(initiative.id, request.scope, request.reason, request.note),
      ),
    );
    if (rows.length === 0) return 'empty';
    await this.refreshInitiative();
    const key = this.keyring.initiativeKey(initiative.id);
    const plain = await Promise.all(
      rows.map(async (r) => ({
        aiId: await this.decryptAiId(key, r.ai_id_enc),
        password: r.initial_password_enc
          ? await this.decryptText(key, r.initial_password_enc)
          : undefined,
      })),
    );
    const file = accountFile(initiative, request.scope, plain, todayRome());
    plain.length = 0;
    if (!file) return 'invalid';
    const bytes = utf8(file.text);
    try {
      return await this.downloads.saveContent(bytes, file.name, CSV_MIME);
    } finally {
      bytes.fill(0);
    }
  }

  /** Updates the counts; the operation just done stands even if this fails. */
  private async refreshInitiative(): Promise<void> {
    try {
      this.initiative.set(
        await firstValueFrom(this.initiativesApi.get(this.requireInitiative().id)),
      );
    } catch {
      // The counts stay as they were until the next load.
    }
  }

  /** True when at least one of the rows was printed already (a reprint needs a reason). */
  isReprint(rows: CredentialRow[]): boolean {
    return rows.some((r) => r.credential?.printed);
  }

  /**
   * Fetches the credentials of `rows` for printing (with step-up) and
   * decrypts them into delivery items. The caller drops them when done.
   */
  async fetchPrint(rows: CredentialRow[], note: string): Promise<DeliveryItem[]> {
    const initiative = this.requireInitiative();
    const ids = rows.map((r) => r.credential!.id);
    const byStudent = new Map(rows.map((r) => [r.studentId, r]));
    const items: DeliveryItem[] = [];
    const key = () => this.keyring.initiativeKey(initiative.id);
    for (let i = 0; i < ids.length; i += MAX_BATCH) {
      const { rows: printed } = await this.stepUp.run(() =>
        firstValueFrom(this.credentialsApi.print(initiative.id, ids.slice(i, i + MAX_BATCH), note)),
      );
      for (const p of printed) {
        const row = byStudent.get(p.student_id);
        items.push({
          studentName: row?.name ?? '—',
          className: row?.className ?? null,
          aiId: await this.decryptAiId(key(), p.ai_id_enc),
          password: p.initial_password_enc
            ? await this.decryptText(key(), p.initial_password_enc)
            : null,
        });
      }
    }
    await this.refresh();
    return items;
  }

  /**
   * Sets a new initial password (with step-up).
   *
   * @returns the new password, to show once.
   */
  async resetPassword(row: CredentialRow): Promise<string> {
    const initiative = this.requireInitiative();
    const password = generateInitialPassword();
    const sealed = await seal(this.keyring.initiativeKey(initiative.id), utf8(password));
    await this.stepUp.run(() =>
      firstValueFrom(this.credentialsApi.resetPassword(row.credential!.id, toBase64Url(sealed))),
    );
    await this.refreshInitiative();
    return password;
  }

  /** Revokes the credential of `row` with a reason (with step-up). */
  async revoke(row: CredentialRow, reason: string): Promise<void> {
    await this.stepUp.run(() =>
      firstValueFrom(this.credentialsApi.revoke(row.credential!.id, reason.trim())),
    );
    await this.refresh();
  }

  /** Replaces the credential of `row` with a new one (with step-up). */
  async replace(row: CredentialRow): Promise<void> {
    const credentialId = row.credential!.id;
    await this.retryOnCollision(async () => {
      const fresh = await this.newCredential();
      return this.stepUp.run(() =>
        firstValueFrom(this.credentialsApi.replace(credentialId, fresh)),
      );
    });
    await this.refresh();
  }

  /** A new pseudonym (and password if needed), sealed with the initiative key. */
  private async newCredential(): Promise<NewCredential> {
    const initiative = this.requireInitiative();
    const sealed = await newCredential(
      this.keyring.initiativeKey(initiative.id),
      initiative.requires_initial_password,
    );
    return {
      ai_id_enc: toBase64Url(sealed.aiIdEnc),
      ai_id_index: toBase64Url(sealed.aiIdIndex),
      ...(sealed.initialPasswordEnc
        ? { initial_password_enc: toBase64Url(sealed.initialPasswordEnc) }
        : {}),
    };
  }

  /** Runs `attempt`; on `409 ai_id_collision` runs it once more (fresh pseudonyms). */
  private async retryOnCollision<T>(attempt: () => Promise<T>): Promise<T> {
    try {
      return await attempt();
    } catch (error) {
      if (apiErrorCode(error) !== 'ai_id_collision') throw error;
      return attempt();
    }
  }

  private async decryptAiId(key: Bytes, envelope: string): Promise<string> {
    const initiative = this.requireInitiative();
    const raw = await open(key, fromBase64Url(envelope));
    try {
      return formatAiId(raw, initiative.id_format, initiative.id_prefix, initiative.id_suffix);
    } finally {
      raw.fill(0);
    }
  }

  private async decryptText(key: Bytes, envelope: string): Promise<string> {
    const bytes = await open(key, fromBase64Url(envelope));
    try {
      return fromUtf8(bytes);
    } finally {
      bytes.fill(0);
    }
  }

  private requireInitiative(): Initiative {
    const initiative = this.initiative();
    if (!initiative) throw new Error('No initiative');
    return initiative;
  }
}

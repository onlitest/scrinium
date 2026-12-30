import { DestroyRef, effect, inject, Injectable, signal, untracked } from '@angular/core';
import { Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import {
  ConsultationsApi,
  CredentialStatus,
  httpStatus,
  Initiative,
  InitiativesApi,
  LookupReason,
  LookupRequest,
  LookupResult,
} from '../../core/api';
import { formatAiId, fromBase64Url, open } from '../../core/crypto';
import { KeyringService } from '../../core/session/keyring.service';
import { SessionService } from '../../core/session/session.service';
import { StepUpService } from '../../core/session/step-up.service';
import { displayName } from '../../core/students/profile';
import { readProfile } from '../../core/students/read-profile';
import { CurrentYearService } from '../../core/years/current-year.service';
import { classLabel } from '../students/students.store';
import { accessError } from '../teachers/access-errors';
import { buildLookups } from './build-lookups';

/** How long a result stays on screen. */
export const RESULT_LIFETIME_MS = 2 * 60 * 1000;

/** What the user asks for. */
export type LookupQuery = { reason: LookupReason; note: string } & (
  { kind: 'pseudonym'; text: string } | { kind: 'student'; initiativeId: string; studentId: string }
);

/** A decrypted result: the link between a person and a pseudonym. */
export interface FoundCredential {
  studentName: string;
  classNames: string;
  initiativeName: string;
  aiId: string;
  status: CredentialStatus;
}

/** Outcome of the last search, other than a result. */
export type LookupFailure =
  { kind: 'not_found' } | { kind: 'invalid_format' } | { kind: 'error'; message: string };

/** The server locked the account while answering a lookup, and closed its sessions. */
class LockedByLookup extends Error {}

/**
 * State and operations of a lookup: from a pseudonym on `/ricerca` (US-26),
 * from a student on `/studenti/:id` (US-27). The result is dropped
 * after {@link RESULT_LIFETIME_MS}, when the keys are locked, on a new search
 * and with the page, which provides this store. An answer that arrives after
 * one of those events is discarded.
 */
@Injectable()
export class LookupStore {
  private readonly consultations = inject(ConsultationsApi);
  private readonly initiativesApi = inject(InitiativesApi);
  private readonly currentYear = inject(CurrentYearService);
  private readonly keyring = inject(KeyringService);
  private readonly session = inject(SessionService);
  private readonly stepUp = inject(StepUpService);
  private readonly router = inject(Router);

  readonly state = signal<'loading' | 'ready' | 'error'>('loading');
  /** Active initiatives of the current year whose key is available. */
  readonly initiatives = signal<Initiative[]>([]);

  readonly busy = signal(false);
  readonly result = signal<FoundCredential | null>(null);
  readonly failure = signal<LookupFailure | null>(null);
  /** Seconds before the result disappears. */
  readonly secondsLeft = signal(0);

  /** Incremented by clear(): a search that started earlier is discarded. */
  private run = 0;
  /** Incremented by load(): the initiatives of a previous year that arrive late are dropped. */
  private loads = 0;
  private timer: ReturnType<typeof setInterval> | null = null;

  constructor() {
    effect(() => {
      if (!this.keyring.unlocked()) untracked(() => this.clear());
    });
    inject(DestroyRef).onDestroy(() => this.clear());
  }

  /** Loads the initiatives of the current year in which the user can search. */
  async load(): Promise<void> {
    const load = ++this.loads;
    this.clear();
    this.state.set('loading');
    try {
      const year = await this.currentYear.ensure();
      const initiatives = year ? await firstValueFrom(this.initiativesApi.list(year.id)) : [];
      if (load !== this.loads) return;
      this.initiatives.set(
        initiatives.filter((i) => i.status === 'active' && this.keyring.hasInitiativeKey(i.id)),
      );
      this.state.set('ready');
    } catch {
      if (load === this.loads) this.state.set('error');
    }
  }

  /** Runs a search; its outcome is in {@link result} or {@link failure}. */
  async search(query: LookupQuery): Promise<void> {
    this.clear();
    if (!this.keyring.unlocked()) {
      await this.router.navigate(['/sblocca'], { queryParams: { return_to: this.router.url } });
      return;
    }
    const run = this.run;
    this.busy.set(true);
    try {
      const request = await this.buildRequest(query);
      if (run !== this.run) return;
      if (!request) {
        this.failure.set({ kind: 'invalid_format' });
        return;
      }
      // First, so that a normal use never records a denied attempt (US-28).
      await this.stepUp.ensureFresh();
      if (run !== this.run) return;
      const found = await this.decrypt(await this.stepUp.run(() => this.send(request)));
      if (run === this.run) this.show(found);
    } catch (error) {
      if (error instanceof LockedByLookup) await this.session.lockOut();
      else if (run === this.run) this.failure.set(this.describe(error));
    } finally {
      if (run === this.run) this.busy.set(false);
    }
  }

  /** Drops the result and the search in progress, if any. */
  clear(): void {
    this.run++;
    if (this.timer !== null) clearInterval(this.timer);
    this.timer = null;
    this.result.set(null);
    this.failure.set(null);
    this.busy.set(false);
  }

  /** The request body, or null if the text is not a pseudonym. */
  private async buildRequest(query: LookupQuery): Promise<LookupRequest | null> {
    const base = { reason: query.reason, ...(query.note ? { note: query.note } : {}) };
    if (query.kind === 'student') {
      return {
        kind: 'student',
        ...base,
        initiative_id: query.initiativeId,
        student_id: query.studentId,
      };
    }
    const lookups = await buildLookups(query.text, this.initiatives(), (id) =>
      this.keyring.hasInitiativeKey(id) ? this.keyring.initiativeKey(id) : null,
    );
    return lookups.length ? { kind: 'pseudonym', ...base, lookups } : null;
  }

  /**
   * A 423 of this route means the sessions are closed, unlike a 423 of the
   * step-up login around it: the two must not be confused.
   */
  private async send(request: LookupRequest): Promise<LookupResult> {
    try {
      return await firstValueFrom(this.consultations.lookup(request));
    } catch (error) {
      throw httpStatus(error) === 423 ? new LockedByLookup() : error;
    }
  }

  private async decrypt(found: LookupResult): Promise<FoundCredential> {
    const initiative = this.initiatives().find((i) => i.id === found.initiative_id);
    if (!initiative) throw new Error('Unknown initiative');
    const profile = await readProfile(this.keyring.registryKey(), found.student.encrypted_profile);
    const raw = await open(
      this.keyring.initiativeKey(initiative.id),
      fromBase64Url(found.credential.ai_id_enc),
    );
    try {
      return {
        studentName: displayName(profile) || '—',
        classNames: found.student.classes.map(classLabel).join(', ') || '—',
        initiativeName: initiative.name,
        aiId: formatAiId(raw, initiative.id_format, initiative.id_prefix, initiative.id_suffix),
        status: found.credential.status,
      };
    } finally {
      raw.fill(0);
    }
  }

  /** Shows the result and starts its countdown. */
  private show(found: FoundCredential): void {
    const expiresAt = Date.now() + RESULT_LIFETIME_MS;
    const tick = () => {
      const left = Math.ceil((expiresAt - Date.now()) / 1000);
      if (left <= 0) this.clear();
      else this.secondsLeft.set(left);
    };
    tick();
    this.result.set(found);
    this.timer = setInterval(tick, 1000);
  }

  private describe(error: unknown): LookupFailure | null {
    if (httpStatus(error) === 404) return { kind: 'not_found' };
    const message = accessError(error);
    return message ? { kind: 'error', message } : null;
  }
}

import { computed, inject, Injectable, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Grant, GrantsApi, Initiative, User, UsersApi } from '../../../core/api';
import { RecipientKeysService } from '../../../core/access/recipient-keys.service';
import { SessionService } from '../../../core/session/session.service';
import { StepUpService } from '../../../core/session/step-up.service';
import { hasKeysFor } from '../../teachers/teacher-labels';
import { GrantPeriod } from './grant-period';

/**
 * Grants of one initiative and the users who can receive one (US-07, US-08).
 * Provided by the «Docenti abilitati» section; principal only.
 */
@Injectable()
export class GrantsStore {
  private readonly api = inject(GrantsApi);
  private readonly usersApi = inject(UsersApi);
  private readonly keys = inject(RecipientKeysService);
  private readonly session = inject(SessionService);
  private readonly stepUp = inject(StepUpService);

  private readonly initiative = signal<Initiative | null>(null);
  private readonly users = signal<User[]>([]);

  readonly state = signal<'loading' | 'ready' | 'error'>('loading');
  readonly grants = signal<Grant[]>([]);

  /** Users who hold the keys of the year and have no grant yet. */
  readonly candidates = computed(() => {
    const yearId = this.initiative()?.school_year_id;
    const self = this.session.session()?.user.id;
    const granted = new Set(this.grants().map((g) => g.user_id));
    return this.users()
      .filter(
        (u) =>
          (u.status === 'active' || u.status === 'locked') &&
          u.id !== self &&
          !granted.has(u.id) &&
          hasKeysFor(u, yearId),
      )
      .sort(
        (a, b) =>
          a.last_name.localeCompare(b.last_name, 'it') ||
          a.first_name.localeCompare(b.first_name, 'it'),
      );
  });

  async load(initiative: Initiative): Promise<void> {
    this.initiative.set(initiative);
    this.state.set('loading');
    try {
      await this.loadGrants();
      this.state.set('ready');
    } catch {
      this.state.set('error');
    }
  }

  /** Reads the accounts again: keys may have been delivered or revoked meanwhile. */
  async loadUsers(): Promise<void> {
    this.users.set(await firstValueFrom(this.usersApi.list()));
  }

  user(userId: string): User | null {
    return this.users().find((u) => u.id === userId) ?? null;
  }

  /**
   * Creates or changes the grant of `user`, wrapping the initiative key for
   * them. Only after the fingerprint check of spec §5.1.
   *
   * @param reattest the fingerprint was compared just now: the access keys are
   *   delivered again, to record the new attestation.
   */
  async put(user: User, period: GrantPeriod, reattest: boolean): Promise<void> {
    const initiative = this.requireInitiative();
    const wrapped = await this.keys.wrapInitiativeKey(user, initiative.id);
    if (reattest) await this.keys.deliver(user, initiative.school_year_id);
    await firstValueFrom(
      this.api.put(initiative.id, user.id, {
        ...wrapped,
        starts_on: period.startsOn,
        ends_on: period.endsOn,
      }),
    );
    await this.reload();
  }

  /** Revokes a grant (with step-up). */
  async revoke(grant: Grant, reason: string): Promise<void> {
    await this.stepUp.run(() =>
      firstValueFrom(this.api.revoke(grant.initiative_id, grant.user_id, reason)),
    );
    await this.reload();
  }

  async review(): Promise<void> {
    await firstValueFrom(this.api.review(this.requireInitiative().id));
    await this.reload();
  }

  /** The operation is done: a failed reload must not look like its failure. */
  private async reload(): Promise<void> {
    try {
      await this.loadGrants();
    } catch {
      this.state.set('error');
    }
  }

  private async loadGrants(): Promise<void> {
    this.grants.set(await firstValueFrom(this.api.list(this.requireInitiative().id)));
  }

  private requireInitiative(): Initiative {
    const initiative = this.initiative();
    if (!initiative) throw new Error('No initiative');
    return initiative;
  }
}

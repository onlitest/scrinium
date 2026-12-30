import { computed, inject, Injectable, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Invitation, InviteUserRequest, SchoolYear, User, UsersApi } from '../../core/api';
import { RecipientKeysService } from '../../core/access/recipient-keys.service';
import { StepUpService } from '../../core/session/step-up.service';
import { CurrentYearService } from '../../core/years/current-year.service';

/**
 * State and operations of the «Utenti» page (US-04, US-06, US-08). Activation
 * codes are returned to the caller and never kept here. Provided by the page
 * component, so the data are read again each time it opens.
 */
@Injectable()
export class TeachersStore {
  private readonly api = inject(UsersApi);
  private readonly keys = inject(RecipientKeysService);
  private readonly stepUp = inject(StepUpService);
  private readonly currentYear = inject(CurrentYearService);

  readonly state = signal<'loading' | 'ready' | 'error'>('loading');
  readonly users = signal<User[]>([]);
  /** The year whose keys are shown and delivered: the list itself is the same for every year. */
  readonly year = computed<SchoolYear | null>(() => this.currentYear.year());

  async load(): Promise<void> {
    this.state.set('loading');
    try {
      const [, users] = await Promise.all([
        this.currentYear.load(),
        firstValueFrom(this.api.list()),
      ]);
      this.users.set(users);
      this.state.set('ready');
    } catch {
      this.state.set('error');
    }
  }

  /** Invites a user; the code is only in the returned value. */
  async invite(request: InviteUserRequest): Promise<Invitation> {
    const invitation = await firstValueFrom(this.api.invite(request));
    this.users.update((users) => [...users, invitation.user]);
    return invitation;
  }

  /** New activation code; the previous ones stop working. */
  async renewInvitation(user: User): Promise<Invitation> {
    return this.updated(await firstValueFrom(this.api.renewInvitation(user.id)));
  }

  /** New activation code for a teacher who forgot the password (US-38, with step-up). */
  async reactivate(user: User): Promise<Invitation> {
    return this.updated(await this.stepUp.run(() => firstValueFrom(this.api.reactivate(user.id))));
  }

  /**
   * Delivers the registry key and the current year's key, after the
   * fingerprint check.
   *
   * @returns how many initiatives stay without a key (see `RecipientKeysService.deliver`).
   */
  async deliverKeys(user: User): Promise<number> {
    const year = this.year();
    if (!year) throw new Error('No school year');
    const missing = await this.keys.deliver(user, year.id);
    await this.reload();
    return missing;
  }

  /** Revokes the account (with step-up). */
  async revoke(user: User, reason: string): Promise<void> {
    await this.stepUp.run(() => firstValueFrom(this.api.revoke(user.id, reason)));
    await this.reload();
  }

  /** Shows the account as the new code left it. */
  private updated(invitation: Invitation): Invitation {
    const { user } = invitation;
    this.users.update((users) => users.map((u) => (u.id === user.id ? user : u)));
    return invitation;
  }

  /** The operation is done: a failed reload must not look like its failure. */
  private async reload(): Promise<void> {
    try {
      this.users.set(await firstValueFrom(this.api.list()));
    } catch {
      this.state.set('error');
    }
  }
}

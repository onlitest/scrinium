import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { Invitation, User } from '../../core/api';
import { SessionService } from '../../core/session/session.service';
import { ConfirmDialogComponent, ConfirmRequest } from '../../shared/confirm-dialog.component';
import { PaginatorComponent } from '../../shared/paginator.component';
import { createPager } from '../../shared/pager';
import { ReasonDialogComponent } from '../../shared/reason-dialog.component';
import { accessError } from './access-errors';
import { ActivationCodeDialogComponent } from './activation-code-dialog.component';
import { DeliverKeysDialogComponent } from './deliver-keys-dialog.component';
import { InviteDialogComponent } from './invite-dialog.component';
import { ACCESS_LABELS, accessState, fullName, userStatusLabel } from './teacher-labels';
import { TeachersStore } from './teachers.store';
import { GuideLinkComponent } from '../../shared/guide-link.component';
import { TableWrapDirective } from '../../shared/table-wrap.directive';

/** Which dialog is open on the page. */
type OpenDialog =
  | { kind: 'invite' }
  | { kind: 'confirm'; request: ConfirmRequest }
  | { kind: 'code'; invitation: Invitation }
  | { kind: 'deliver'; user: User }
  | { kind: 'revoke'; user: User };

/** `/utenti`: staff accounts and their access to the data (US-04, US-06, US-08). Principal only. */
@Component({
  selector: 'app-teachers-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [TeachersStore],
  imports: [
    TableWrapDirective,
    GuideLinkComponent,
    PaginatorComponent,
    RouterLink,
    InviteDialogComponent,
    ActivationCodeDialogComponent,
    DeliverKeysDialogComponent,
    ReasonDialogComponent,
    ConfirmDialogComponent,
  ],
  templateUrl: './teachers-page.component.html',
  styleUrl: '../initiatives/initiatives.scss',
  styles: `
    .act {
      text-align: right;
      white-space: nowrap;
    }
  `,
})
export class TeachersPageComponent implements OnInit {
  protected readonly store = inject(TeachersStore);
  private readonly session = inject(SessionService);

  protected readonly statusLabel = userStatusLabel;
  protected readonly accessLabels = ACCESS_LABELS;
  protected readonly name = fullName;
  protected readonly describeError = accessError;

  protected readonly dialog = signal<OpenDialog | null>(null);
  /** Outcome of the last operation (`role="status"`). */
  protected readonly message = signal('');
  protected readonly error = signal('');
  protected readonly busy = signal(false);

  private readonly rows = computed(() => {
    const yearId = this.store.year()?.id;
    const self = this.session.session()?.user.id;
    return this.store.users().map((user) => {
      const access = accessState(user, yearId);
      return {
        user,
        name: fullName(user),
        access,
        canDeliver: user.status === 'active' && access === 'to_deliver',
        canReactivate:
          user.role === 'teacher' && (user.status === 'active' || user.status === 'locked'),
        canRevoke: user.id !== self && user.status !== 'revoked',
      };
    });
  });

  protected readonly pager = createPager(this.rows);

  ngOnInit(): void {
    void this.store.load();
  }

  protected open(dialog: OpenDialog): void {
    this.message.set('');
    this.error.set('');
    this.dialog.set(dialog);
  }

  protected onInvited(invitation: Invitation | null): void {
    this.dialog.set(invitation && { kind: 'code', invitation });
  }

  protected onClosed(done: boolean, message: string): void {
    this.dialog.set(null);
    if (done) this.message.set(message);
  }

  protected onDelivered(outcome: string | null): void {
    this.onClosed(outcome !== null, outcome ?? '');
  }

  protected openRenew(user: User): void {
    this.openNewCode({
      heading: 'Nuovo codice di attivazione',
      text: `Il codice dato prima a ${fullName(user)} non funzionerà più.`,
      create: () => this.store.renewInvitation(user),
    });
  }

  protected openReactivate(user: User): void {
    this.openNewCode({
      heading: "Riattiva l'account",
      text:
        `${fullName(user)} non potrà più accedere con le vecchie credenziali e le sue chiavi non ` +
        'saranno recuperabili. Con il nuovo codice sceglierà una nuova password e un nuovo ' +
        'secondo fattore; poi dovrai riconsegnare le chiavi. Le abilitazioni restano.',
      create: () => this.store.reactivate(user),
    });
  }

  /** Confirmation, then the dialog with the new code. */
  private openNewCode(request: {
    heading: string;
    text: string;
    create: () => Promise<Invitation>;
  }): void {
    let invitation: Invitation | null = null;
    this.open({
      kind: 'confirm',
      request: {
        heading: request.heading,
        text: request.text,
        confirmLabel: 'Crea il codice',
        action: async () => {
          invitation = await request.create();
        },
        done: () => this.dialog.set(invitation && { kind: 'code', invitation }),
      },
    });
  }

  protected revokeAction(user: User): (reason: string) => Promise<void> {
    return (reason) => this.store.revoke(user, reason);
  }
}

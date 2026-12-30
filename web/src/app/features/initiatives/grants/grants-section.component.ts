import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  OnInit,
  signal,
} from '@angular/core';
import { Grant, Initiative } from '../../../core/api';
import { SessionService } from '../../../core/session/session.service';
import { ConfirmDialogComponent, ConfirmRequest } from '../../../shared/confirm-dialog.component';
import { PaginatorComponent } from '../../../shared/paginator.component';
import { createPager } from '../../../shared/pager';
import { ReasonDialogComponent } from '../../../shared/reason-dialog.component';
import { accessError } from '../../teachers/access-errors';
import { fullName } from '../../teachers/teacher-labels';
import { itDate } from '../initiative-labels';
import { GrantDialogComponent } from './grant-dialog.component';
import { grantStateLabel } from './grant-period';
import { GrantsStore } from './grants.store';
import { TableWrapDirective } from '../../../shared/table-wrap.directive';

/** Which dialog is open in the section. */
type OpenDialog =
  { kind: 'period'; grant: Grant | null } | { kind: 'revoke'; grant: Grant } | { kind: 'review' };

/**
 * «Docenti abilitati» of the initiative detail (US-07, US-08): who may work on
 * the initiative and until when. Render it for principals only.
 */
@Component({
  selector: 'app-grants-section',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [GrantsStore],
  imports: [
    TableWrapDirective,
    PaginatorComponent,
    GrantDialogComponent,
    ReasonDialogComponent,
    ConfirmDialogComponent,
  ],
  template: `
    <section aria-labelledby="grants-title">
      <h2 id="grants-title">Docenti abilitati</h2>
      <div role="status">
        @if (message()) {
          <p class="success">{{ message() }}</p>
        }
      </div>
      @if (error()) {
        <p class="alert" role="alert">{{ error() }}</p>
      }
      @switch (store.state()) {
        @case ('loading') {
          <p>Caricamento delle abilitazioni…</p>
        }
        @case ('error') {
          <p class="alert" role="alert">Non è stato possibile caricare le abilitazioni.</p>
          <button class="btn btn-secondary" type="button" (click)="store.load(initiative())">
            Riprova
          </button>
        }
        @case ('ready') {
          <div class="actions bulk">
            <button class="btn" type="button" [disabled]="busy()" (click)="openPeriod(null)">
              Abilita un docente
            </button>
            @if (hasTeachers()) {
              <button
                class="btn btn-secondary"
                type="button"
                [disabled]="busy()"
                (click)="openReview()"
              >
                Ho riesaminato le abilitazioni
              </button>
            }
          </div>
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th scope="col">Cognome e nome</th>
                  <th scope="col">Dal</th>
                  <th scope="col">Al</th>
                  <th scope="col">Stato</th>
                  <th scope="col" class="act">Azioni</th>
                </tr>
              </thead>
              <tbody>
                @for (row of pager.rows(); track row.grant.user_id) {
                  <tr>
                    <th scope="row">{{ row.name }}</th>
                    <td>{{ row.from }}</td>
                    <td>{{ row.to }}</td>
                    <td>{{ row.state }}</td>
                    <td class="act">
                      @if (row.canEdit) {
                        <button
                          class="btn btn-quiet"
                          type="button"
                          [disabled]="busy()"
                          (click)="openPeriod(row.grant)"
                        >
                          Modifica periodo
                        </button>
                      }
                      @if (row.canRevoke) {
                        <button
                          class="btn btn-danger-outline"
                          type="button"
                          [disabled]="busy()"
                          (click)="openRevoke(row.grant)"
                        >
                          Revoca
                        </button>
                      }
                    </td>
                  </tr>
                }
              </tbody>
            </table>
          </div>
          <app-paginator [pager]="pager" label="Pagine dei docenti abilitati" />
        }
      }
    </section>

    @if (dialog(); as d) {
      @switch (d.kind) {
        @case ('period') {
          <app-grant-dialog
            [grant]="d.grant"
            [expiresOn]="initiative().expires_on"
            (closed)="onClosed($event, d.grant ? 'Periodo aggiornato.' : 'Docente abilitato.')"
          />
        }
        @case ('revoke') {
          <app-reason-dialog
            heading="Revoca l'abilitazione"
            [action]="revokeAction(d.grant)"
            [describeError]="describeError"
            (closed)="onClosed($event, 'Abilitazione revocata.')"
          >
            <p>
              <strong>{{ name(d.grant) }}</strong> non potrà più lavorare su questa iniziativa.
            </p>
          </app-reason-dialog>
        }
        @case ('review') {
          <app-confirm-dialog
            [request]="reviewRequest"
            [describeError]="describeError"
            (closed)="dialog.set(null)"
          />
        }
      }
    }
  `,
  styleUrls: ['../initiatives.scss', '../initiative-detail.component.scss'],
})
export class GrantsSectionComponent implements OnInit {
  readonly initiative = input.required<Initiative>();

  protected readonly store = inject(GrantsStore);
  private readonly session = inject(SessionService);
  protected readonly name = fullName;
  protected readonly describeError = accessError;

  protected readonly dialog = signal<OpenDialog | null>(null);
  protected readonly message = signal('');
  protected readonly error = signal('');
  protected readonly busy = signal(false);

  protected readonly reviewRequest: ConfirmRequest = {
    heading: 'Riesame delle abilitazioni',
    text: 'Confermi di aver controllato chi può lavorare su questa iniziativa e fino a quando?',
    confirmLabel: 'Registra il riesame',
    action: () => this.store.review(),
    done: () => this.message.set('Riesame registrato.'),
  };

  protected readonly hasTeachers = computed(() =>
    this.store.grants().some((g) => g.role === 'teacher'),
  );

  /** A principal's grant has no period: the server ignores its dates. */
  private readonly rows = computed(() => {
    const self = this.session.session()?.user.id;
    const manager = this.initiative().created_by;
    return this.store.grants().map((grant) => {
      const teacher = grant.role === 'teacher';
      return {
        grant,
        name: fullName(grant),
        from: teacher ? itDate(grant.starts_on) : '—',
        to: teacher ? itDate(grant.ends_on) : '—',
        state: grantStateLabel(grant),
        canEdit: teacher,
        canRevoke: teacher || (grant.user_id !== self && grant.user_id !== manager),
      };
    });
  });

  protected readonly pager = createPager(this.rows);

  ngOnInit(): void {
    void this.store.load(this.initiative());
  }

  protected async openPeriod(grant: Grant | null): Promise<void> {
    await this.perform(async () => {
      await this.store.loadUsers();
      this.dialog.set({ kind: 'period', grant });
      return '';
    });
  }

  protected openRevoke(grant: Grant): void {
    this.message.set('');
    this.error.set('');
    this.dialog.set({ kind: 'revoke', grant });
  }

  protected revokeAction(grant: Grant): (reason: string) => Promise<void> {
    return (reason) => this.store.revoke(grant, reason);
  }

  protected onClosed(done: boolean, message: string): void {
    this.dialog.set(null);
    if (done) this.message.set(message);
  }

  protected openReview(): void {
    this.message.set('');
    this.error.set('');
    this.dialog.set({ kind: 'review' });
  }

  private async perform(operation: () => Promise<string>): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.message.set('');
    this.error.set('');
    try {
      this.message.set(await operation());
    } catch (error) {
      this.error.set(accessError(error) ?? '');
    } finally {
      this.busy.set(false);
    }
  }
}

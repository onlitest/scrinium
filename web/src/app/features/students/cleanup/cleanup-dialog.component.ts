import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { apiErrorCode, StudentCleanup, StudentCleanupResult } from '../../../core/api';
import { FingerprintComparisons } from '../../../core/access/fingerprint-comparisons';
import { displayName } from '../../../core/students/profile';
import { ModalDialogComponent } from '../../../shared/modal-dialog.component';
import {
  COMPARE_FIRST,
  FingerprintComparisonsComponent,
} from '../../access/fingerprint-comparisons.component';
import { backupError } from '../../backup/backup-errors';
import { findTemplate } from '../../initiatives/templates/registry';
import { StudentsStore } from '../students.store';
import { CleanupDoneComponent } from './cleanup-done.component';
import { deleteStudents, enrolledWarning, studentsDeleted, willDelete } from './cleanup-texts';
import { StudentCleanupService } from './student-cleanup.service';

/** Errors after which the list has to be read, and checked, again. */
const LIST_CHANGED = ['stale_snapshot', 'nothing_to_clean'];

/** «Pulisci gli studenti» (US-15): who is deleted, confirmation, then the old backups. */
@Component({
  selector: 'app-cleanup-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [StudentCleanupService],
  imports: [
    RouterLink,
    ModalDialogComponent,
    FingerprintComparisonsComponent,
    CleanupDoneComponent,
  ],
  template: `
    <app-modal-dialog heading="Pulisci gli studenti" (dismissed)="dismiss()">
      @if (result(); as r) {
        <app-cleanup-done [result]="r" (finished)="onFinished(r, $event)" />
      } @else {
        <form (submit)="cleanUp($event)" novalidate>
          @if (loading()) {
            <p role="status">Caricamento…</p>
          } @else if (preview(); as p) {
            @if (p.student_ids.length === 0) {
              <p>Non ci sono studenti da cancellare.</p>
            } @else {
              <p>{{ text.willDelete(p.student_ids.length, p.kept) }}</p>
              <ul class="names" tabindex="0" aria-label="Studenti da cancellare">
                @for (name of names(); track $index) {
                  <li>{{ name }}</li>
                }
              </ul>
              @if (p.enrolled > 0) {
                <p class="alert" role="alert">{{ text.enrolledWarning(p.enrolled) }}</p>
              }
              @for (w of toWithdraw(); track w.initiative_id) {
                <p class="alert">
                  Account da sospendere su {{ w.platform }}: {{ w.credentials }}.
                  <a [routerLink]="['/iniziative', w.initiative_id]">{{ w.name }}</a>. Esporta il
                  file per sospenderli prima di cancellare gli studenti: dopo non si può più fare.
                </p>
              }
              <p>
                Scrinium cambia anche la chiave dell'anagrafica e salva un backup prima e dopo. Chi
                sta usando Scrinium in questo momento dovrà accedere di nuovo.
              </p>
              <app-fingerprint-comparisons [comparisons]="comparisons" />
              <label class="check">
                <input
                  type="checkbox"
                  required
                  [checked]="checked()"
                  [disabled]="busy()"
                  (change)="checked.set($any($event.target).checked)"
                />
                Ho controllato l'elenco: questi studenti vanno cancellati
              </label>
            }
          }
          <div role="status">
            @if (busy()) {
              <p>Cancellazione in corso: non chiudere l'app.</p>
            }
          </div>
          @if (error()) {
            <p class="alert" role="alert">{{ error() }}</p>
          }
          <div class="actions">
            <span class="spacer"></span>
            <button class="btn btn-secondary" type="button" [disabled]="busy()" (click)="dismiss()">
              Annulla
            </button>
            @if (preview(); as p) {
              @if (p.student_ids.length > 0) {
                <button class="btn btn-danger" type="submit" [disabled]="!ready()">
                  {{ text.deleteStudents(p.student_ids.length) }}
                </button>
              }
            }
          </div>
        </form>
      }
    </app-modal-dialog>
  `,
  styles: `
    .names {
      max-height: 14rem;
      margin: 0 0 1rem;
      padding: 0.5rem 1rem 0.5rem 2rem;
      overflow-y: auto;
      border: 1px solid var(--line);
      border-radius: var(--radius);
    }
  `,
})
export class CleanupDialogComponent implements OnInit {
  /** The dialog is closed: a message for the page, or null if nothing was deleted. */
  readonly closed = output<string | null>();

  private readonly service = inject(StudentCleanupService);
  private readonly store = inject(StudentsStore);
  private readonly done = viewChild(CleanupDoneComponent);
  protected readonly text = { deleteStudents, enrolledWarning, willDelete };

  protected readonly loading = signal(true);
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly checked = signal(false);
  protected readonly preview = signal<StudentCleanup | null>(null);
  protected readonly toWithdraw = computed(() =>
    (this.preview()?.to_withdraw ?? []).flatMap((w) => {
      const template = findTemplate(w.template_id);
      return template ? [{ ...w, platform: template.shortLabel }] : [];
    }),
  );
  protected readonly result = signal<StudentCleanupResult | null>(null);
  protected readonly comparisons = new FingerprintComparisons();
  protected readonly names = signal<string[]>([]);
  protected readonly ready = computed(
    () => !this.busy() && !this.loading() && this.checked() && this.comparisons.complete(),
  );

  ngOnInit(): void {
    void this.load();
  }

  protected async cleanUp(event: Event): Promise<void> {
    event.preventDefault();
    const preview = this.preview();
    if (!preview || !this.ready()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      const outcome = await this.service.cleanUp(preview.student_ids, this.comparisons.compared());
      if (outcome.status === 'compare') {
        this.comparisons.add(outcome.holders);
        this.error.set(COMPARE_FIRST);
        return;
      }
      this.result.set(outcome.result);
      void this.store.load();
    } catch (error) {
      if (LIST_CHANGED.includes(apiErrorCode(error) ?? '')) {
        await this.store.load(); // The names of students added in the meantime.
        await this.load();
        this.error.set('I dati sono cambiati nel frattempo. Riprova.');
      } else {
        this.error.set(backupError(error) ?? '');
      }
    } finally {
      this.busy.set(false);
    }
  }

  protected dismiss(): void {
    const done = this.done();
    if (done) done.later();
    else if (!this.busy()) this.closed.emit(null);
  }

  protected onFinished(result: StudentCleanupResult, backupsDeleted: boolean): void {
    const text = studentsDeleted(result.deleted);
    this.closed.emit(backupsDeleted ? `${text} Backup precedenti cancellati.` : text);
  }

  /** Reads who would be deleted; what was ticked for another list does not count. */
  private async load(): Promise<void> {
    this.loading.set(true);
    this.checked.set(false);
    this.error.set('');
    try {
      const [preview, holders] = await Promise.all([
        this.service.preview(),
        // Only a preview: the cleanup checks the holders again.
        this.service.holdersToCompare().catch(() => []),
      ]);
      this.comparisons.set(holders);
      this.names.set(this.namesOf(preview.student_ids));
      this.preview.set(preview);
    } catch (error) {
      this.preview.set(null);
      this.error.set(backupError(error) ?? '');
    } finally {
      this.loading.set(false);
    }
  }

  /** Sorted; a student added since the page was loaded, or unreadable, is «—». */
  private namesOf(ids: string[]): string[] {
    const names = this.store.students(ids).map((row) => displayName(row.profile) || '—');
    return [...names, ...Array<string>(ids.length - names.length).fill('—')];
  }
}

import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { httpStatus } from '../../core/api';
import { itDateTime } from '../../shared/date-time';
import { backupError, FOLDER_UNAVAILABLE } from './backup-errors';
import { BackupStore } from './backup.store';

/**
 * «Backup» on `/backup` (US-32): folder, last backup and one main action,
 * «Scegli una cartella» until there is a folder, then «Fai un backup ora».
 */
@Component({
  selector: 'app-backup-section',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="card" aria-labelledby="bk-title">
      <h2 id="bk-title">Backup</h2>
      @if (store.status(); as s) {
        <dl>
          <dt>Cartella</dt>
          <dd class="folder">
            <span>{{ s.folder ?? 'Nessuna cartella scelta' }}</span>
            @if (s.folder && store.canChooseFolder()) {
              <button
                class="btn btn-secondary btn-small"
                type="button"
                aria-label="Modifica la cartella"
                [disabled]="busy()"
                (click)="chooseFolder()"
              >
                Modifica
              </button>
            }
          </dd>
          <dt>Ultimo backup</dt>
          <dd>{{ s.last_backup ? when(s.last_backup.created_at) : 'Mai' }}</dd>
        </dl>
        @if (s.folder_managed) {
          <p>La cartella è impostata da chi gestisce il server.</p>
        } @else if (!store.canChooseFolder()) {
          <p>La cartella si sceglie dall'app desktop di Scrinium.</p>
        }
        @if (notice()) {
          <p class="notice">{{ notice() }}</p>
        }
        <p>
          Ogni giorno in cui usi l'app viene salvato un backup, se la cartella è raggiungibile.
          Scrinium conserva i backup degli ultimi 30 giorni e cancella quelli più vecchi, ma ne
          tiene sempre almeno 10.
        </p>
        <p>Per ripristinarlo su un altro PC serve il foglio di recupero.</p>
      }
      <div role="status">
        @if (message()) {
          <p [class.success]="!busy()">{{ message() }}</p>
        }
      </div>
      @if (error()) {
        <p class="alert" role="alert">{{ error() }}</p>
      }
      @if (store.status()?.folder) {
        <div class="actions">
          <button class="btn" type="button" [disabled]="busy()" (click)="backUp()">
            Fai un backup ora
          </button>
        </div>
      } @else if (store.canChooseFolder()) {
        <div class="actions">
          <button class="btn" type="button" [disabled]="busy()" (click)="chooseFolder()">
            Scegli una cartella
          </button>
        </div>
      }
    </section>
  `,
  styles: `
    dl {
      display: grid;
      grid-template-columns: max-content 1fr;
      align-items: baseline;
      gap: 0.25rem 1rem;
      margin: 0 0 1rem;
    }
    dt {
      font-weight: 600;
    }
    dd {
      margin: 0;
    }
    .folder {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      gap: 0.25rem 0.75rem;
    }
    .folder span {
      min-width: 0;
      overflow-wrap: anywhere;
    }
  `,
})
export class BackupSectionComponent {
  protected readonly store = inject(BackupStore);
  protected readonly when = itDateTime;
  protected readonly busy = signal(false);
  protected readonly message = signal('');
  protected readonly error = signal('');

  /** What is wrong already, unless an error of the last operation says it. */
  protected readonly notice = computed(() => {
    const status = this.store.status();
    if (!status || this.error()) return '';
    if (status.folder && !status.folder_available) return FOLDER_UNAVAILABLE;
    return status.last_error
      ? `L'ultimo tentativo, il ${itDateTime(status.last_error.occurred_at)}, non è riuscito.`
      : '';
  });

  protected backUp(): Promise<void> {
    return this.run('Backup in corso…', async () => {
      await this.store.backUp();
      return 'Backup salvato e verificato.';
    });
  }

  protected chooseFolder(): Promise<void> {
    return this.run('', async () =>
      (await this.store.chooseFolder()) ? 'Cartella dei backup scelta.' : '',
    );
  }

  /** Runs an operation that resolves its success message. */
  private async run(progress: string, operation: () => Promise<string>): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    this.message.set(progress);
    try {
      this.message.set(await operation());
    } catch (error) {
      this.message.set('');
      this.error.set(
        httpStatus(error) === 400
          ? 'Questa cartella non si può usare: scegline una esistente in cui si possa scrivere.'
          : (backupError(error) ?? ''),
      );
    } finally {
      this.busy.set(false);
    }
  }
}

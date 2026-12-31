import { HttpErrorResponse } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  ElementRef,
  inject,
  Injector,
  signal,
} from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { ApiErrorBody, apiErrorCode, httpStatus } from '../../core/api';
import { SessionService } from '../../core/session/session.service';
import { itDateCommaTime } from '../../shared/date-time';
import { focusHeading } from '../../shared/focus-heading';
import { checkWords } from '../../shared/word-entry';
import { WordEntryComponent } from '../../shared/word-entry.component';
import { RestoreFlowService } from './restore-flow.service';
import { BrandComponent } from '../../shared/brand.component';

const EPOCH_KEY_MISMATCH = 'La chiave dei backup non è quella di questo file.';

const ERRORS: Record<string, string> = {
  backup_invalid: 'Il file non è un backup valido o è danneggiato.',
  backup_too_new:
    "Il backup è stato fatto con una versione più recente di Scrinium: aggiorna l'app.",
  epoch_key_mismatch: EPOCH_KEY_MISMATCH,
  invalid_request: 'Scrivi le 24 parole della chiave dei backup di ogni anno.',
  not_found: 'Il file caricato è scaduto: sceglilo di nuovo.',
};

/** `/ripristino` (US-33): file, epoch keys, outcome. Only while no school exists. */
@Component({
  selector: 'app-restore-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [RestoreFlowService],
  imports: [BrandComponent, RouterLink, WordEntryComponent],
  template: `
    <main class="page-center">
      <app-brand />
      <section class="card">
        @if (done()) {
          <h1>Backup ripristinato</h1>
          <p>Entra con lo username, la password e il codice di sempre.</p>
          <p>Scegli di nuovo la cartella dei backup.</p>
          <div class="actions">
            <span class="spacer"></span>
            <button class="btn" type="button" (click)="login()">Accedi</button>
          </div>
        } @else {
          <h1>Ripristina un backup</h1>
          @if (flow.candidate(); as c) {
            <p>
              <strong>Backup del {{ when(c.created_at) }} · {{ c.school_name }}</strong>
            </p>
            <p>
              Scrivi le 24 parole che trovi sotto «Chiave dei backup» nel foglio di recupero di ogni
              anno. Nei fogli meno recenti si chiama «Chiave di epoca».
            </p>
            <form (submit)="restore($event)" novalidate>
              @for (year of flow.years(); track year.id; let i = $index) {
                <app-word-entry
                  [heading]="'Chiave dei backup dell\\'anno ' + year.label"
                  [words]="year.words"
                  [disabled]="busy()"
                  (wordsChange)="flow.setWords(year.id, $event)"
                />
                @if (mismatched().has(i)) {
                  <p class="alert" role="alert">{{ mismatchText }}</p>
                }
              }
              @if (error()) {
                <p class="alert" role="alert">{{ error() }}</p>
              }
              <div class="actions">
                <button
                  class="btn btn-secondary"
                  type="button"
                  [disabled]="busy()"
                  (click)="chooseAgain()"
                >
                  Indietro
                </button>
                <span class="spacer"></span>
                @if (busy()) {
                  <span role="status">Ripristino in corso…</span>
                }
                <button class="btn" type="submit" [disabled]="busy() || !wordsReady()">
                  Ripristina
                </button>
              </div>
            </form>
          } @else {
            <p>
              Servono il file di backup e il foglio di recupero degli anni che contiene. Alla fine
              troverai studenti, iniziative e account com'erano al momento del backup.
            </p>
            <form (submit)="upload($event)" novalidate>
              <div class="field">
                <label for="rs-file">File di backup</label>
                <input
                  id="rs-file"
                  type="file"
                  aria-describedby="rs-file-hint"
                  [disabled]="busy()"
                  (change)="onFile($event)"
                />
                <span id="rs-file-hint" class="hint">Il nome termina con «.scrinium-backup».</span>
              </div>
              @if (error()) {
                <p class="alert" role="alert">{{ error() }}</p>
              }
              <div class="actions">
                <a class="btn btn-secondary" routerLink="/primo-avvio">Indietro</a>
                <span class="spacer"></span>
                @if (busy()) {
                  <span role="status">Controllo del file…</span>
                }
                <button class="btn" type="submit" [disabled]="busy() || !file()">Avanti</button>
              </div>
            </form>
          }
        }
      </section>
    </main>
  `,
})
export class RestorePageComponent {
  protected readonly flow = inject(RestoreFlowService);
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  protected readonly when = itDateCommaTime;
  protected readonly mismatchText = EPOCH_KEY_MISMATCH;
  protected readonly file = signal<File | null>(null);
  protected readonly busy = signal(false);
  protected readonly done = signal(false);
  protected readonly error = signal('');
  /** Indexes of the years whose epoch key is not the one of the backup. */
  protected readonly mismatched = signal<ReadonlySet<number>>(new Set());
  protected readonly wordsReady = computed(() =>
    this.flow.years().every((year) => checkWords(year.words).checksumOk),
  );

  protected onFile(event: Event): void {
    this.file.set((event.target as HTMLInputElement).files?.[0] ?? null);
    this.error.set('');
  }

  protected chooseAgain(): void {
    this.clearErrors();
    this.file.set(null);
    this.flow.reset();
    this.focus();
  }

  protected async upload(event: Event): Promise<void> {
    event.preventDefault();
    const file = this.file();
    if (!file) return;
    await this.run(async () => {
      await this.flow.upload(file);
      this.file.set(null);
      this.focus();
    });
  }

  protected async restore(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.wordsReady()) return;
    await this.run(async () => {
      await this.flow.restore();
      this.done.set(true);
      this.focus();
    });
  }

  protected login(): void {
    void this.session.startLogin('/dashboard');
  }

  private async run(operation: () => Promise<void>): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.clearErrors();
    try {
      await operation();
    } catch (error) {
      await this.report(error);
    } finally {
      this.busy.set(false);
    }
  }

  private async report(error: unknown): Promise<void> {
    const code = apiErrorCode(error) ?? '';
    if (code === 'already_configured') {
      await this.router.navigateByUrl('/dashboard');
      return;
    }
    if (code === 'not_found') this.flow.reset();
    if (code === 'epoch_key_mismatch') {
      const years = mismatchedYears(error);
      this.mismatched.set(years);
      if (years.size > 0) return;
    }
    this.error.set(
      httpStatus(error) === 413
        ? 'Il file è troppo grande per essere un backup di Scrinium.'
        : (ERRORS[code] ?? 'Ripristino non riuscito: riprova tra poco.'),
    );
  }

  private clearErrors(): void {
    this.error.set('');
    this.mismatched.set(new Set());
  }

  private focus(): void {
    focusHeading(this.host.nativeElement, this.injector);
  }
}

/** The years named by the `fields` of `epoch_key_mismatch` (`epoch_keys[<i>].epoch_key`). */
function mismatchedYears(error: unknown): Set<number> {
  const body = (error as HttpErrorResponse).error as Partial<ApiErrorBody> | null;
  return new Set(
    Object.keys(body?.error?.fields ?? {}).flatMap((field) => {
      const match = /^epoch_keys\[(\d+)\]/.exec(field);
      return match ? [Number(match[1])] : [];
    }),
  );
}

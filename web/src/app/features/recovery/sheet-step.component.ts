import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  output,
  signal,
} from '@angular/core';
import { apiErrorCode } from '../../core/api';
import { CryptoError } from '../../core/crypto';
import { checkWords, emptyWords } from '../../shared/word-entry';
import { WordEntryComponent } from '../../shared/word-entry.component';
import { RecoveryFlowService, SheetAlreadyAddedError } from './recovery-flow.service';

/**
 * Step 1 «Usa il foglio di recupero»: the words of the recovery key, then the
 * sheets of the other open years, if any.
 */
@Component({
  selector: 'app-sheet-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [WordEntryComponent],
  template: `
    <h1>Usa il foglio di recupero</h1>
    @if (missingYears().length && !adding()) {
      <p class="success" role="status">Foglio riconosciuto.</p>
      @for (label of missingYears(); track label) {
        <p>Per recuperare anche l'anno {{ label }} aggiungi il suo foglio.</p>
      }
      <p>Senza quel foglio le chiavi di quell'anno dovrà darle un altro dirigente.</p>
      <div class="actions">
        <button class="btn btn-secondary" type="button" (click)="adding.set(true)">
          Aggiungi un foglio
        </button>
        <span class="spacer"></span>
        <button class="btn" type="button" (click)="next.emit()">Continua senza</button>
      </div>
    } @else {
      <p>
        Serve il foglio conservato in cassaforte. Lo può usare solo il dirigente. Se sei un docente,
        chiedi al dirigente un nuovo invito.
      </p>
      <p>Scrivi le 24 parole che trovi sotto «Chiave di recupero».</p>
      <form (submit)="submit($event)" novalidate>
        <app-word-entry heading="Chiave di recupero" [(words)]="words" [disabled]="busy()" />
        @if (error()) {
          <p class="alert" role="alert">{{ error() }}</p>
        }
        <div class="actions">
          @if (adding()) {
            <button class="btn btn-secondary" type="button" [disabled]="busy()" (click)="cancel()">
              Indietro
            </button>
          }
          <span class="spacer"></span>
          @if (busy()) {
            <span role="status">Verifica del foglio…</span>
          }
          <button class="btn" type="submit" [disabled]="busy() || !ready()">Avanti</button>
        </div>
      </form>
    }
  `,
})
export class SheetStepComponent {
  /** Emitted once the sheets are accepted and no other one is wanted. */
  readonly next = output<void>();

  private readonly flow = inject(RecoveryFlowService);
  protected readonly words = signal(emptyWords());
  protected readonly adding = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly ready = computed(() => checkWords(this.words()).checksumOk);
  protected readonly missingYears = computed(() => this.flow.material()?.missing_years ?? []);

  protected cancel(): void {
    this.words.set(emptyWords());
    this.error.set('');
    this.adding.set(false);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy() || !this.ready()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      await this.flow.addSheet(this.words());
      this.words.set(emptyWords());
      this.adding.set(false);
      if (this.missingYears().length === 0) this.next.emit();
    } catch (error) {
      this.error.set(sheetError(error));
    } finally {
      this.busy.set(false);
    }
  }
}

function sheetError(error: unknown): string {
  if (error instanceof SheetAlreadyAddedError) return 'Hai già inserito questo foglio.';
  // Valid words that are not a P-256 key: they come from something else.
  if (error instanceof CryptoError || apiErrorCode(error) === 'unknown_recovery_key') {
    return 'Questo foglio non è valido per nessun anno aperto.';
  }
  return 'Non è stato possibile verificare il foglio: riprova tra poco.';
}

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  output,
  signal,
} from '@angular/core';
import { FingerprintComparisonsComponent } from '../../access/fingerprint-comparisons.component';
import { closingActionLabel } from './closing-actions';
import { SkippedHoldersComponent } from './skipped-holders.component';
import { YearClosingStore } from './year-closing.store';

/** Step 3 «Conferma»: summary, fingerprints to compare and the typed label. */
@Component({
  selector: 'app-confirm-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [FingerprintComparisonsComponent, SkippedHoldersComponent],
  template: `
    <h2>Conferma</h2>
    <form (submit)="submit($event)" novalidate>
      <p>
        Verranno distrutte le credenziali e le chiavi dell'anno <strong>{{ label() }}</strong>.
      </p>
      @if (store.decisions().length) {
        <dl>
          @for (d of store.decisions(); track d.initiative.id) {
            <dt>{{ d.initiative.name }}</dt>
            <dd>
              {{ d.action ? actionLabel(d.action) : '—' }}
              <br />
              <span class="hint">Motivazione: {{ d.reason.trim() }}</span>
            </dd>
          }
        </dl>
      }
      <app-skipped-holders [holders]="store.skipped()" />
      <app-fingerprint-comparisons [comparisons]="store.comparisons" />
      <p class="alert"><strong>L'operazione non si può annullare.</strong></p>
      <div class="field">
        <label for="cy-label">Scrivi {{ label() }} per confermare</label>
        <input
          id="cy-label"
          type="text"
          inputmode="numeric"
          autocomplete="off"
          [readOnly]="store.busy()"
          [value]="typed()"
          (input)="typed.set($any($event.target).value)"
        />
      </div>
      <div role="status">
        @if (store.busy()) {
          <p>Chiusura in corso: non chiudere l'app.</p>
        }
      </div>
      @if (store.error()) {
        <p class="alert" role="alert">{{ store.error() }}</p>
      }
      <div class="actions">
        <button
          class="btn btn-secondary"
          type="button"
          [disabled]="store.busy()"
          (click)="store.back()"
        >
          Indietro
        </button>
        <span class="spacer"></span>
        <button
          class="btn btn-secondary"
          type="button"
          [disabled]="store.busy()"
          (click)="cancelled.emit()"
        >
          Annulla
        </button>
        <button class="btn btn-danger" type="submit" [disabled]="!ready()">
          Chiudi l'anno e distruggi le chiavi
        </button>
      </div>
    </form>
  `,
  styles: `
    dt {
      font-weight: 600;
    }
    dd {
      margin: 0 0 0.75rem;
      overflow-wrap: anywhere;
    }
    .hint {
      color: var(--ink-soft);
    }
  `,
})
export class ConfirmStepComponent {
  readonly cancelled = output<void>();
  protected readonly store = inject(YearClosingStore);
  protected readonly actionLabel = closingActionLabel;
  protected readonly typed = signal('');
  protected readonly label = computed(() => this.store.closing()?.school_year.label ?? '');
  protected readonly ready = computed(
    () =>
      !this.store.busy() &&
      this.typed().trim() === this.label() &&
      this.store.comparisons.complete(),
  );

  protected submit(event: Event): void {
    event.preventDefault();
    if (this.ready()) void this.store.close();
  }
}

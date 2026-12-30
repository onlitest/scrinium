import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  computed,
  ElementRef,
  input,
  output,
  viewChild,
} from '@angular/core';
import { CREDENTIAL_STATUS_LABELS } from '../initiatives/initiative-labels';
import { MarkedTextComponent } from '../initiatives/print/marked-text.component';
import { FoundCredential } from './lookup.store';

/** «Risultato» of a lookup, with the countdown. Takes the focus when it appears. */
@Component({
  selector: 'app-lookup-result',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MarkedTextComponent],
  template: `
    <section class="card" aria-labelledby="lk-result">
      <h2 id="lk-result" #heading tabindex="-1">Risultato</h2>
      <dl>
        <div>
          <dt>Studente</dt>
          <dd>{{ found().studentName }}</dd>
        </div>
        <div>
          <dt>Classe</dt>
          <dd>{{ found().classNames }}</dd>
        </div>
        <div>
          <dt>Iniziativa</dt>
          <dd>{{ found().initiativeName }}</dd>
        </div>
        <div>
          <dt>Nome utente IA</dt>
          <dd><app-marked-text class="secret" [text]="found().aiId" label="Nome utente IA" /></dd>
        </div>
        <div>
          <dt>Stato della credenziale</dt>
          <dd>{{ statusLabels[found().status] }}</dd>
        </div>
      </dl>
      <div class="actions">
        <span class="timer" role="timer">Sparisce tra {{ countdown() }}</span>
        <span class="spacer"></span>
        <button class="btn btn-secondary" type="button" (click)="dismissed.emit()">
          Nascondi subito
        </button>
      </div>
    </section>
  `,
  styles: `
    section {
      max-width: 40rem;
      margin-top: 1.5rem;
      border-color: var(--accent);
    }
    section,
    .secret {
      -webkit-user-select: none;
      user-select: none;
    }
    dl {
      margin: 0;
    }
    dl > div {
      margin-bottom: 0.75rem;
    }
    dt {
      font-size: 0.875rem;
      color: var(--ink-soft);
    }
    dd {
      margin: 0;
      font-weight: 600;
    }
    .secret {
      --font-size: 1.25rem;
    }
    .timer {
      align-self: center;
      color: var(--ink-soft);
      font-variant-numeric: tabular-nums;
    }
  `,
})
export class LookupResultComponent {
  readonly found = input.required<FoundCredential>();
  readonly secondsLeft = input.required<number>();
  /** «Nascondi subito». */
  readonly dismissed = output<void>();

  protected readonly statusLabels = CREDENTIAL_STATUS_LABELS;
  private readonly heading = viewChild.required<ElementRef<HTMLElement>>('heading');

  /** `M:SS`. */
  protected readonly countdown = computed(() => {
    const s = this.secondsLeft();
    return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
  });

  constructor() {
    afterNextRender(() => this.heading().nativeElement.focus());
  }
}

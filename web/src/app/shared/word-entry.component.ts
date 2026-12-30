import {
  ChangeDetectionStrategy,
  Component,
  computed,
  ElementRef,
  inject,
  input,
  model,
  signal,
} from '@angular/core';
import { RECOVERY_WORD_COUNT, RECOVERY_WORDS } from '../core/crypto';
import { checkWords, fillWords, splitPastedWords } from './word-entry';

let nextId = 0;

/**
 * The 24 words of a key of the recovery sheet (spec fetta-4 §8): a group named
 * `heading` with the fields «Parola 1»…«Parola 24», suggestions from the
 * word list and paste of several words at once. The words are secrets: they
 * live in the `words` of the parent, which must drop them when done.
 */
@Component({
  selector: 'app-word-entry',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <fieldset [disabled]="disabled()">
      <legend>{{ heading() }}</legend>
      <div class="grid">
        @for (i of indexes; track i) {
          <div class="word">
            <label [for]="id + '-' + i">Parola {{ i + 1 }}</label>
            <input
              [id]="id + '-' + i"
              type="text"
              autocomplete="off"
              autocapitalize="none"
              spellcheck="false"
              [attr.list]="id + '-list'"
              [attr.aria-invalid]="shownInvalid().has(i) ? 'true' : null"
              [attr.aria-describedby]="shownInvalid().has(i) ? id + '-error-' + i : null"
              [value]="words()[i]"
              (input)="set(i, $any($event.target).value)"
              (blur)="leave(i)"
              (paste)="paste(i, $event)"
            />
            @if (shownInvalid().has(i)) {
              <span class="error" [id]="id + '-error-' + i">Parola non presente nell'elenco</span>
            }
          </div>
        }
      </div>
      <datalist [id]="id + '-list'">
        @for (word of wordList; track word) {
          <option [value]="word"></option>
        }
      </datalist>
    </fieldset>
    @if (checksumError()) {
      <p class="alert" role="alert">
        Le parole non corrispondono: controlla di averle scritte tutte e nell'ordine giusto.
      </p>
    }
  `,
  styles: `
    :host {
      display: block;
      margin: 1rem 0;
    }
    fieldset {
      min-width: 0;
      margin: 0;
      padding: 1rem;
      border: 1px solid var(--line);
      border-radius: var(--radius);
    }
    legend {
      padding: 0 0.4rem;
      font-weight: 700;
    }
    .grid {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(9.5rem, 1fr));
      gap: 0.75rem;
    }
    .word {
      display: flex;
      flex-direction: column;
      gap: 0.2rem;
      min-width: 0;
    }
    label {
      font-size: 0.875rem;
      color: var(--ink-soft);
    }
    input {
      width: 100%;
      font-family: var(--mono);
    }
    .error {
      font-size: 0.875rem;
      font-weight: 600;
      color: var(--danger);
    }
  `,
})
export class WordEntryComponent {
  /** Name of the key on the sheet, also the accessible name of the group. */
  readonly heading = input.required<string>();
  /** The 24 words as typed. */
  readonly words = model.required<string[]>();
  readonly disabled = input(false);

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  protected readonly id = `words-${++nextId}`;
  protected readonly indexes = Array.from({ length: RECOVERY_WORD_COUNT }, (_, i) => i);
  protected readonly wordList = RECOVERY_WORDS;

  /** Fields the user has left: only these show an error. */
  private readonly left = signal<ReadonlySet<number>>(new Set());
  private readonly check = computed(() => checkWords(this.words()));
  protected readonly shownInvalid = computed(
    () => new Set(this.check().invalid.filter((i) => this.left().has(i))),
  );
  protected readonly checksumError = computed(() => {
    const { complete, invalid, checksumOk } = this.check();
    return complete && invalid.length === 0 && !checksumOk;
  });

  protected set(index: number, value: string): void {
    this.words.update((words) => words.map((word, i) => (i === index ? value : word)));
  }

  protected leave(index: number): void {
    this.left.update((left) => new Set(left).add(index));
  }

  /** Pastes the words without line numbers; the extra ones fill the following fields. */
  protected paste(index: number, event: ClipboardEvent): void {
    const pasted = splitPastedWords(event.clipboardData?.getData('text') ?? '');
    if (pasted.length === 0) return;
    event.preventDefault();
    this.words.update((words) => fillWords(words, index, pasted));
    const last = Math.min(index + pasted.length, RECOVERY_WORD_COUNT) - 1;
    for (let i = index; i < last; i++) this.leave(i);
    this.host.nativeElement.querySelector<HTMLElement>(`#${this.id}-${last}`)?.focus();
  }
}

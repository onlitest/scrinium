import { ChangeDetectionStrategy, Component, computed, input, output, signal } from '@angular/core';
import { LookupReason } from '../../core/api';
import { LookupReasonFieldsComponent } from './lookup-reason-fields.component';
import { LookupQuery } from './lookup.store';
import { RequiredNoteComponent } from '../../shared/required-note.component';

/** Form of `/ricerca`: the pseudonym, the reason and the note. */
@Component({
  selector: 'app-lookup-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RequiredNoteComponent, LookupReasonFieldsComponent],
  template: `
    <form class="card" (submit)="submit($event)" novalidate>
      <app-required-note />
      <div class="field">
        <label for="lk-text">Nome utente IA</label>
        <input
          id="lk-text"
          aria-required="true"
          class="mono"
          type="text"
          autocomplete="off"
          autocapitalize="none"
          spellcheck="false"
          [attr.aria-invalid]="textError() ? 'true' : null"
          [attr.aria-describedby]="textError() ? 'lk-text-error' : null"
          [value]="text()"
          (input)="text.set($any($event.target).value)"
        />
        @if (textError(); as e) {
          <span id="lk-text-error" class="error">{{ e }}</span>
        }
      </div>
      <app-lookup-reason-fields [(reason)]="reason" [(note)]="note" [submitted]="submitted()" />
      <div class="actions">
        <button class="btn" type="submit" [disabled]="busy()">Cerca</button>
      </div>
    </form>
  `,
  styles: `
    form {
      max-width: 40rem;
    }
    .mono {
      font-family: var(--mono);
    }
  `,
})
export class LookupFormComponent {
  readonly busy = input(false);
  /** The last search was refused because the text is not a pseudonym. */
  readonly invalidFormat = input(false);
  /** Every press of «Cerca», even with missing fields: the old result must go. */
  readonly attempted = output<void>();
  /** A complete query. */
  readonly search = output<LookupQuery>();

  protected readonly text = signal('');
  protected readonly reason = signal<LookupReason | ''>('');
  protected readonly note = signal('');
  protected readonly submitted = signal(false);

  protected readonly textError = computed(() => {
    if (this.submitted() && this.text().trim() === '') return 'Scrivi il nome utente IA';
    return this.invalidFormat() ? 'Il nome utente IA non ha un formato valido.' : '';
  });

  protected submit(event: Event): void {
    event.preventDefault();
    if (this.busy()) return;
    this.submitted.set(true);
    this.attempted.emit();
    const reason = this.reason();
    if (!reason || !this.text().trim()) return;
    this.search.emit({ kind: 'pseudonym', reason, note: this.note().trim(), text: this.text() });
  }
}

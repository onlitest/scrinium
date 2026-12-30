import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  output,
  signal,
} from '@angular/core';
import { RecoveryMode } from '../../core/api';
import { fullName } from '../teachers/teacher-labels';
import { RecoveryFlowService } from './recovery-flow.service';
import { TakeoverConsequencesComponent } from './takeover-consequences.component';

const OPTIONS: { mode: RecoveryMode; label: string; description: string }[] = [
  {
    mode: 'reset',
    label: 'Recuperare il mio account',
    description:
      'Hai perso la password o il telefono. Scegli una nuova password e registri un nuovo ' +
      'telefono. Username, iniziative e registro restano gli stessi. Nessun account viene ' +
      'revocato.',
  },
  {
    mode: 'takeover',
    label: 'Subentrare come nuovo dirigente',
    description:
      'Prendi servizio al posto di un altro DS. Crei un account tuo e quello del DS precedente ' +
      'viene revocato subito.',
  },
];

/** Step 2 «Che cosa devi fare?»: recover one's own account or take over (US-34). */
@Component({
  selector: 'app-choice-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [TakeoverConsequencesComponent],
  template: `
    <h1 id="rc-title">Che cosa devi fare?</h1>
    <form (submit)="submit($event)" novalidate>
      <div role="radiogroup" aria-labelledby="rc-title">
        @for (option of options; track option.mode) {
          <div class="option" [class.selected]="mode() === option.mode">
            <label class="check">
              <input
                type="radio"
                name="rc-mode"
                [value]="option.mode"
                [checked]="mode() === option.mode"
                [attr.aria-describedby]="'rc-' + option.mode"
                (change)="mode.set(option.mode)"
              />
              {{ option.label }}
            </label>
            <p [id]="'rc-' + option.mode">{{ option.description }}</p>
          </div>
        }
      </div>
      @if (mode(); as m) {
        <div class="field">
          <label for="rc-principal">{{
            m === 'reset' ? 'Il tuo account' : 'DS da sostituire'
          }}</label>
          <select id="rc-principal" (change)="principalId.set($any($event.target).value)">
            @if (principals().length !== 1) {
              <option value="" [selected]="principalId() === ''">Scegli…</option>
            }
            @for (p of principals(); track p.id) {
              <option [value]="p.id" [selected]="principalId() === p.id">
                {{ name(p) }} ({{ p.username }})
              </option>
            }
          </select>
        </div>
      }
      <div aria-live="polite">
        @if (mode() === 'takeover' && principal(); as p) {
          <app-takeover-consequences [name]="name(p)" />
        }
      </div>
      <div class="actions">
        <span class="spacer"></span>
        <button class="btn" type="submit" [disabled]="!mode() || !principal()">Avanti</button>
      </div>
    </form>
  `,
  styles: `
    .option {
      margin-bottom: 0.75rem;
      padding: 0.5rem 1rem 0.75rem;
      border: 1px solid var(--line);
      border-radius: var(--radius);
    }
    .option.selected {
      border-color: var(--accent);
      background: var(--accent-soft);
    }
    .option p {
      margin: 0 0 0 2rem;
    }
    .field {
      margin-top: 1.25rem;
    }
  `,
})
export class ChoiceStepComponent implements OnInit {
  readonly next = output<void>();

  private readonly flow = inject(RecoveryFlowService);
  protected readonly options = OPTIONS;
  protected readonly name = fullName;
  protected readonly mode = signal<RecoveryMode | null>(null);
  protected readonly principalId = signal('');
  protected readonly principals = computed(() => this.flow.material()?.principals ?? []);
  protected readonly principal = computed(
    () => this.principals().find((p) => p.id === this.principalId()) ?? null,
  );

  ngOnInit(): void {
    const principals = this.principals();
    const choice = this.flow.choice();
    this.mode.set(choice?.mode ?? null);
    this.principalId.set(choice?.principal.id ?? (principals.length === 1 ? principals[0].id : ''));
  }

  protected submit(event: Event): void {
    event.preventDefault();
    const mode = this.mode();
    const principal = this.principal();
    if (!mode || !principal) return;
    this.flow.choose(mode, principal);
    this.next.emit();
  }
}

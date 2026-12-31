import {
  ChangeDetectionStrategy,
  Component,
  computed,
  ElementRef,
  inject,
  Injector,
  afterNextRender,
  linkedSignal,
  model,
  output,
  signal,
} from '@angular/core';
import { firstValueFrom } from 'rxjs';
import {
  ManagedBy,
  SchoolManagement,
  SchoolManagementApi,
  TechnologyPartner,
} from '../../../core/api';
import { RequiredNoteComponent } from '../../../shared/required-note.component';
import {
  EMPTY_PARTNER,
  normalizePartner,
  PARTNER_FIELDS,
  PartnerField,
  partnerErrors,
} from './partner-fields';

/**
 * «Chi installa e gestisce Scrinium?» (US-40; docs/specs/fetta-8.md §2.8): the
 * choice is explicit, so nothing is selected until the principal answers.
 */
@Component({
  selector: 'app-management-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RequiredNoteComponent],
  template: `
    <form (submit)="save($event)" novalidate>
      <fieldset aria-describedby="mg-hint">
        <legend>Chi installa e gestisce Scrinium?</legend>
        @for (option of options; track option.value) {
          <label class="check">
            <input
              type="radio"
              name="mg-managed-by"
              [value]="option.value"
              [checked]="managedBy() === option.value"
              (change)="choose(option.value)"
            />
            {{ option.label }}
          </label>
        }
        <p id="mg-hint">
          È un partner tecnologico anche chi fa solo assistenza, se può accedere ai dati.
        </p>
      </fieldset>
      @switch (managedBy()) {
        @case ('school') {
          <p>
            La scheda conterrà un'auto-attestazione della scuola, che firma il Dirigente Scolastico.
            Il decreto non prevede questo caso: chiedi prima il parere dell'RPD.
          </p>
        }
        @case ('partner') {
          <p>La scheda conterrà la dichiarazione del partner, che la firma.</p>
          <app-required-note />
          @for (field of fields; track field.name) {
            <div class="field">
              <label [for]="'mg-' + field.name">{{ field.label }}</label>
              <input
                type="text"
                autocomplete="off"
                aria-required="true"
                [id]="'mg-' + field.name"
                [attr.maxlength]="field.max"
                [value]="partner()[field.name]"
                [attr.aria-invalid]="errors()[field.name] ? 'true' : null"
                [attr.aria-describedby]="
                  errors()[field.name] ? 'mg-' + field.name + '-error' : null
                "
                (input)="setField(field.name, $any($event.target).value)"
              />
              @if (errors()[field.name]; as message) {
                <span class="error" [id]="'mg-' + field.name + '-error'">{{ message }}</span>
              }
            </div>
          }
        }
      }
      @if (failed()) {
        <p class="alert" role="alert">Operazione non riuscita: riprova tra poco.</p>
      }
      <div role="status">
        @if (justSaved()) {
          <p class="success">Dati salvati.</p>
        }
      </div>
      <button class="btn" type="submit" [disabled]="busy() || !changed()">Salva</button>
    </form>
  `,
  styles: `
    form {
      max-width: 44rem;
      margin-bottom: 1rem;
    }
    fieldset {
      min-width: 0;
      margin: 0 0 1rem;
      padding: 0.5rem 1rem 0;
      border: 1px solid var(--line);
      border-radius: var(--radius);
    }
    fieldset p {
      margin: 0.5rem 0 0.75rem;
      font-size: 0.875rem;
      color: var(--ink-soft);
    }
    legend {
      padding: 0 0.4rem;
      font-weight: 700;
    }
  `,
})
export class ManagementFormComponent {
  /** As on the server. */
  readonly saved = model.required<SchoolManagement>();
  /** Whether what is on screen differs from what is saved. */
  readonly dirty = output<boolean>();

  private readonly api = inject(SchoolManagementApi);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  protected readonly fields = PARTNER_FIELDS;
  protected readonly options: readonly { value: ManagedBy; label: string }[] = [
    { value: 'school', label: 'La scuola' },
    { value: 'partner', label: 'Un partner tecnologico' },
  ];

  protected readonly managedBy = linkedSignal(() => this.saved().managed_by);
  protected readonly partner = linkedSignal(() => this.saved().partner ?? EMPTY_PARTNER);
  protected readonly changed = computed(() => {
    const [now, before] = [this.managedBy(), this.saved()];
    if (now !== before.managed_by) return true;
    if (now !== 'partner') return false;
    const [typed, stored] = [this.partner(), before.partner ?? EMPTY_PARTNER];
    return PARTNER_FIELDS.some(({ name }) => typed[name] !== stored[name]);
  });
  /** Errors show after the first attempt to save, then follow the typing. */
  private readonly submitted = signal(false);
  protected readonly errors = computed(() =>
    this.submitted() ? partnerErrors(this.partner()) : {},
  );
  protected readonly busy = signal(false);
  protected readonly failed = signal(false);
  protected readonly justSaved = signal(false);

  protected choose(managedBy: ManagedBy): void {
    this.managedBy.set(managedBy);
    this.submitted.set(false);
    this.edited();
  }

  protected setField(name: PartnerField, value: string): void {
    this.partner.update((partner: TechnologyPartner) => ({ ...partner, [name]: value }));
    this.edited();
  }

  private edited(): void {
    this.justSaved.set(false);
    this.dirty.emit(this.changed());
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    const managedBy = this.managedBy();
    if (!managedBy || this.busy() || !this.changed()) return;
    this.failed.set(false);
    this.submitted.set(true);
    const partner = managedBy === 'partner' ? normalizePartner(this.partner()) : null;
    if (partner && Object.keys(partnerErrors(partner)).length > 0) {
      this.focusFirstError();
      return;
    }
    this.busy.set(true);
    try {
      this.saved.set(await firstValueFrom(this.api.update({ managed_by: managedBy, partner })));
      this.submitted.set(false);
      this.edited();
      this.justSaved.set(true);
    } catch {
      this.failed.set(true);
    } finally {
      this.busy.set(false);
    }
  }

  private focusFirstError(): void {
    afterNextRender(
      () => this.host.nativeElement.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus(),
      { injector: this.injector },
    );
  }
}

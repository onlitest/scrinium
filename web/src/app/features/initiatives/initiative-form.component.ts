import { Location, NgComponentOutlet } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  OnInit,
  signal,
} from '@angular/core';
import { Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import {
  ApiErrorBody,
  apiErrorCode,
  Initiative,
  InitiativesApi,
  InitiativeUpdate,
  SchoolYear,
  SchoolYearsApi,
  TemplateParams,
} from '../../core/api';
import {
  type AiIdFormat,
  formatAiId,
  fromBase64Url,
  generateAiId,
  generateDataKey,
  keyIdOf,
  publicKeyFromPrivate,
  toBase64Url,
  wrapKey,
} from '../../core/crypto';
import { KeyringService } from '../../core/session/keyring.service';
import { SessionService } from '../../core/session/session.service';
import { CurrentYearService } from '../../core/years/current-year.service';
import { reloadOnYearChange } from '../../core/years/reload-on-year-change';
import {
  type FieldErrors,
  type FormValues,
  type TextField,
  validate,
} from './initiative-form-values';
import { ID_FORMATS } from './initiative-labels';
import { DeliveryItem } from './print/delivery-layout';
import { DeliverySlipComponent } from './print/delivery-slip.component';
import {
  defaultInstructions,
  instructionsToStore,
  printedInstructions,
} from './print/student-instructions';
import type { InitiativeTemplate, TemplateForm } from './templates/initiative-template';
import { findTemplate } from './templates/registry';
import { RequiredNoteComponent } from '../../shared/required-note.component';
import { GuideLinkComponent } from '../../shared/guide-link.component';

/** Warning under «Finalità», «Coorti» and «Descrizione». */
export const PERSONAL_DATA_WARNING =
  'Non inserire nomi o altri dati personali: questo testo viene riportato nel verbale.';

/** Password of the slip preview; never used for an account. */
const SAMPLE_PASSWORD = 'Abcd2345Efgh';

const SAVE_ERRORS: Record<string, string> = {
  year_not_open: "L'anno scolastico non è aperto.",
  initiative_not_active: "L'iniziativa è scaduta o chiusa: non si può più modificare.",
  not_found: "L'iniziativa non esiste più.",
};

/**
 * «Nuova iniziativa» (`/iniziative/nuova`) and «Modifica iniziativa»
 * (`/iniziative/:id/modifica`), US-16. On creation the browser generates the
 * initiative key and wraps it for the principal and for the year's recovery
 * key; the server only sees wrapped keys. A platform template (US-42) proposes
 * values and adds its own fields.
 */
@Component({
  selector: 'app-initiative-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [GuideLinkComponent, RequiredNoteComponent, DeliverySlipComponent, NgComponentOutlet],
  templateUrl: './initiative-form.component.html',
  styleUrls: ['./initiatives.scss', './initiative-form.component.scss'],
})
export class InitiativeFormComponent implements OnInit {
  /** Route parameter: the initiative to edit; absent on creation. */
  readonly id = input<string>();
  /** Query parameter: the template of a new initiative; unknown is none. */
  readonly modello = input<string>();

  private readonly api = inject(InitiativesApi);
  private readonly yearsApi = inject(SchoolYearsApi);
  private readonly currentYear = inject(CurrentYearService);
  private readonly keyring = inject(KeyringService);
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);
  private readonly location = inject(Location);

  protected readonly template = signal<InitiativeTemplate | null>(null);
  protected readonly templateForm = signal<TemplateForm | null>(null);
  protected readonly formats = computed(() => {
    const accepted = this.templateForm()?.formats;
    return accepted
      ? accepted.map((value) => ID_FORMATS.find((f) => f.value === value)!)
      : ID_FORMATS;
  });
  protected readonly warning = PERSONAL_DATA_WARNING;
  protected readonly state = signal<'loading' | 'ready' | 'no-year' | 'error'>('loading');
  protected readonly year = signal<SchoolYear | null>(null);
  protected readonly values = signal<FormValues>({
    name: '',
    ai_system: '',
    ai_partner: '',
    purpose: '',
    cohorts: '',
    description: '',
    student_instructions: defaultInstructions(true).join('\n'),
    expires_on: '',
    expiry_override_reason: '',
    requires_initial_password: true,
    id_format: 'base32',
    id_prefix: '',
    id_suffix: '',
  });
  protected readonly submitted = signal(false);
  protected readonly busy = signal(false);
  protected readonly saveError = signal('');
  private readonly serverErrors = signal<FieldErrors>({});
  /** Random bytes of the example pseudonym, fixed while the page is open. */
  private readonly sampleId = generateAiId();

  protected readonly creating = computed(() => !this.id());
  protected readonly heading = computed(() =>
    this.creating()
      ? 'Nuova iniziativa' + (this.template() ? ` con ${this.template()!.label}` : '')
      : 'Modifica iniziativa',
  );
  private readonly yearEnd = computed(() => this.year()?.ends_on ?? '9999-12-31');
  /** True when the expiry is after the end of the school year (31/08). */
  protected readonly overrideNeeded = computed(() => this.values().expires_on > this.yearEnd());
  private readonly problems = computed<FieldErrors>(() => ({
    ...validate(this.values(), this.yearEnd(), this.creating()),
    ...this.templateForm()?.hostErrors(),
  }));
  protected readonly errors = computed<FieldErrors>(() => ({
    ...this.serverErrors(),
    ...(this.submitted() ? this.problems() : {}),
  }));
  protected readonly example = computed(() => {
    const v = this.values();
    return formatAiId(this.sampleId, v.id_format, v.id_prefix.trim(), v.id_suffix.trim());
  });
  /** Slip preview: sample data and the texts being typed. */
  protected readonly schoolName = computed(() => this.session.session()?.school.name ?? '');
  protected readonly sampleSlip = computed<DeliveryItem>(() => ({
    studentName: 'Cognome Nome',
    className: '3A',
    aiId: this.example(),
    password: this.values().requires_initial_password ? SAMPLE_PASSWORD : null,
  }));
  protected readonly instructions = computed(() =>
    printedInstructions(
      this.values().student_instructions,
      this.values().requires_initial_password,
    ),
  );

  constructor() {
    // A new initiative goes in the chosen year; one being edited keeps its own.
    reloadOnYearChange(() => {
      if (this.creating()) void this.load();
    });
  }

  ngOnInit(): void {
    if (this.creating()) this.useTemplate(this.modello(), null);
    void this.load();
  }

  private async load(): Promise<void> {
    try {
      const id = this.id();
      if (!id) {
        const year = await this.currentYear.ensure();
        if (!year || year.status !== 'open') {
          this.state.set('no-year');
          return;
        }
        this.year.set(year);
        this.values.update((v) => ({ ...v, expires_on: year.ends_on }));
      } else {
        const initiative = await firstValueFrom(this.api.get(id));
        this.year.set(await this.findYear(initiative.school_year_id));
        this.values.update((v) => ({ ...v, ...editableValues(initiative) }));
        this.useTemplate(initiative.template_id, initiative.template_params);
      }
      this.state.set('ready');
    } catch {
      this.state.set('error');
    }
  }

  private useTemplate(id: string | undefined, params: TemplateParams | null): void {
    const template = findTemplate(id);
    if (!template) return;
    this.template.set(template);
    this.templateForm.set(
      template.createForm(
        {
          values: this.values,
          creating: this.creating(),
          example: this.example,
          patch: (values) => this.values.update((v) => ({ ...v, ...values })),
        },
        params,
      ),
    );
  }

  private async findYear(id: string): Promise<SchoolYear | null> {
    const current = await this.currentYear.ensure();
    if (current?.id === id) return current;
    const years = await firstValueFrom(this.yearsApi.list());
    return years.find((y) => y.id === id) ?? null;
  }

  protected setText(field: TextField, event: Event): void {
    const value = (event.target as HTMLInputElement | HTMLTextAreaElement).value;
    const previous = this.values();
    this.values.set({ ...previous, [field]: value });
    this.templateForm()?.hostChanged(previous);
    this.serverErrors.update((e) => ({ ...e, [field]: undefined }));
  }

  protected setFormat(event: Event): void {
    const value = (event.target as HTMLSelectElement).value as AiIdFormat;
    this.values.update((v) => ({ ...v, id_format: value }));
  }

  protected setPassword(event: Event): void {
    const checked = (event.target as HTMLInputElement).checked;
    this.values.update((v) => {
      // The default text follows the password; one written by hand stays.
      const isDefault =
        instructionsToStore(v.student_instructions, v.requires_initial_password) === '';
      return {
        ...v,
        requires_initial_password: checked,
        ...(isDefault ? { student_instructions: defaultInstructions(checked).join('\n') } : {}),
      };
    });
  }

  protected invalid(field: TextField): 'true' | null {
    return this.errors()[field] ? 'true' : null;
  }

  protected describedBy(field: TextField, ...others: string[]): string | null {
    const ids = [...others];
    if (this.errors()[field]) ids.unshift(`if-${field}-error`);
    return ids.length ? ids.join(' ') : null;
  }

  protected cancel(): void {
    this.location.back();
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    this.submitted.set(true);
    this.serverErrors.set({});
    this.saveError.set('');
    const extra = this.templateForm();
    extra?.submit();
    if (Object.keys(this.problems()).length > 0 || extra?.valid() === false) {
      focusFirstInvalid();
      return;
    }
    if (this.busy()) return;
    this.busy.set(true);
    try {
      const saved = this.creating() ? await this.create() : await this.update();
      await this.router.navigate(['/iniziative', saved.id]);
    } catch (error) {
      this.showError(error);
    } finally {
      this.busy.set(false);
    }
  }

  private updateBody(): InitiativeUpdate {
    const v = this.values();
    const body: InitiativeUpdate = {
      name: v.name.trim(),
      ai_system: v.ai_system.trim(),
      ai_partner: v.ai_partner.trim(),
      purpose: v.purpose.trim(),
      cohorts: v.cohorts.trim(),
      description: v.description.trim(),
      student_instructions: instructionsToStore(
        v.student_instructions,
        v.requires_initial_password,
      ),
      expires_on: v.expires_on,
    };
    if (this.overrideNeeded()) body.expiry_override_reason = v.expiry_override_reason.trim();
    const extra = this.templateForm();
    if (extra) body.template_params = extra.params();
    return body;
  }

  private update(): Promise<Initiative> {
    return firstValueFrom(this.api.update(this.id()!, this.updateBody()));
  }

  /** Generates and wraps the initiative key, creates the initiative, keeps the key. */
  private async create(): Promise<Initiative> {
    const year = this.year();
    if (!year) throw new Error('No school year');
    const v = this.values();
    const key = generateDataKey();
    let kept = false;
    try {
      const created = await firstValueFrom(
        this.api.create({
          ...this.updateBody(),
          ...(this.template() ? { template_id: this.template()!.id } : {}),
          school_year_id: year.id,
          requires_initial_password: v.requires_initial_password,
          id_format: v.id_format,
          id_prefix: v.id_prefix.trim(),
          id_suffix: v.id_suffix.trim(),
          key_id: toBase64Url(await keyIdOf(key)),
          wrapped_key_for_user: toBase64Url(
            await wrapKey(key, publicKeyFromPrivate(this.keyring.privateKey())),
          ),
          wrapped_key_for_recovery: toBase64Url(
            await wrapKey(key, fromBase64Url(year.recovery_public_key)),
          ),
        }),
      );
      this.keyring.addKeys({ initiativeKeys: { [created.id]: key } });
      kept = true;
      return created;
    } finally {
      if (!kept) key.fill(0);
    }
  }

  private showError(error: unknown): void {
    const code = apiErrorCode(error);
    const fields =
      error instanceof HttpErrorResponse
        ? ((error.error as Partial<ApiErrorBody> | null)?.error?.fields ?? {})
        : {};
    const mapped: FieldErrors = {};
    for (const key of Object.keys(fields)) {
      if (key in this.values()) mapped[key as TextField] = 'Valore non valido.';
    }
    if (mapped.expires_on && this.overrideNeeded()) {
      mapped.expiry_override_reason = 'Controlla la scadenza e il motivo della proroga.';
    }
    this.serverErrors.set(mapped);
    const refused = this.templateForm()?.reject(Object.keys(fields)) ?? false;
    if (Object.keys(mapped).length > 0 || refused) {
      this.saveError.set('Alcuni dati non sono validi.');
      focusFirstInvalid();
    } else {
      this.saveError.set(SAVE_ERRORS[code ?? ''] ?? 'Salvataggio non riuscito: riprova tra poco.');
    }
  }
}

function editableValues(i: Initiative): Partial<FormValues> {
  return {
    name: i.name,
    ai_system: i.ai_system,
    ai_partner: i.ai_partner,
    purpose: i.purpose,
    cohorts: i.cohorts,
    description: i.description ?? '',
    student_instructions: printedInstructions(
      i.student_instructions,
      i.requires_initial_password,
    ).join('\n'),
    expires_on: i.expires_on,
    expiry_override_reason: i.expiry_override_reason ?? '',
    requires_initial_password: i.requires_initial_password,
    id_format: i.id_format,
    id_prefix: i.id_prefix,
    id_suffix: i.id_suffix,
  };
}

/** Moves the focus to the first field marked invalid, after the next render. */
function focusFirstInvalid(): void {
  setTimeout(() => document.querySelector<HTMLElement>('form [aria-invalid="true"]')?.focus());
}

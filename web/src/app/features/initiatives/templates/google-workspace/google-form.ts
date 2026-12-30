import { computed, signal } from '@angular/core';
import type { FieldErrors, FormValues } from '../../initiative-form-values';
import type { TemplateForm, TemplateFormHost, TemplateParams } from '../initiative-template';
import { firstGroup } from './google-file';
import { GoogleFieldsComponent } from './google-fields.component';
import {
  accountLabelError,
  aiSystemFor,
  domainError,
  type GoogleService,
  GOOGLE_SERVICES,
  type GoogleWorkspaceParams,
  instructionsFor,
  normalizeDomain,
  normalizeRecoveryEmail,
  orgUnitError,
  prefixError,
  proposedAccountLabel,
  readGoogleParams,
  recoveryEmailError,
} from './google-params';

/** Fields of the template, as typed. */
export interface GoogleFields extends GoogleWorkspaceParams {
  /** Only on creation: then it is the suffix of the initiative. */
  domain: string;
}

export type GoogleErrors = Partial<Record<keyof GoogleFields, string>>;

/**
 * Fields of Google Workspace in the initiative form
 * (docs/specs/modelli-iniziativa.md §3). A proposed value follows what it
 * derives from as long as it is still the proposal.
 */
export class GoogleWorkspaceForm implements TemplateForm {
  readonly fields = GoogleFieldsComponent;
  readonly formats = ['syllables', 'hex'] as const;
  readonly notice =
    'Prima di iniziare valuta con il RPD dove Google tratta i dati: non tutte le edizioni e non tutti i servizi permettono di sceglierlo.';

  readonly creating: boolean;
  private readonly state = signal<GoogleFields>({ domain: '', ...readGoogleParams({}) });
  readonly values = this.state.asReadonly();
  private readonly submitted = signal(false);
  private readonly rejected = signal<GoogleErrors>({});

  private readonly problems = computed<GoogleErrors>(() => {
    const v = this.state();
    const host = this.host.values();
    const all: Record<keyof GoogleFields, string | null> = {
      services: v.services.length ? null : 'Scegli almeno un servizio.',
      domain: this.creating ? domainError(v.domain) : null,
      org_unit: orgUnitError(v.org_unit),
      account_label: accountLabelError(v.account_label),
      recovery_email: recoveryEmailError(v.recovery_email, {
        format: host.id_format,
        prefix: host.id_prefix.trim(),
        suffix: host.id_suffix,
      }),
    };
    return Object.fromEntries(Object.entries(all).filter(([, message]) => message));
  });
  /** The errors to show. */
  readonly errors = computed<GoogleErrors>(() => ({
    ...this.rejected(),
    ...(this.submitted() ? this.problems() : {}),
  }));
  /** How an account appears on Google. */
  readonly example = computed(() => {
    const name = firstGroup(this.host.example(), this.host.values().id_prefix.trim());
    return `${name} ${this.state().account_label.trim()}`.trim();
  });

  constructor(
    private readonly host: TemplateFormHost,
    params: TemplateParams | null,
  ) {
    this.creating = params === null;
    if (params) {
      this.state.set({ domain: '', ...readGoogleParams(params) });
      return;
    }
    const services: GoogleService[] = ['gemini'];
    this.state.update((v) => ({ ...v, services }));
    host.patch({
      ai_system: aiSystemFor(services),
      ai_partner: 'Google',
      student_instructions: instructionsFor(services),
      requires_initial_password: true,
      id_format: 'syllables',
    });
  }

  set(field: Exclude<keyof GoogleFields, 'services'>, text: string): void {
    this.state.update((v) => ({ ...v, [field]: text }));
    this.rejected.update((e) => ({ ...e, [field]: undefined }));
    if (field === 'domain') {
      const domain = normalizeDomain(text);
      this.host.patch({ id_suffix: domain ? `@${domain}` : '' });
    }
  }

  toggleService(service: GoogleService, checked: boolean): void {
    const before = this.state().services;
    const services = GOOGLE_SERVICES.map((s) => s.value).filter((s) =>
      s === service ? checked : before.includes(s),
    );
    this.state.update((v) => ({ ...v, services }));
    this.rejected.update((e) => ({ ...e, services: undefined }));
    const host = this.host.values();
    this.host.patch({
      ...(host.ai_system === aiSystemFor(before) ? { ai_system: aiSystemFor(services) } : {}),
      ...(host.student_instructions === instructionsFor(before)
        ? { student_instructions: instructionsFor(services) }
        : {}),
    });
  }

  hostChanged(previous: FormValues): void {
    if (!this.creating) return;
    const name = this.host.values().name;
    if (
      name !== previous.name &&
      this.state().account_label === proposedAccountLabel(previous.name)
    ) {
      this.set('account_label', proposedAccountLabel(name));
    }
  }

  hostErrors(): FieldErrors {
    const prefix = this.creating ? prefixError(this.host.values().id_prefix.trim()) : null;
    return prefix ? { id_prefix: prefix } : {};
  }

  valid(): boolean {
    return Object.keys(this.problems()).length === 0;
  }

  submit(): void {
    this.rejected.set({});
    this.submitted.set(true);
  }

  reject(fields: readonly string[]): boolean {
    const errors: GoogleErrors = {};
    for (const field of fields) {
      const name = field === 'id_suffix' ? 'domain' : field.replace(/^template_params\./, '');
      if (name in this.state()) errors[name as keyof GoogleFields] = 'Valore non valido.';
    }
    this.rejected.set(errors);
    return Object.keys(errors).length > 0;
  }

  params(): TemplateParams {
    const v = this.state();
    return {
      services: v.services,
      org_unit: v.org_unit.trim(),
      account_label: v.account_label.trim(),
      recovery_email: normalizeRecoveryEmail(v.recovery_email),
    };
  }
}

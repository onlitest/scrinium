import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import type { TemplateFormPart } from '../initiative-template';
import type { GoogleFields, GoogleWorkspaceForm } from './google-form';
import { GOOGLE_SERVICES } from './google-params';

type GoogleTextField = Exclude<keyof GoogleFields, 'services'>;

/** Fields of the Google Workspace template, one part of the form at a time. */
@Component({
  selector: 'app-google-fields',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @switch (part()) {
      @case ('services') {
        <fieldset
          class="accounts"
          [attr.aria-describedby]="form().errors().services ? 'gw-services-error' : null"
        >
          <legend>Servizi</legend>
          @for (s of services; track s.value) {
            <label class="check">
              <input
                type="checkbox"
                [attr.aria-invalid]="form().errors().services ? 'true' : null"
                [checked]="form().values().services.includes(s.value)"
                (change)="form().toggleService(s.value, $any($event.target).checked)"
              />
              {{ s.label }}
            </label>
          }
          @if (form().errors().services; as e) {
            <span id="gw-services-error" class="error">{{ e }}</span>
          }
        </fieldset>
      }
      @case ('address') {
        <div class="field">
          <label for="gw-domain">Dominio degli account</label>
          <input
            id="gw-domain"
            aria-required="true"
            type="text"
            autocomplete="off"
            autocapitalize="none"
            spellcheck="false"
            [attr.aria-invalid]="invalid('domain')"
            [attr.aria-describedby]="describedBy('domain')"
            [value]="form().values().domain"
            (input)="set('domain', $event)"
          />
          @if (form().errors().domain; as e) {
            <span id="gw-domain-error" class="error">{{ e }}</span>
          }
          <span id="gw-domain-hint" class="hint">Senza @, per esempio ia.scuola.edu.it.</span>
        </div>
      }
      @case ('accounts') {
        <fieldset class="accounts">
          <legend>Account su Google</legend>
          @if (!form().creating) {
            <p class="hint">
              Le modifiche valgono per i prossimi file: gli account già creati su Google non
              cambiano.
            </p>
          }
          <div class="field">
            <label for="gw-org_unit">Unità organizzativa</label>
            <input
              id="gw-org_unit"
              aria-required="true"
              type="text"
              autocomplete="off"
              spellcheck="false"
              [attr.aria-invalid]="invalid('org_unit')"
              [attr.aria-describedby]="describedBy('org_unit')"
              [value]="form().values().org_unit"
              (input)="set('org_unit', $event)"
            />
            @if (form().errors().org_unit; as e) {
              <span id="gw-org_unit-error" class="error">{{ e }}</span>
            }
            <span id="gw-org_unit-hint" class="hint"
              >Deve esistere già in Google, per esempio /IA/Studenti.</span
            >
          </div>
          <div class="field">
            <label for="gw-account_label">Cognome degli account</label>
            <input
              id="gw-account_label"
              aria-required="true"
              type="text"
              autocomplete="off"
              [attr.aria-invalid]="invalid('account_label')"
              [attr.aria-describedby]="describedBy('account_label') + ' gw-example'"
              [value]="form().values().account_label"
              (input)="set('account_label', $event)"
            />
            @if (form().errors().account_label; as e) {
              <span id="gw-account_label-error" class="error">{{ e }}</span>
            }
            <span id="gw-account_label-hint" class="hint"
              >Questo testo arriva a Google: non scrivere classe, sezione o nomi.</span
            >
            <span id="gw-example" class="hint">Esempio: {{ form().example() }}</span>
          </div>
          <div class="field">
            <label for="gw-recovery_email">Mail di recupero (facoltativa)</label>
            <input
              id="gw-recovery_email"
              type="text"
              inputmode="email"
              autocomplete="off"
              autocapitalize="none"
              spellcheck="false"
              [attr.aria-invalid]="invalid('recovery_email')"
              [attr.aria-describedby]="describedBy('recovery_email')"
              [value]="form().values().recovery_email"
              (input)="set('recovery_email', $event)"
            />
            @if (form().errors().recovery_email; as e) {
              <span id="gw-recovery_email-error" class="error">{{ e }}</span>
            }
            <span id="gw-recovery_email-hint" class="hint"
              >Usa una casella dedicata della scuola, protetta dalla verifica in due passaggi e
              letta solo dal dirigente o dai docenti abilitati. Mai quella personale di
              qualcuno.</span
            >
          </div>
        </fieldset>
      }
    }
  `,
  styleUrls: ['../../initiatives.scss', '../../initiative-form.component.scss'],
})
export class GoogleFieldsComponent {
  readonly form = input.required<GoogleWorkspaceForm>();
  readonly part = input.required<TemplateFormPart>();
  protected readonly services = GOOGLE_SERVICES;

  protected set(field: GoogleTextField, event: Event): void {
    this.form().set(field, (event.target as HTMLInputElement).value);
  }

  protected invalid(field: GoogleTextField): 'true' | null {
    return this.form().errors()[field] ? 'true' : null;
  }

  protected describedBy(field: GoogleTextField): string {
    const hint = `gw-${field}-hint`;
    return this.form().errors()[field] ? `gw-${field}-error ${hint}` : hint;
  }
}

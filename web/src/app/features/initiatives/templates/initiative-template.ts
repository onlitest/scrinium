/**
 * A platform template of the AI initiatives (docs/specs/modelli-iniziativa.md
 * §9, US-42): what it proposes in the form, its own fields and the files its
 * platform accepts. Adding a platform means implementing
 * {@link InitiativeTemplate} and listing it in `registry.ts`.
 */
import type { Signal, Type } from '@angular/core';
import type { TemplateParams } from '../../../core/api';
import type { AiIdFormat } from '../../../core/crypto';
import type { GuideName } from '../../../core/links';
import type { ExportCheck } from '../export/export-csv';
import type { FieldErrors, FormValues } from '../initiative-form-values';

export type { TemplateParams };

/** An account to write in a file: the full user name and, if needed, the password. */
export interface AccountRow {
  aiId: string;
  password?: string;
}

/** Settings of the initiative the files depend on. */
export interface AccountsFileOptions {
  format: AiIdFormat;
  prefix: string;
  suffix: string;
  params: TemplateParams;
}

/** Accounts to create or update, or accounts to suspend. */
export type AccountsFileKind = 'accounts' | 'withdrawal';

/** What the initiative form lends to the form of a template. */
export interface TemplateFormHost {
  readonly values: Signal<FormValues>;
  readonly creating: boolean;
  /** An example of a user name with the current settings. */
  readonly example: Signal<string>;
  patch(values: Partial<FormValues>): void;
}

/** Where the fields of a template appear in the initiative form. */
export type TemplateFormPart = 'services' | 'address' | 'accounts';

/** State of the fields of a template in one open form. */
export interface TemplateForm {
  /** Component of the fields, with the inputs `form` (this object) and `part`. */
  readonly fields: Type<unknown>;
  /** Formats of the user name the platform accepts. */
  readonly formats: readonly AiIdFormat[];
  /** Fixed notice above the buttons. */
  readonly notice: string;
  /** Applies the change of a field of the initiative form to those that follow it. */
  hostChanged(previous: FormValues): void;
  /** Stricter rules on the fields of the initiative form. */
  hostErrors(): FieldErrors;
  /** True when every field of the template is valid. */
  valid(): boolean;
  /** Shows the errors from now on. */
  submit(): void;
  /** Shows the fields refused by the server; returns true if there are any. */
  reject(fields: readonly string[]): boolean;
  params(): TemplateParams;
}

export interface InitiativeTemplate {
  /** Stored in the initiative and used in the address of the form. */
  id: string;
  label: string;
  /** How the notices call the platform, e.g. «Google». */
  shortLabel: string;
  /** Guide of the platform on the site. */
  guide: GuideName;
  /** What it is for, in the menu. */
  hint: string;
  /** The form of a new initiative (`params` null) or of an existing one. */
  createForm(host: TemplateFormHost, params: TemplateParams | null): TemplateForm;
  accountsFile(rows: AccountRow[], o: AccountsFileOptions): string;
  withdrawalFile(rows: AccountRow[], o: AccountsFileOptions): string;
  /** Checks a file again before it is saved. */
  check(csv: string, kind: AccountsFileKind, o: AccountsFileOptions): ExportCheck;
}

/**
 * Parameters of the Google Workspace template: proposals and rules
 * (docs/specs/modelli-iniziativa.md §3–§5). Pure functions; the rules are the
 * same as the API's.
 */
import { length, REQUIRED } from '../../initiative-form-values';
import type { TemplateParams } from '../initiative-template';

export type GoogleService = 'gemini' | 'gemini-notebook';

/** `GoogleWorkspaceParams` schema. */
export interface GoogleWorkspaceParams {
  services: GoogleService[];
  org_unit: string;
  account_label: string;
}

/** The services, in the order of the checkboxes. */
export const GOOGLE_SERVICES: readonly { value: GoogleService; label: string; host: string }[] = [
  { value: 'gemini', label: 'Gemini', host: 'gemini.google.com' },
  { value: 'gemini-notebook', label: 'Gemini Notebook', host: 'notebook.google.com' },
];

const MAX_DOMAIN = 63;
const MAX_ORG_UNIT = 200;
const MAX_ACCOUNT_LABEL = 60;

const DOMAIN = '[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)+';
const DOMAIN_RE = new RegExp(`^${DOMAIN}$`);
const PREFIX_RE = /^[a-z0-9_-]{0,16}$/;
/** Characters the file cannot hold: it has no quoting. */
const ORG_UNIT_FORBIDDEN = /[,"\p{Cc}]/u;
const LABEL_FORBIDDEN = /[<>",\p{Cc}]/gu;
/** A spreadsheet would read these as the start of a formula. */
const FORMULA_START = /^[=+\-@]/;

/** Stored parameters as typed values. */
export function readGoogleParams(params: TemplateParams): GoogleWorkspaceParams {
  return {
    services: [],
    org_unit: '',
    account_label: '',
    ...(params as Partial<GoogleWorkspaceParams>),
  };
}

function chosen(services: readonly GoogleService[]) {
  return GOOGLE_SERVICES.filter((s) => services.includes(s.value));
}

/** «Sistema IA» for the chosen services; empty without services. */
export function aiSystemFor(services: readonly GoogleService[]): string {
  return chosen(services)
    .map((s) => s.label)
    .join(' e ');
}

/** Points of the delivery slip, one per line. */
export function instructionsFor(services: readonly GoogleService[]): string {
  const hosts = chosen(services).map((s) => s.host);
  return [
    'Usa un profilo del browser diverso da quello personale.',
    ...(hosts.length ? [`Accedi a ${hosts.join(' o ')}`] : []),
    "Su Google il tuo nome è l'inizio del nome utente.",
    'Se Google chiede telefono o mail, avvisa il docente.',
  ].join('\n');
}

/** Last name of the accounts proposed for an initiative. */
export function proposedAccountLabel(initiativeName: string): string {
  const allowed = initiativeName.replace(LABEL_FORBIDDEN, '').replace(/^[\s=+\-@]+/, '');
  return [...allowed.trim()].slice(0, MAX_ACCOUNT_LABEL).join('').trim();
}

/** The domain as saved. */
export function normalizeDomain(text: string): string {
  return text.trim().toLowerCase();
}

export function domainError(text: string): string | null {
  const domain = normalizeDomain(text);
  if (!domain) return REQUIRED;
  if (domain.length > MAX_DOMAIN) return `Al massimo ${MAX_DOMAIN} caratteri.`;
  return DOMAIN_RE.test(domain)
    ? null
    : 'Scrivi solo il dominio, senza @, per esempio ia.scuola.edu.it.';
}

export function orgUnitError(text: string): string | null {
  const unit = text.trim();
  if (!unit) return REQUIRED;
  if (!unit.startsWith('/')) return 'Deve iniziare con /.';
  if (length(unit) > MAX_ORG_UNIT) return `Al massimo ${MAX_ORG_UNIT} caratteri.`;
  return ORG_UNIT_FORBIDDEN.test(unit) ? 'Senza virgole né virgolette.' : null;
}

export function accountLabelError(text: string): string | null {
  const label = text.trim();
  if (!label) return REQUIRED;
  if (length(label) > MAX_ACCOUNT_LABEL) return `Al massimo ${MAX_ACCOUNT_LABEL} caratteri.`;
  if (FORMULA_START.test(label)) return 'Non può iniziare con =, +, - o @.';
  return label.search(LABEL_FORBIDDEN) >= 0 ? 'Senza virgole, virgolette, < e >.' : null;
}

export function prefixError(text: string): string | null {
  return PREFIX_RE.test(text)
    ? null
    : 'Solo lettere minuscole, cifre e i simboli _ -, al massimo 16 caratteri.';
}

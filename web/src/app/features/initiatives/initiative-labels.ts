/**
 * Italian labels (and, re-exported, the date helpers) of the initiatives pages (spec fetta-2 §3, §6).
 */
import type { CredentialStatus, ExportReason, InitiativeStatus } from '../../core/api';
import type { AiIdFormat } from '../../core/crypto';

export { isIsoDate, itDate, todayRome } from '../../shared/date-time';

/** «Attiva», «Sospesa», «Scaduta», «Chiusa». */
export const INITIATIVE_STATUS_LABELS: Record<InitiativeStatus, string> = {
  active: 'Attiva',
  suspended: 'Sospesa',
  expired: 'Scaduta',
  closed: 'Chiusa',
};

/** «Attiva», «Sospesa», «Revocata», «Scaduta». */
export const CREDENTIAL_STATUS_LABELS: Record<CredentialStatus, string> = {
  active: 'Attiva',
  suspended: 'Sospesa',
  revoked: 'Revocata',
  expired: 'Scaduta',
};

/** Reasons of an export, in the order of the «Causale» select. */
export const EXPORT_REASONS: { value: ExportReason; label: string }[] = [
  { value: 'platform_provisioning', label: 'Creazione delle utenze sulla piattaforma IA' },
  { value: 'security', label: 'Sicurezza' },
  { value: 'audit', label: 'Verifica (audit)' },
];

/** Italian names of the pseudonym formats, in the order of the select (spec fetta-2 §6). */
export const ID_FORMATS: readonly { value: AiIdFormat; label: string }[] = [
  { value: 'hex', label: 'Esadecimale, 32 caratteri' },
  { value: 'base32', label: 'Base32, 26 caratteri' },
  { value: 'syllables', label: 'Sillabe, 47 caratteri' },
];

/** Italian name of a pseudonym format. */
export function idFormatLabel(format: AiIdFormat): string {
  return ID_FORMATS.find((f) => f.value === format)?.label ?? format;
}

import type { ExportReason, ExportScope, Initiative } from '../../../core/api';
import { EXPORT_REASONS } from '../initiative-labels';
import type { InitiativeTemplate } from '../templates/initiative-template';

/** An export as chosen in the dialog. */
export interface ExportRequest {
  scope: ExportScope;
  reason: ExportReason;
  note: string;
}

/** What the export dialog says and offers. */
export interface ExportChoices {
  heading: string;
  intro: string;
  /** «Account da esportare», the first one chosen; a single one is not shown. */
  scopes: readonly { value: ExportScope; label: string; warning?: string }[];
  /** «Causale», the first one chosen; a single one is not shown. */
  reasons: readonly { value: ExportReason; label: string }[];
  /** Messages after the export. */
  saved: string;
  empty: string;
}

const RECORDED = "L'esportazione viene registrata.";
const DELETE_FILE = 'File salvato. Cancellalo dopo averlo caricato sulla piattaforma IA.';

/** The accounts to create on the platform (US-21, US-42). */
export function accountsExport(
  initiative: Initiative,
  template: InitiativeTemplate | null,
): ExportChoices {
  if (!template) {
    const passwords = initiative.requires_initial_password ? ' e le password iniziali' : '';
    return {
      heading: 'Esporta le utenze',
      intro: `Il file contiene solo i nomi utente IA${passwords} delle credenziali attive. ${RECORDED}`,
      scopes: [{ value: 'all', label: '' }],
      reasons: EXPORT_REASONS,
      saved: DELETE_FILE,
      empty: 'Nessuna credenziale attiva da esportare.',
    };
  }
  const counts = initiative.credential_counts;
  return {
    heading: exportLabel(template),
    intro: `Il file contiene solo i nomi utente IA, le password iniziali e i testi uguali per tutta l'iniziativa. ${RECORDED}`,
    scopes: [
      {
        value: 'new',
        label: `Solo gli account nuovi o con una nuova password (${counts.to_export})`,
      },
      {
        value: 'all',
        label: `Tutti gli account attivi (${counts.active})`,
        warning: `${template.shortLabel} reimposta la password iniziale anche a chi l'ha già cambiata.`,
      },
    ],
    reasons: EXPORT_REASONS,
    saved: DELETE_FILE,
    empty: 'Nessun account da esportare.',
  };
}

/** The accounts to suspend on the platform (US-42). */
export function withdrawalExport(
  initiative: Initiative,
  template: InitiativeTemplate,
): ExportChoices {
  const counts = initiative.credential_counts;
  return {
    heading: 'Esporta gli account da sospendere',
    intro: `Il file contiene solo i nomi utente IA delle credenziali revocate, sostituite o scadute e i testi uguali per tutta l'iniziativa. ${RECORDED}`,
    scopes: [
      {
        value: 'withdraw',
        label: `Solo gli account non ancora esportati per la sospensione (${counts.to_withdraw})`,
      },
      {
        value: 'withdraw_all',
        label: `Tutti gli account da sospendere (${counts.withdrawable})`,
      },
    ],
    reasons: [
      {
        value: 'platform_withdrawal',
        label: 'Sospensione delle utenze sulla piattaforma IA',
      },
    ],
    saved: `File salvato. Caricalo su ${template.shortLabel} e poi elimina gli account dalla console.`,
    empty: 'Nessun account da esportare.',
  };
}

/** Name of the button and of the dialog for the accounts to create. */
export function exportLabel(template: InitiativeTemplate | null): string {
  return template ? `Esporta per ${template.label}` : 'Esporta CSV per la piattaforma';
}

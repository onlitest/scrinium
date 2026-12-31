import { ClosingAction } from '../../../core/api';

/** An option of «Iniziative oltre la fine dell'anno» (spec fetta-5 §8.1). */
export interface ClosingOption {
  action: ClosingAction;
  label: string;
  description: string;
  /** Always visible: what the choice means for the law. */
  warning?: string;
}

export const CLOSING_OPTIONS: ClosingOption[] = [
  {
    action: 'close',
    label: 'Chiudi in anticipo',
    description: "Le credenziali vengono distrutte insieme all'anno.",
  },
  {
    action: 'extend',
    label: 'Proroga con le stesse credenziali',
    description:
      "L'iniziativa passa nel nuovo anno. Gli studenti continuano a usare le utenze di adesso.",
    warning:
      'Il DM 215/2026 chiede pseudonimi diversi ogni anno e la cancellazione a fine anno: scegli ' +
      "questa strada solo se è necessario e dopo aver chiesto il parere dell'RPD. La motivazione viene riportata nel verbale.",
  },
  {
    action: 'replace',
    label: 'Proroga con credenziali nuove',
    description:
      'Parte oggi una nuova iniziativa con gli stessi studenti. Dovrai creare le nuove utenze ' +
      'sulla piattaforma e consegnare i nuovi fogli.',
  },
];

/** Label of an action, for the summary. */
export function closingActionLabel(action: ClosingAction): string {
  return CLOSING_OPTIONS.find((option) => option.action === action)!.label;
}

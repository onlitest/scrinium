import { TechnologyPartner } from '../../../core/api';

export type PartnerField = keyof TechnologyPartner;

interface FieldDefinition {
  name: PartnerField;
  label: string;
  max: number;
  /** Message for a value that is not empty but not valid. */
  check?: (value: string) => string;
}

const TAX_CODE = /^[A-Z0-9]{8,16}$/;
const EMAIL = /^[^\s@]+@[^\s@]+$/;

/** The fields of a partner, with the limits of the API. */
export const PARTNER_FIELDS: readonly FieldDefinition[] = [
  { name: 'name', label: 'Denominazione', max: 200 },
  {
    name: 'tax_code',
    label: 'Codice fiscale o partita IVA',
    max: 40, // room for spaces: they are removed
    check: (v) => (TAX_CODE.test(v) ? '' : 'Scrivi da 8 a 16 lettere o cifre.'),
  },
  { name: 'address', label: 'Sede', max: 300 },
  { name: 'representative', label: 'Rappresentante che firma', max: 200 },
  {
    name: 'email',
    label: 'Email o PEC',
    max: 254,
    check: (v) => (EMAIL.test(v) ? '' : 'Scrivi un indirizzo email valido.'),
  },
];

export const EMPTY_PARTNER: TechnologyPartner = {
  name: '',
  tax_code: '',
  address: '',
  representative: '',
  email: '',
};

/** The partner as the server saves it. */
export function normalizePartner(partner: TechnologyPartner): TechnologyPartner {
  return {
    name: partner.name.trim(),
    tax_code: partner.tax_code.replace(/\s/g, '').toUpperCase(),
    address: partner.address.trim(),
    representative: partner.representative.trim(),
    email: partner.email.trim(),
  };
}

/** Message of each field that is not valid. */
export function partnerErrors(partner: TechnologyPartner): Partial<Record<PartnerField, string>> {
  const values = normalizePartner(partner);
  const errors: Partial<Record<PartnerField, string>> = {};
  for (const { name, check } of PARTNER_FIELDS) {
    const error = values[name] ? (check?.(values[name]) ?? '') : 'Campo obbligatorio.';
    if (error) errors[name] = error;
  }
  return errors;
}

import { ConsultationOperation, ConsultationOutcome } from '../../core/api';

export const OPERATION_LABELS: Record<ConsultationOperation, string> = {
  export: 'Export',
  print: 'Stampa',
  password: 'Nuova password',
  read: 'Recupero dello pseudonimo',
  reidentify: 'Ricerca da pseudonimo',
};

export const OUTCOME_LABELS: Record<ConsultationOutcome, string> = {
  allowed: 'Consentita',
  denied: 'Negata',
  not_found: 'Non trovata',
};

const CAUSE_LABELS: Record<string, string> = {
  missing_reason: 'Causale mancante',
  not_authorized: 'Non abilitato',
  step_up_expired: "Conferma dell'identità scaduta",
};

const REASON_LABELS: Record<string, string> = {
  platform_provisioning: 'Creazione delle utenze sulla piattaforma IA',
  credential_delivery: 'Consegna delle credenziali',
  teaching_support: 'Supporto didattico',
  security: 'Sicurezza',
  audit: 'Verifica (audit)',
  platform_withdrawal: 'Sospensione delle utenze sulla piattaforma IA',
};

/** A code without a label is shown as it is. */
export const causeLabel = (code: string): string => CAUSE_LABELS[code] ?? code;
export const reasonLabel = (code: string | null): string =>
  code === null ? '—' : (REASON_LABELS[code] ?? code);

/** Kinds of audited objects, in the order of the select «Tipo». */
export const ENTITY_LABELS: Record<string, string> = {
  auth: 'Accessi',
  user: 'Account',
  school: 'Scuola',
  school_year: 'Anno scolastico',
  class: 'Classi',
  student: 'Studente',
  students: 'Elenco degli studenti',
  initiative: 'Iniziative IA',
  grant: 'Abilitazioni',
  credential: 'Credenziale',
  credentials: 'Credenziali generate',
  consultation: 'Consultazioni',
  consultations: 'Export del registro',
  registry_key: "Chiave dell'anagrafica",
  initiative_key: 'Chiavi delle iniziative',
  backup: 'Backup',
  recovery: "Recupero dell'accesso",
  setup: 'Primo avvio',
  anchoring: 'Ancoraggio',
  updates: 'Aggiornamenti',
  integrity_report: 'Report di integrità',
  technical_sheet: 'Scheda tecnica',
  // Written by an earlier version.
  compliance_kit: 'Kit di conformità',
};

const ACTION_LABELS: Record<string, string> = {
  'auth.login_succeeded': 'Accesso riuscito',
  'auth.login_failed': 'Accesso non riuscito',
  'auth.logout': 'Uscita',
  'auth.account_locked': 'Account bloccato',
  'auth.account_unlocked': 'Account sbloccato',
  'user.invited': 'Docente invitato',
  'user.invitation_renewed': 'Nuovo codice di attivazione',
  'user.activated': 'Account attivato',
  'user.keys_delivered': 'Chiavi consegnate',
  'user.password_changed': 'Password cambiata',
  // Written by an earlier version.
  'user.passphrase_changed': 'Password cambiata',
  'user.reactivation_started': 'Riattivazione avviata',
  'user.reactivated': 'Account riattivato',
  'user.revoked': 'Account revocato',
  'school.created': 'Scuola creata',
  'school.updated': 'Dati della scuola modificati',
  'school.management_updated': 'Gestione di Scrinium indicata',
  'school_year.opened': 'Anno scolastico aperto',
  'school_year.recovery_verified': 'Foglio di recupero verificato',
  'school_year.recovery_prepared': 'Nuovo foglio di recupero preparato',
  'school_year.recovery_replaced': 'Foglio di recupero sostituito',
  'school_year.closed': 'Anno scolastico chiuso',
  'school_year.sheet_destroyed': 'Distruzione del foglio di recupero confermata',
  'class.created': 'Classe creata',
  'student.created': 'Studente aggiunto',
  'student.updated': 'Studente modificato',
  'students.imported': 'Studenti importati',
  'students.cleaned': 'Studenti cancellati',
  'initiative.created': 'Iniziativa creata',
  'initiative.updated': 'Iniziativa modificata',
  'initiative.suspended': 'Iniziativa sospesa',
  'initiative.resumed': 'Iniziativa riattivata',
  'initiative.expired': 'Iniziativa scaduta',
  'initiative.expiry_overridden': "Termine oltre la fine dell'anno motivato",
  'initiative.authorization_updated': "Verbale dell'iniziativa modificato",
  'initiative.dossier_created': "Fascicolo dell'iniziativa scaricato",
  'initiative.renewed': 'Iniziativa prorogata nel nuovo anno',
  'grant.created': 'Docente abilitato',
  'grant.updated': 'Abilitazione modificata',
  'grant.revoked': 'Abilitazione revocata',
  'grant.reviewed': 'Abilitazioni riesaminate',
  'credentials.generated': 'Credenziali generate',
  'credential.password_reset': 'Nuova password',
  'credential.revoked': 'Credenziale revocata',
  'consultation.recorded': 'Consultazione registrata',
  'consultation.denied': 'Consultazione negata',
  'consultations.exported': 'Registro scaricato in PDF',
  'registry_key.snapshot': "Rotazione della chiave dell'anagrafica avviata",
  'registry_key.rotated': "Chiave dell'anagrafica ruotata",
  'initiative_key.snapshot': "Rotazione della chiave dell'iniziativa avviata",
  'initiative_key.rotated': "Chiave dell'iniziativa ruotata",
  'backup.created': 'Backup creato',
  'backup.cleaned': 'Backup superati cancellati',
  'backup.folder_changed': 'Cartella dei backup cambiata',
  'backup.restored': 'Backup ripristinato',
  'recovery.completed': 'Accesso recuperato',
  'recovery.failed': "Recupero dell'accesso non riuscito",
  'setup.notice_acknowledged': 'Avviso del primo avvio confermato',
  'anchoring.enabled': 'Ancoraggio attivato',
  'anchoring.disabled': 'Ancoraggio disattivato',
  'updates.enabled': 'Avvisi di nuova versione attivati',
  'updates.disabled': 'Avvisi di nuova versione disattivati',
  'integrity_report.created': 'Report di integrità creato',
  'technical_sheet.created': 'Scheda tecnica scaricata',
  'compliance_kit.created': 'Kit di conformità scaricato',
};

export function actionLabel(entity: string, action: string): string {
  const code = `${entity}.${action}`;
  return ACTION_LABELS[code] ?? code;
}

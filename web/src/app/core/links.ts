/**
 * The external addresses of the app (docs/specs/informazioni.md §3). The
 * desktop app opens only these: keep `internal/links` in step.
 */
export const SOURCE_URL = 'https://github.com/onlitest/scrinium';
/** Where an error is reported in public: GitHub asks to sign in. */
export const ISSUE_URL = `${SOURCE_URL}/issues/new/choose`;
export const SCHOOLS_URL = 'https://www.onlitest.it/scuole/';

/** Index of the guides on the site. */
export const GUIDES_URL = 'https://scrinium.onlitest.it/docs/';

/** The guides the pages link to, with their titles. */
export const GUIDES = {
  'primo-anno': 'Primo anno',
  'docenti-e-abilitazioni': 'Docenti e abilitazioni',
  'studenti-e-classi': 'Studenti e classi',
  'iniziativa-ia': "Gestire un'iniziativa IA",
  'altra-piattaforma': 'Altra piattaforma di IA',
  'google-workspace': 'Google Workspace',
  'consultare-la-tabella': 'Consultare la tabella',
  'backup-e-recupero': 'Backup e recupero',
  'chiudere-l-anno': "Chiudere l'anno",
} as const;

export type GuideName = keyof typeof GUIDES;

/** Address of a guide: fixed, never with data of the app. */
export const guideUrl = (guide: GuideName): string => `${GUIDES_URL}guide/${guide}/`;

/** An email to complete. The apostrophe is encoded too: `internal/links` refuses it as it is. */
const mailto = (to: string, subject: string, body: readonly string[]): string => {
  const encode = (text: string) => encodeURIComponent(text).replaceAll("'", '%27');
  return `mailto:${to}?subject=${encode(subject)}&body=${encode(body.join('\r\n'))}`;
};

/**
 * «Facci sapere che usi Scrinium», until there is a web page for it. To be
 * completed by the user: nothing here comes from the app's data.
 */
export const CONTACT_MAILTO = mailto('scuole@onlitest.it', 'Usiamo Scrinium', [
  'Buongiorno, nella nostra scuola usiamo Scrinium.',
  '',
  'Scuola:',
  'Città:',
  'Suggerimenti:',
]);

/** Also written in the page, for those who read their mail in the browser. */
export const ISSUE_EMAIL = 'scrinium@onlitest.it';

/** Report of an error, for those without a GitHub account. */
export const ISSUE_MAILTO = mailto(ISSUE_EMAIL, 'Errore in Scrinium', [
  'Che cosa succede:',
  '',
  'Che cosa stavi facendo:',
  '',
  "Windows, macOS o server d'istituto:",
  'Versione (è nella pagina Informazioni):',
]);

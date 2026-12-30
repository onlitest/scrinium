/**
 * The external addresses of the app (docs/specs/informazioni.md §3). The
 * desktop app opens only these: keep `internal/links` in step.
 */
export const SOURCE_URL = 'https://github.com/onlitest/scrinium';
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

const CONTACT_SUBJECT = 'Usiamo Scrinium';
/** To be completed by the user: nothing here comes from the app's data. */
const CONTACT_BODY = [
  'Buongiorno, nella nostra scuola usiamo Scrinium.',
  '',
  'Scuola:',
  'Città:',
  'Suggerimenti:',
].join('\r\n');

/** «Facci sapere che usi Scrinium», until there is a web page for it. */
export const CONTACT_MAILTO =
  'mailto:scuole@onlitest.it' +
  `?subject=${encodeURIComponent(CONTACT_SUBJECT)}&body=${encodeURIComponent(CONTACT_BODY)}`;

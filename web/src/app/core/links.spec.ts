// Spec: docs/specs/informazioni.md §2.4 and §3.
import {
  CONTACT_MAILTO,
  GUIDES,
  GUIDES_URL,
  type GuideName,
  guideUrl,
  SCHOOLS_URL,
  SOURCE_URL,
} from './links';

describe('links', () => {
  it('has the exact addresses of the two sites', () => {
    expect(SOURCE_URL).toBe('https://github.com/onlitest/scrinium');
    expect(SCHOOLS_URL).toBe('https://www.onlitest.it/scuole/');
  });

  describe('guides', () => {
    it('has the address of the home and the title of every guide', () => {
      expect(GUIDES_URL).toBe('https://scrinium.onlitest.it/docs/');
      expect(GUIDES).toEqual({
        'primo-anno': 'Primo anno',
        'docenti-e-abilitazioni': 'Docenti e abilitazioni',
        'studenti-e-classi': 'Studenti e classi',
        'iniziativa-ia': "Gestire un'iniziativa IA",
        'altra-piattaforma': 'Altra piattaforma di IA',
        'google-workspace': 'Google Workspace',
        'consultare-la-tabella': 'Consultare la tabella',
        'backup-e-recupero': 'Backup e recupero',
        'chiudere-l-anno': "Chiudere l'anno",
      });
    });

    it('gives each guide a fixed address, without parameters', () => {
      for (const guide of Object.keys(GUIDES) as GuideName[]) {
        expect(guideUrl(guide)).toBe(`https://scrinium.onlitest.it/docs/guide/${guide}/`);
      }
    });
  });

  describe('CONTACT_MAILTO', () => {
    const [address, query, ...rest] = CONTACT_MAILTO.split('?');
    const parameters = (query ?? '').split('&').map((p) => {
      const at = p.indexOf('=');
      // Not URLSearchParams, which would also accept «+» for a space.
      return [p.slice(0, at), decodeURIComponent(p.slice(at + 1))] as const;
    });

    it('writes to scuole@onlitest.it only, with a subject and a body', () => {
      expect(address).toBe('mailto:scuole@onlitest.it');
      expect(rest).toEqual([]);
      expect(parameters.map(([name]) => name).sort()).toEqual(['body', 'subject']);
    });

    it('has the subject and the body to complete, in lines separated by CRLF', () => {
      const values = Object.fromEntries(parameters);
      expect(values['subject']).toBe('Usiamo Scrinium');
      expect(values['body']).toBe(
        [
          'Buongiorno, nella nostra scuola usiamo Scrinium.',
          '',
          'Scuola:',
          'Città:',
          'Suggerimenti:',
        ].join('\r\n'),
      );
    });

    it('encodes the spaces as %20, never as +', () => {
      expect(CONTACT_MAILTO).not.toContain('+');
      expect(CONTACT_MAILTO).toContain('subject=Usiamo%20Scrinium');
      expect(CONTACT_MAILTO).toMatch(/^[\x21-\x7e]+$/);
    });
  });
});

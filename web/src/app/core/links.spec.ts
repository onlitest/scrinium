// Spec: docs/specs/informazioni.md §2.4 and §3.
import {
  DOWNLOAD_URL,
  GUIDES,
  GUIDES_URL,
  type GuideName,
  guideUrl,
  ISSUE_MAILTO,
  ISSUE_URL,
  RELEASES_URL,
  SCHOOLS_URL,
  SOURCE_URL,
  USAGE_URL,
} from './links';

/** The recipient, the parameters in order and whatever follows a second «?». */
function parseMailto(url: string) {
  const [address, query, ...rest] = url.split('?');
  const parameters = (query ?? '').split('&').map((p) => {
    const at = p.indexOf('=');
    // Not URLSearchParams, which would also accept «+» for a space.
    return [p.slice(0, at), decodeURIComponent(p.slice(at + 1))] as const;
  });
  return { address, rest, parameters };
}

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

  it('has the exact address of the reports on GitHub', () => {
    expect(ISSUE_URL).toBe('https://github.com/onlitest/scrinium/issues/new/choose');
  });

  it('has the exact address of the form for the schools, without parameters', () => {
    expect(USAGE_URL).toBe('https://scrinium.onlitest.it/usiamo-scrinium/');
  });

  it('has the exact addresses of the new version and of all the versions, without parameters', () => {
    expect(DOWNLOAD_URL).toBe('https://scrinium.onlitest.it/scarica/');
    expect(RELEASES_URL).toBe('https://scrinium.onlitest.it/docs/riferimento/versioni/');
  });

  describe('ISSUE_MAILTO', () => {
    const { address, rest, parameters } = parseMailto(ISSUE_MAILTO);

    it('writes to scrinium@onlitest.it only, with a subject and a body', () => {
      expect(address).toBe('mailto:scrinium@onlitest.it');
      expect(rest).toEqual([]);
      expect(parameters.map(([name]) => name).sort()).toEqual(['body', 'subject']);
    });

    it('has the subject and the body to complete, in lines separated by CRLF', () => {
      const values = Object.fromEntries(parameters);
      expect(values['subject']).toBe('Errore in Scrinium');
      expect(values['body']).toBe(
        [
          'Che cosa succede:',
          '',
          'Che cosa stavi facendo:',
          '',
          "Windows, macOS o server d'istituto:",
          'Versione (è nella pagina Informazioni):',
        ].join('\r\n'),
      );
    });

    it('encodes the spaces as %20, never as +, and the apostrophe as %27', () => {
      expect(ISSUE_MAILTO).not.toContain('+');
      expect(ISSUE_MAILTO).toContain('subject=Errore%20in%20Scrinium');
      // encodeURIComponent leaves the apostrophe, which the desktop app refuses.
      expect(ISSUE_MAILTO).not.toContain("'");
      expect(ISSUE_MAILTO).toContain('d%27istituto');
      expect(ISSUE_MAILTO).toMatch(/^[\x21-\x7e]+$/);
    });
  });
});

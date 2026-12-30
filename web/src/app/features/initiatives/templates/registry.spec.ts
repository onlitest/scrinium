// Spec: docs/specs/modelli-iniziativa.md §2 (menu), §9 (registry).
import { TEMPLATES, findTemplate } from './registry';
import { GOOGLE_WORKSPACE } from './google-workspace/google-workspace';

describe('TEMPLATES', () => {
  it('lists the platforms in the order of the menu', () => {
    expect(TEMPLATES.map((t) => t.id)).toEqual(['google-workspace']);
    expect(TEMPLATES[0]).toBe(GOOGLE_WORKSPACE);
  });

  it('has the texts of the menu', () => {
    expect(TEMPLATES.map((t) => [t.label, t.hint])).toEqual([
      ['Google Workspace', 'Gemini e Gemini Notebook'],
    ]);
  });

  // Spec: docs/specs/informazioni.md §2.4.
  it('tells the guide of each platform', () => {
    expect(TEMPLATES.map((t) => t.guide)).toEqual(['google-workspace']);
  });

  it('has no repeated id', () => {
    expect(new Set(TEMPLATES.map((t) => t.id)).size).toBe(TEMPLATES.length);
  });
});

describe('findTemplate', () => {
  it('finds every template by id', () => {
    for (const t of TEMPLATES) expect(findTemplate(t.id)).toBe(t);
  });

  it('finds nothing for an unknown id or for no template', () => {
    for (const id of [
      '',
      'inesistente',
      'Google Workspace',
      'GOOGLE-WORKSPACE',
      'google-workspace ',
      'google',
      '__proto__',
      'constructor',
    ]) {
      expect(findTemplate(id), JSON.stringify(id)).toBeFalsy();
    }
  });
});

// Spec: docs/specs/fetta-1.md §5 (student profile).
import { displayName, lookupValue, StudentProfile, validateProfile } from './profile';

describe('validateProfile', () => {
  it('rejects an empty profile with "_": "empty"', () => {
    const r = validateProfile({});
    expect(r.ok).toBe(false);
    expect(r.errors._).toBe('empty');
  });

  it('treats whitespace-only fields as empty', () => {
    const r = validateProfile({ first_name: '  ', last_name: '\t', email: ' ', external_id: '' });
    expect(r.ok).toBe(false);
    expect(r.errors._).toBe('empty');
  });

  it.each<[string, StudentProfile]>([
    ['last_name', { last_name: 'Rossi' }],
    ['first_name', { first_name: 'Mario' }],
    ['email', { email: 'mario.rossi@example.it' }],
    ['external_id', { external_id: 'R0001' }],
  ])('accepts a profile with only %s', (_field, p) => {
    const r = validateProfile(p);
    expect(r.ok).toBe(true);
    expect(r.errors).toEqual({});
  });

  it('accepts a complete profile', () => {
    const r = validateProfile({
      first_name: 'Mario',
      last_name: 'Rossi',
      email: 'mario.rossi@scuola.example.it',
      external_id: 'R0001',
    });
    expect(r).toEqual({ ok: true, errors: {} });
  });

  it.each(['mario', 'mario@example', 'a@b@example.it', '@example.it', 'mario@', 'mario.example.it'])(
    'rejects the invalid email %j',
    (email) => {
      const r = validateProfile({ last_name: 'Rossi', email });
      expect(r.ok).toBe(false);
      expect(r.errors.email).toBe('invalid_email');
      expect(r.errors._).toBeUndefined();
    },
  );

  it('reports invalid_email (not empty) when the email is the only field', () => {
    const r = validateProfile({ email: 'not-an-email' });
    expect(r.ok).toBe(false);
    expect(r.errors.email).toBe('invalid_email');
    expect(r.errors._).toBeUndefined();
  });

  it.each(['a@b.it', 'mario.rossi@example.it', 'm+tag@sub.example.co.uk'])('accepts the valid email %j', (email) => {
    expect(validateProfile({ email }).ok).toBe(true);
  });

  it('treats an empty email as absent', () => {
    const r = validateProfile({ last_name: 'Rossi', email: '' });
    expect(r.ok).toBe(true);
    expect(r.errors.email).toBeUndefined();
  });
});

describe('lookupValue', () => {
  it('prefers the external id', () => {
    expect(lookupValue({ external_id: 'R0001', email: 'mario@example.it', last_name: 'Rossi' })).toBe('ext:R0001');
  });

  it('falls back to the email', () => {
    expect(lookupValue({ email: 'mario@example.it', last_name: 'Rossi' })).toBe('email:mario@example.it');
  });

  it('returns null without external id or email', () => {
    expect(lookupValue({ first_name: 'Mario', last_name: 'Rossi' })).toBeNull();
    expect(lookupValue({})).toBeNull();
  });

  it('treats empty strings as absent', () => {
    expect(lookupValue({ external_id: '', email: 'mario@example.it' })).toBe('email:mario@example.it');
    expect(lookupValue({ external_id: '', email: '' })).toBeNull();
  });
});

describe('displayName', () => {
  it('is "Cognome Nome" (last name first)', () => {
    expect(displayName({ first_name: 'Mario', last_name: 'Rossi', email: 'm@example.it' })).toBe('Rossi Mario');
  });

  it('uses the last name alone', () => {
    expect(displayName({ last_name: 'Rossi' })).toBe('Rossi');
  });

  it('uses the first name alone', () => {
    expect(displayName({ first_name: 'Mario' })).toBe('Mario');
  });

  it('falls back to the email when there is no name', () => {
    expect(displayName({ email: 'mario@example.it', external_id: 'R0001' })).toBe('mario@example.it');
  });

  it('falls back to the external id last', () => {
    expect(displayName({ external_id: 'R0001' })).toBe('R0001');
  });

  it('ignores empty name fields', () => {
    expect(displayName({ first_name: '', last_name: '', email: 'mario@example.it' })).toBe('mario@example.it');
  });
});

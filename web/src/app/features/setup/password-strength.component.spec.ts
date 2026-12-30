// Spec: docs/specs/fetta-1.md, «Regole della password».
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { PasswordStrengthComponent } from './password-strength.component';

describe('PasswordStrengthComponent', () => {
  let fixture: ComponentFixture<PasswordStrengthComponent>;

  const textFor = (password: string): string => {
    fixture.componentRef.setInput('password', password);
    fixture.detectChanges();
    return (fixture.nativeElement as HTMLElement).textContent.replace(/\s+/g, ' ').trim();
  };

  beforeEach(() => {
    TestBed.configureTestingModule({ imports: [PasswordStrengthComponent] });
    fixture = TestBed.createComponent(PasswordStrengthComponent);
  });

  it.each([
    ['a', 'Troppo corta'],
    ['Abcdefghijkl1', 'Troppo corta'], // 13, nothing else missing
    ['abcdefghijklm1', 'Manca una maiuscola'],
    ['ABCDEFGHIJKLM1', 'Manca una minuscola'],
    ['Abcdefghijklmn', 'Manca un numero'],
    ['12345678901234', 'Manca una maiuscola e una minuscola'],
    ['abcdefghijklmn', 'Manca una maiuscola e un numero'],
    ['ABCDEFGHIJKLMN', 'Manca una minuscola e un numero'],
    ['!!!!!!!!!!!!!!', 'Manca una maiuscola, una minuscola e un numero'],
    ['casa mare sole vento', 'Manca una maiuscola e un numero'],
    ['Abcdefghijklm1', 'Accettabile'],
    ['Casamare solevento lunga7', 'Accettabile'], // 3 words
    ['Casa mare sole vento 7', 'Robusta'],
  ])('%j → «Robustezza: %s»', (password, text) => {
    expect(textFor(password)).toBe(`Robustezza: ${text}`);
  });

  it('follows what is being written', () => {
    expect(textFor('Casa mare')).toBe('Robustezza: Troppo corta');
    expect(textFor('Casa mare sole vento')).toBe('Robustezza: Manca un numero');
    expect(textFor('Casa mare sole vento 7')).toBe('Robustezza: Robusta');
    expect(textFor('Casa mare s 7')).toBe('Robustezza: Troppo corta');
  });
});

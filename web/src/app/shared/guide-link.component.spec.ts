// Spec: docs/specs/informazioni.md §2.4 and §3 (GuideLinkComponent).
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { type GuideName } from '../core/links';
import { GuideLinkComponent } from './guide-link.component';

type GoWindow = Window & { go?: unknown };
const win = window as GoWindow;

const clean = (text: string | null) => (text ?? '').replace(/\s+/g, ' ').trim();

describe('GuideLinkComponent', () => {
  let fixture: ComponentFixture<GuideLinkComponent>;
  /** What the link did to each click; jsdom never follows it. */
  let prevented: boolean[];

  const observe = (event: Event) => {
    prevented.push(event.defaultPrevented);
    event.preventDefault();
  };

  const host = (): HTMLElement => fixture.nativeElement;

  const link = (): HTMLAnchorElement => {
    const links = host().querySelectorAll('a');
    expect(links).toHaveLength(1);
    return links[0];
  };

  const render = (guide: GuideName) => {
    fixture = TestBed.createComponent(GuideLinkComponent);
    fixture.componentRef.setInput('guide', guide);
    fixture.detectChanges();
  };

  const click = () =>
    link().dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));

  /** The text without what only screen readers get. */
  const visibleText = () => {
    const copy = link().cloneNode(true) as HTMLElement;
    for (const hidden of copy.querySelectorAll('.visually-hidden, .sr-only')) hidden.remove();
    return clean(copy.textContent);
  };

  const accessibleName = () => clean(link().getAttribute('aria-label') ?? link().textContent);

  beforeEach(() => {
    delete win.go;
    prevented = [];
    // On window: it runs after every listener of the link.
    window.addEventListener('click', observe);
    TestBed.configureTestingModule({ imports: [GuideLinkComponent] });
  });

  afterEach(() => {
    window.removeEventListener('click', observe);
    delete win.go;
  });

  it.each<[GuideName, string]>([
    ['studenti-e-classi', 'Studenti e classi'],
    ['chiudere-l-anno', "Chiudere l'anno"],
  ])('%s: shows a question mark, and its name has the title of the guide', (guide, title) => {
    render(guide);
    expect(visibleText()).toBe('?');
    expect(accessibleName()).toBe(`Guida: ${title}`);
    expect(link().title).toBe(`Guida: ${title}`);
  });

  it('shows the title too when asked', () => {
    render('google-workspace');
    fixture.componentRef.setInput('showTitle', true);
    fixture.detectChanges();
    expect(visibleText()).toMatch(/^\? ?Google Workspace$/);
    expect(accessibleName()).toBe('Guida: Google Workspace');
  });

  it('opens the fixed address in another tab, without opener and referrer', () => {
    render('backup-e-recupero');
    expect(link().getAttribute('href')).toBe(
      'https://scrinium.onlitest.it/docs/guide/backup-e-recupero/',
    );
    expect(link().getAttribute('target')).toBe('_blank');
    expect(link().getAttribute('rel')).toBe('noopener noreferrer');
  });

  it('follows its input', () => {
    render('iniziativa-ia');
    fixture.componentRef.setInput('guide', 'google-workspace');
    fixture.detectChanges();
    expect(link().getAttribute('href')).toBe(
      'https://scrinium.onlitest.it/docs/guide/google-workspace/',
    );
    expect(accessibleName()).toBe('Guida: Google Workspace');
  });

  it('is not printed', () => {
    render('studenti-e-classi');
    const unprinted = link().closest('.no-print');
    expect(unprinted).not.toBeNull();
    expect(host().contains(unprinted)).toBe(true);
  });

  it('in the desktop app opens through OpenLink', () => {
    const OpenLink = vi.fn((_url: string) => Promise.resolve());
    win.go = { main: { Desktop: { OpenLink } } };
    render('primo-anno');
    expect(OpenLink).not.toHaveBeenCalled();

    click();

    expect(prevented).toEqual([true]);
    expect(OpenLink.mock.calls).toEqual([['https://scrinium.onlitest.it/docs/guide/primo-anno/']]);
  });

  it('in a browser leaves the click to the browser', () => {
    render('primo-anno');
    click();
    expect(prevented).toEqual([false]);
  });
});

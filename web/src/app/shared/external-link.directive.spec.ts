// Spec: docs/specs/informazioni.md §3 (ExternalLinkDirective).
import { ChangeDetectionStrategy, Component, signal } from '@angular/core';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { ExternalLinkDirective } from './external-link.directive';

const SITE = 'https://www.onlitest.it/scuole/';
const EMAIL =
  'mailto:scrinium@onlitest.it?subject=Errore%20in%20Scrinium&body=Che%20cosa%20succede%3A%0D%0A';

@Component({
  selector: 'app-link-host',
  imports: [ExternalLinkDirective],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<a appExternalLink [href]="url()"><span>Apri</span></a>`,
})
class HostComponent {
  readonly url = signal(SITE);
}

type GoWindow = Window & { go?: unknown };
const win = window as GoWindow;

describe('ExternalLinkDirective', () => {
  let fixture: ComponentFixture<HostComponent>;
  /** What the directive did to each click; jsdom never follows the link. */
  let prevented: boolean[];

  const observe = (event: Event) => {
    prevented.push(event.defaultPrevented);
    event.preventDefault();
  };

  const link = (): HTMLAnchorElement => fixture.nativeElement.querySelector('a');

  const render = (url: string) => {
    fixture = TestBed.createComponent(HostComponent);
    fixture.componentInstance.url.set(url);
    fixture.detectChanges();
  };

  const click = (target: Element = link()) =>
    target.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));

  beforeEach(() => {
    delete win.go;
    prevented = [];
    // On window: it runs after every listener of the link.
    window.addEventListener('click', observe);
    TestBed.configureTestingModule({ imports: [HostComponent] });
  });

  afterEach(() => {
    window.removeEventListener('click', observe);
    delete win.go;
  });

  it('opens a site in another tab, without opener and referrer', () => {
    render(SITE);
    expect(link().getAttribute('href')).toBe(SITE);
    expect(link().getAttribute('target')).toBe('_blank');
    expect(link().getAttribute('rel')).toBe('noopener noreferrer');
  });

  it('does not open a tab for the email', () => {
    render(EMAIL);
    expect(link().getAttribute('href')).toBe(EMAIL);
    expect(link().hasAttribute('target')).toBe(false);
  });

  describe.each([
    ['a site', SITE],
    ['the email', EMAIL],
  ])('click on %s', (_name, url) => {
    it('with the desktop bridge is cancelled and calls OpenLink with the address', () => {
      const OpenLink = vi.fn(() => Promise.resolve());
      win.go = { main: { Desktop: { OpenLink } } };
      render(url);

      click();

      expect(prevented).toEqual([true]);
      expect(OpenLink.mock.calls).toEqual([[url]]);
    });

    it('without the bridge is left to the browser', () => {
      render(url);
      click();
      expect(prevented).toEqual([false]);
    });

    it('with window.go but no main.Desktop is left to the browser', () => {
      win.go = { main: {} };
      render(url);
      click();
      expect(prevented).toEqual([false]);
    });
  });

  it('works on a click on an element inside the link', () => {
    const OpenLink = vi.fn(() => Promise.resolve());
    win.go = { main: { Desktop: { OpenLink } } };
    render(SITE);

    click(link().querySelector('span')!);

    expect(prevented).toEqual([true]);
    expect(OpenLink.mock.calls).toEqual([[SITE]]);
  });

  it('does not call OpenLink before a click', () => {
    const OpenLink = vi.fn(() => Promise.resolve());
    win.go = { main: { Desktop: { OpenLink } } };
    render(SITE);
    expect(OpenLink).not.toHaveBeenCalled();
  });
});

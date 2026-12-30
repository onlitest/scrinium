import { computed, Directive, input } from '@angular/core';

/** Opens an address with the browser or the mail program of the system. */
type OpenLinkBinding = (url: string) => Promise<unknown>;

type WailsWindow = Window & { go?: { main?: { Desktop?: { OpenLink?: unknown } } } };

/**
 * A link that leaves the app: `<a appExternalLink [href]="SCHOOLS_URL">`.
 * Web pages open in another tab. The webview of the desktop app opens neither
 * tabs nor mail, so there the click goes to `main.Desktop.OpenLink`.
 */
@Directive({
  selector: 'a[appExternalLink]',
  host: {
    '[attr.href]': 'href()',
    '[attr.target]': "isWebPage() ? '_blank' : null",
    '[attr.rel]': "isWebPage() ? 'noopener noreferrer' : null",
    '(click)': 'open($event)',
  },
})
export class ExternalLinkDirective {
  readonly href = input.required<string>();
  protected readonly isWebPage = computed(() => this.href().startsWith('https:'));

  protected open(event: Event): void {
    const openLink = (window as WailsWindow).go?.main?.Desktop?.OpenLink;
    if (typeof openLink !== 'function') return;
    event.preventDefault();
    (openLink as OpenLinkBinding)(this.href()).catch((error: unknown) =>
      console.error('Link not opened', error),
    );
  }
}

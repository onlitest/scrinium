import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { SessionService } from '../../core/session/session.service';

/**
 * «Torna all'accesso», above the card of the pages opened from the login page:
 * the desktop app has no browser back button. Leaving the page drops what was
 * typed in it.
 */
@Component({
  selector: 'app-back-to-login',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <button class="btn btn-quiet" type="button" (click)="back()">
      <span aria-hidden="true">←</span> Torna all'accesso
    </button>
  `,
  styles: `
    :host {
      width: min(40rem, 100%);
      margin-bottom: 0.5rem;
    }
  `,
})
export class BackToLoginComponent {
  private readonly session = inject(SessionService);

  protected back(): void {
    void this.session.startLogin('/dashboard');
  }
}

import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  inject,
  Injector,
  signal,
} from '@angular/core';
import { SessionService } from '../../core/session/session.service';
import { CodeTextComponent } from '../../shared/code-text.component';
import { focusHeading } from '../../shared/focus-heading';
import { BackToLoginComponent } from '../auth/back-to-login.component';
import { AccountActivationService } from '../setup/account-activation.service';
import { AccountStepComponent } from '../setup/account-step.component';
import { TotpStepComponent } from '../setup/totp-step.component';
import { ActivationFlowService } from './activation-flow.service';
import { CodeStepComponent } from './code-step.component';
import { BrandComponent } from '../../shared/brand.component';

type ActivationStep = 'code' | 'account' | 'totp' | 'done';

/**
 * `/attiva` (US-05): an invited user activates the account, with the account
 * and second-factor steps of the first run, and gets the fingerprint to tell
 * the principal. No session needed.
 */
@Component({
  selector: 'app-activation-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [
    ActivationFlowService,
    { provide: AccountActivationService, useExisting: ActivationFlowService },
  ],
  imports: [
    BrandComponent,
    BackToLoginComponent,
    CodeStepComponent,
    AccountStepComponent,
    TotpStepComponent,
    CodeTextComponent,
  ],
  template: `
    <main class="page-center">
      <app-brand />
      @if (step() !== 'done') {
        <app-back-to-login />
      }
      <section class="card">
        @switch (step()) {
          @case ('code') {
            <app-code-step (next)="go('account')" />
          }
          @case ('account') {
            <app-account-step (back)="go('code')" (next)="go('totp')" />
          }
          @case ('totp') {
            <app-totp-step [canGoBack]="true" (back)="go('account')" (next)="go('done')" />
          }
          @case ('done') {
            <h1>Account attivato</h1>
            <app-code-text [text]="flow.fingerprint()" label="Impronta della tua chiave" />
            <p>
              Comunica questa impronta al dirigente: la confronterà prima di darti accesso ai dati.
            </p>
            <div class="actions">
              <span class="spacer"></span>
              <button class="btn" type="button" (click)="login()">Accedi</button>
            </div>
          }
        }
      </section>
    </main>
  `,
})
export class ActivationPageComponent {
  protected readonly flow = inject(ActivationFlowService);
  private readonly session = inject(SessionService);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  protected readonly step = signal<ActivationStep>('code');

  protected go(step: ActivationStep): void {
    this.step.set(step);
    focusHeading(this.host.nativeElement, this.injector);
  }

  protected login(): void {
    void this.session.startLogin('/dashboard');
  }
}

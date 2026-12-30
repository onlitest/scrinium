import {
  ChangeDetectionStrategy,
  Component,
  computed,
  ElementRef,
  inject,
  Injector,
  OnInit,
  signal,
} from '@angular/core';
import { KeyringService } from '../../core/session/keyring.service';
import { SessionService } from '../../core/session/session.service';
import { SetupStatusService } from '../../core/session/setup-status.service';
import { focusHeading } from '../../shared/focus-heading';
import { AccountActivationService } from './account-activation.service';
import { AccountStepComponent } from './account-step.component';
import { DoneStepComponent } from './done-step.component';
import { InterruptedStepComponent } from './interrupted-step.component';
import { LoginStepComponent } from './login-step.component';
import { NoticeStepComponent } from './notice-step.component';
import { RecoveryStepComponent } from './recovery-step.component';
import { SchoolStepComponent } from './school-step.component';
import { SetupFlowService } from './setup-flow.service';
import { TotpStepComponent } from './totp-step.component';
import { initialStep, SetupStep, STEP_COUNT, STEP_NUMBER } from './setup-steps';
import { BrandComponent } from '../../shared/brand.component';
import { GuideLinkComponent } from '../../shared/guide-link.component';

/**
 * `/primo-avvio`: the first-run wizard, one step at a time (spec §6). The
 * starting step depends on the server status, the session and the keyring.
 */
@Component({
  selector: 'app-setup-wizard',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [
    SetupFlowService,
    { provide: AccountActivationService, useExisting: SetupFlowService },
  ],
  imports: [
    GuideLinkComponent,
    BrandComponent,
    NoticeStepComponent,
    SchoolStepComponent,
    AccountStepComponent,
    TotpStepComponent,
    LoginStepComponent,
    RecoveryStepComponent,
    DoneStepComponent,
    InterruptedStepComponent,
  ],
  template: `
    <main class="page-center">
      <app-brand kind="endorsed" />
      <section class="card wizard">
        @if (step(); as current) {
          <p class="progress">
            Passo {{ stepNumber() }} di {{ stepCount }} <app-guide-link guide="primo-anno" />
          </p>
          @switch (current) {
            @case ('notice') {
              <app-notice-step (next)="go('school')" />
            }
            @case ('school') {
              <app-school-step (back)="go('notice')" (next)="go('account')" />
            }
            @case ('account') {
              <app-account-step (back)="go('school')" (next)="go('totp')" />
            }
            @case ('totp') {
              <app-totp-step (next)="go('login')" />
            }
            @case ('login') {
              <app-login-step />
            }
            @case ('recovery') {
              <app-recovery-step (next)="go('done')" />
            }
            @case ('done') {
              <app-done-step />
            }
            @case ('interrupted') {
              <app-interrupted-step />
            }
          }
        } @else if (loadError()) {
          <h1>Primo avvio</h1>
          <p class="alert" role="alert">{{ loadError() }}</p>
        } @else {
          <p role="status">Caricamento…</p>
        }
      </section>
    </main>
  `,
  styles: `
    .wizard {
      width: min(46rem, 100%) !important;
    }
    .progress {
      margin: 0 0 0.5rem;
      font-size: 0.875rem;
      color: var(--ink-soft);
    }
  `,
})
export class SetupWizardComponent implements OnInit {
  private readonly status = inject(SetupStatusService);
  private readonly session = inject(SessionService);
  private readonly keyring = inject(KeyringService);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  protected readonly step = signal<SetupStep | null>(null);
  protected readonly loadError = signal('');
  protected readonly stepCount = STEP_COUNT;
  protected readonly stepNumber = computed(() => STEP_NUMBER[this.step() ?? 'notice']);

  async ngOnInit(): Promise<void> {
    try {
      const status = await this.status.load();
      const hasSession = status.principal_active && !!(await this.session.ensure());
      this.step.set(initialStep(status, hasSession, this.keyring.unlocked()));
    } catch {
      this.loadError.set('Il server non risponde: riprova tra poco.');
    }
  }

  protected go(step: SetupStep): void {
    this.step.set(step);
    focusHeading(this.host.nativeElement, this.injector);
  }
}

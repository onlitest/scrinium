import {
  ChangeDetectionStrategy,
  Component,
  computed,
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
import { fullName } from '../teachers/teacher-labels';
import { ChoiceStepComponent } from './choice-step.component';
import { RecoveryFlowService } from './recovery-flow.service';
import { SheetStepComponent } from './sheet-step.component';
import { TakeoverConsequencesComponent } from './takeover-consequences.component';
import { BrandComponent } from '../../shared/brand.component';

type RecoveryStep = 'sheet' | 'choice' | 'account' | 'totp' | 'done';

/**
 * `/recupero` (US-34): with the recovery sheet a principal gets their account
 * back, or a new one takes the place of another, who is revoked at once. The
 * account and second-factor steps are those of the first run. No session needed.
 */
@Component({
  selector: 'app-recovery-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [
    RecoveryFlowService,
    { provide: AccountActivationService, useExisting: RecoveryFlowService },
  ],
  imports: [
    BrandComponent,
    BackToLoginComponent,
    SheetStepComponent,
    ChoiceStepComponent,
    AccountStepComponent,
    TotpStepComponent,
    TakeoverConsequencesComponent,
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
          @case ('sheet') {
            <app-sheet-step (next)="go('choice')" />
          }
          @case ('choice') {
            <app-choice-step (next)="go('account')" />
          }
          @case ('account') {
            <app-account-step (back)="go('choice')" (next)="go('totp')" />
          }
          @case ('totp') {
            <app-totp-step
              [canGoBack]="true"
              [submitLabel]="takeover() ? 'Subentra e revoca ' + name() : 'Recupera l\\'account'"
              [busyLabel]="takeover() ? 'Subentro in corso…' : 'Recupero in corso…'"
              [confirmation]="confirmation()"
              (back)="go('account')"
              (next)="go('done')"
            >
              @if (takeover()) {
                <app-takeover-consequences [name]="name()" />
              }
            </app-totp-step>
          }
          @case ('done') {
            @if (takeover()) {
              <h1>Subentro completato</h1>
              <p>L'account di {{ name() }} è stato revocato.</p>
            } @else {
              <h1>Accesso recuperato</h1>
            }
            <p class="notice">
              Il foglio che hai usato è stato aperto: creane uno nuovo da «Backup e chiavi» e
              distruggi il vecchio.
            </p>
            <p>
              La tua chiave è nuova. Se nella scuola c'è un altro dirigente, comunicagli questa
              impronta: gli servirà per confrontarla.
            </p>
            <app-code-text [text]="flow.fingerprint()" label="Impronta della tua chiave" />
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
export class RecoveryPageComponent {
  protected readonly flow = inject(RecoveryFlowService);
  private readonly session = inject(SessionService);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  protected readonly step = signal<RecoveryStep>('sheet');
  protected readonly takeover = computed(() => this.flow.choice()?.mode === 'takeover');
  /** «Cognome Nome» of the chosen principal. */
  protected readonly name = computed(() => {
    const choice = this.flow.choice();
    return choice ? fullName(choice.principal) : '';
  });
  protected readonly confirmation = computed(() =>
    this.takeover()
      ? `Ho capito: l'account di ${this.name()} viene revocato subito e non potrà più entrare`
      : '',
  );

  protected go(step: RecoveryStep): void {
    this.step.set(step);
    focusHeading(this.host.nativeElement, this.injector);
  }

  protected login(): void {
    void this.session.startLogin('/backup');
  }
}

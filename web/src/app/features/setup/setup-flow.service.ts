import { inject, Injectable, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { SetupApi } from '../../core/api';
import { InvitationActivationService } from './invitation-activation.service';
import { normalizeSchoolCode } from './setup-steps';

/** School data of step 2. */
export interface SchoolForm {
  code: string;
  name: string;
}

/**
 * Orchestrates the first run up to the activation of the principal, on top of
 * the account activation shared with `/attiva`; step 5 has its own service,
 * shared with `/anno`.
 * Provided by the wizard component, so its secrets live only as long as the
 * wizard and are wiped on destroy.
 */
@Injectable()
export class SetupFlowService extends InvitationActivationService {
  private readonly setupApi = inject(SetupApi);

  /** Step 1: the initial notice was acknowledged. */
  readonly noticeAcknowledged = signal(false);
  /** Step 2 values (kept when going back and forth). */
  readonly school = signal<SchoolForm>({ code: '', name: '' });

  override readonly nameEditable = true;
  override readonly accountErrors = {
    already_configured: 'La scuola risulta già configurata: ricarica la pagina.',
    invalid_request:
      'Alcuni dati non sono validi: controlla codice meccanografico, denominazione e nomi.',
  };

  private activationCode: string | null = null;

  /**
   * End of step 3: creates the school and the principal (once), starts the
   * activation, derives the password secrets and asks for a TOTP secret
   * labelled with the chosen username.
   */
  override async register(password: string): Promise<void> {
    if (!this.activationCode) {
      const school = this.school();
      const account = this.account();
      const { activation_code } = await firstValueFrom(
        this.setupApi.setup({
          notice_acknowledged: true,
          school: { code: normalizeSchoolCode(school.code), name: school.name.trim() },
          principal: { first_name: account.firstName.trim(), last_name: account.lastName.trim() },
        }),
      );
      this.activationCode = activation_code;
    }
    await this.start(this.activationCode);
    await this.enrolStarted(password);
  }

  /** Step 4: see the base class. The activation code is then spent. */
  override async activate(totpCode: string): Promise<void> {
    await super.activate(totpCode);
    this.activationCode = null;
  }
}

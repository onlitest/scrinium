import { inject, Injectable } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import {
  ActivationApi,
  ActivationCompleteRequest,
  ActivationStart,
  ActivationTotp,
} from '../../core/api';
import { AccountActivationService } from './account-activation.service';

/**
 * Activation of an invited account with its activation code (US-05): common to
 * the first run, where the wizard gets the code itself, and to `/attiva`.
 */
@Injectable()
export abstract class InvitationActivationService extends AccountActivationService {
  private readonly activationApi = inject(ActivationApi);
  private started: ActivationStart | null = null;

  /** Starts (or restarts) the activation of the account of `code`. */
  protected async start(code: string): Promise<ActivationStart> {
    this.started = await firstValueFrom(this.activationApi.start(code));
    return this.started;
  }

  /** Enrols the password with the parameters of {@link start}. */
  protected enrolStarted(password: string): Promise<void> {
    return this.enrol(password, this.requireStarted().argon2);
  }

  protected override createTotp(username: string): Promise<ActivationTotp> {
    const { activation_id } = this.requireStarted();
    return firstValueFrom(this.activationApi.createTotp(activation_id, username));
  }

  protected override async complete(credentials: ActivationCompleteRequest): Promise<void> {
    const { activation_id } = this.requireStarted();
    await firstValueFrom(this.activationApi.complete(activation_id, credentials));
    this.started = null;
  }

  private requireStarted(): ActivationStart {
    if (!this.started) throw new Error('Activation not started');
    return this.started;
  }
}

import { Injectable } from '@angular/core';
import { InvitationActivationService } from '../setup/invitation-activation.service';

/** Activation from an invitation code (`/attiva`, US-05). Provided by the page. */
@Injectable()
export class ActivationFlowService extends InvitationActivationService {
  override readonly nameEditable = false;
  override readonly accountErrors = {};
  /** An account being reactivated keeps its username (US-38). */
  private keepsUsername = false;

  override get usernameEditable(): boolean {
    return !this.keepsUsername;
  }

  /**
   * Step 1: starts the activation. Spaces, hyphens and lowercase are allowed
   * in the code.
   *
   * @throws the HTTP error (`404 invalid_activation_code`).
   */
  async begin(code: string): Promise<void> {
    const { user } = await this.start(code.replace(/[\s-]/g, '').toUpperCase());
    this.keepsUsername = user.username !== null;
    this.account.update((a) => ({
      firstName: user.first_name,
      lastName: user.last_name,
      username: user.username ?? a.username,
    }));
  }

  override register(password: string): Promise<void> {
    return this.enrolStarted(password);
  }
}

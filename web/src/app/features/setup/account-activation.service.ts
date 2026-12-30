import { Injectable, OnDestroy, signal } from '@angular/core';
import { ActivationCompleteRequest, ActivationTotp } from '../../core/api';
import {
  type Argon2Params,
  type Bytes,
  derivePasswordSecrets,
  encryptPrivateKey,
  generateKeyPair,
  PasswordSecrets,
  publicKeyFingerprint,
  toBase64Url,
} from '../../core/crypto';
import { normalizeUsername } from './setup-steps';

/** Account data (the password is never stored here). */
export interface AccountForm {
  lastName: string;
  firstName: string;
  username: string;
}

/**
 * New credentials of an account: the state and the cryptography behind the
 * steps «Il tuo account» and «Secondo fattore», shared by the first run, by
 * `/attiva` (US-05) and by `/recupero` (US-34). Each page provides its own
 * subclass under this token, so the secrets live only as long as the page and
 * are wiped on destroy. The subclass says which API they go to.
 */
@Injectable()
export abstract class AccountActivationService implements OnDestroy {
  /** Values of the account step, without the password. */
  readonly account = signal<AccountForm>({ lastName: '', firstName: '', username: '' });
  /** TOTP secret to enrol. */
  readonly totp = signal<ActivationTotp | null>(null);
  /** Fingerprint of the new public key, computed here from the generated pair. */
  readonly fingerprint = signal('');

  /** True if the user types the name too; false if it comes from the invitation. */
  abstract readonly nameEditable: boolean;
  /** Messages of the account step by API error code, on top of the common ones. */
  abstract readonly accountErrors: Record<string, string>;
  /** Messages of the second-factor step by API error code, on top of the common ones. */
  readonly activationErrors: Record<string, string> = {};

  private secrets: PasswordSecrets | null = null;

  /**
   * End of the account step: derives the password secrets and asks for a
   * TOTP secret. Can be repeated after going back.
   */
  abstract register(password: string): Promise<void>;

  /** False if the username is only shown, because the account already has one. */
  get usernameEditable(): boolean {
    return true;
  }

  /** Asks the server for a TOTP secret labelled with `username`. */
  protected abstract createTotp(username: string): Promise<ActivationTotp>;

  /** Sends the new credentials and public key to the server. */
  protected abstract complete(
    credentials: ActivationCompleteRequest,
    publicKey: Bytes,
  ): Promise<void>;

  /**
   * Derives the password secrets with the parameters given by the server and
   * gets a TOTP secret labelled with the username of this submission: going
   * back and changing it repeats this, so the QR label always matches.
   */
  protected async enrol(password: string, argon2: Argon2Params): Promise<void> {
    this.wipeSecrets();
    this.secrets = await derivePasswordSecrets(password, argon2);
    this.totp.set(await this.createTotp(normalizeUsername(this.account().username)));
  }

  /**
   * End of the second-factor step: generates the key pair, encrypts the
   * private key with the unlock key and completes the activation with the
   * TOTP code.
   */
  async activate(totpCode: string): Promise<void> {
    if (!this.secrets) throw new Error('Activation not started');
    const { privateKey, publicKey } = await generateKeyPair();
    try {
      const encrypted = await encryptPrivateKey(privateKey, this.secrets.unlockKey);
      await this.complete(
        {
          username: normalizeUsername(this.account().username),
          auth_secret: toBase64Url(this.secrets.authSecret),
          totp_code: totpCode.trim(),
          public_key: toBase64Url(publicKey),
          encrypted_private_key: toBase64Url(encrypted),
        },
        publicKey,
      );
    } finally {
      privateKey.fill(0);
    }
    this.fingerprint.set(await publicKeyFingerprint(publicKey));
    this.wipeSecrets();
    this.totp.set(null);
  }

  /** Wipes every secret held by the page. */
  ngOnDestroy(): void {
    this.wipeSecrets();
    this.totp.set(null);
  }

  private wipeSecrets(): void {
    this.secrets?.authSecret.fill(0);
    this.secrets?.unlockKey.fill(0);
    this.secrets = null;
  }
}

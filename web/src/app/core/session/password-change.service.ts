import { inject, Injectable } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { MeApi } from '../api';
import {
  type Bytes,
  decryptPrivateKey,
  derivePasswordSecrets,
  encryptPrivateKey,
  fromBase64Url,
  type PasswordSecrets,
  toBase64Url,
} from '../crypto';

/** What the user types to change the password. */
export interface PasswordChange {
  current: string;
  next: string;
  totpCode: string;
}

/**
 * Change of the user's own password (US-37, spec fetta-6 §3): the private
 * key is encrypted again here with the new password, so the key pair and
 * everything wrapped for it stay the same. The keyring is not touched.
 */
@Injectable({ providedIn: 'root' })
export class PasswordChangeService {
  private readonly api = inject(MeApi);

  /**
   * @throws CryptoError('key_mismatch') if the current password is wrong:
   *   nothing is sent. Otherwise the HTTP error (`403 invalid_credentials`,
   *   `409 password_change_not_started`, `423 account_locked`).
   */
  async change({ current, next, totpCode }: PasswordChange): Promise<void> {
    const material = await firstValueFrom(this.api.keys());
    const secrets: PasswordSecrets[] = [];
    let privateKey: Bytes | null = null;
    try {
      const old = await derivePasswordSecrets(current, material.argon2);
      secrets.push(old);
      privateKey = await decryptPrivateKey(
        fromBase64Url(material.encrypted_private_key),
        old.unlockKey,
      );
      const { argon2 } = await firstValueFrom(this.api.startPasswordChange());
      const fresh = await derivePasswordSecrets(next, argon2);
      secrets.push(fresh);
      const encrypted = await encryptPrivateKey(privateKey, fresh.unlockKey);
      await checkOpens(encrypted, fresh.unlockKey, privateKey);
      await firstValueFrom(
        this.api.changePassword({
          current_auth_secret: toBase64Url(old.authSecret),
          totp_code: totpCode.trim(),
          auth_secret: toBase64Url(fresh.authSecret),
          encrypted_private_key: toBase64Url(encrypted),
        }),
      );
    } finally {
      privateKey?.fill(0);
      for (const { authSecret, unlockKey } of secrets) {
        authSecret.fill(0);
        unlockKey.fill(0);
      }
    }
  }
}

/** The server cannot check the envelope: a wrong one would lose the key for good. */
async function checkOpens(envelope: Bytes, unlockKey: Bytes, expected: Bytes): Promise<void> {
  const opened = await decryptPrivateKey(envelope, unlockKey);
  const same = opened.length === expected.length && opened.every((b, i) => b === expected[i]);
  opened.fill(0);
  if (!same) throw new Error('The encrypted private key does not open');
}

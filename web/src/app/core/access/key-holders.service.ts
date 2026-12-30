import { inject, Injectable } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { GrantsApi, KeyHolder, User, UsersApi } from '../api';
import { Bytes, fromBase64Url, publicKeyFromPrivate, wrapKeyBase64 } from '../crypto';
import { mapInBatches } from '../batches';
import { KeyringService } from '../session/keyring.service';
import { SessionService } from '../session/session.service';
import { KeyOwner, RecipientKeysService } from './recipient-keys.service';

/** A key holder whose fingerprint the principal has to compare first. */
export interface HolderToCompare extends KeyOwner {
  first_name: string;
  last_name: string;
}

/** Identifies a compared key: another key of the same user has to be compared again. */
export function comparedKey(holder: KeyOwner): string {
  return `${holder.id}:${holder.public_key}`;
}

/**
 * The users who receive a new key that replaces one they have: rotation (spec
 * fetta-4 §7), cleanup of the students and renewal of initiatives (spec
 * fetta-5 §7). Their public keys come from the server: nothing may be wrapped
 * for them before {@link missingComparisons} is empty.
 */
@Injectable({ providedIn: 'root' })
export class KeyHoldersService {
  private readonly usersApi = inject(UsersApi);
  private readonly grantsApi = inject(GrantsApi);
  private readonly recipients = inject(RecipientKeysService);
  private readonly keyring = inject(KeyringService);
  private readonly session = inject(SessionService);

  /**
   * The holders of the registry key to compare, as far as the list of users
   * tells: a preview for the dialogs, to check again on the snapshot.
   */
  async registryPreview(): Promise<HolderToCompare[]> {
    const users = await firstValueFrom(this.usersApi.list());
    return this.unverifiedUsers(users.filter((user) => user.has_registry_key));
  }

  /** Like {@link registryPreview}, for the key of an initiative. */
  async initiativePreview(initiativeId: string): Promise<HolderToCompare[]> {
    const [users, grants] = await Promise.all([
      firstValueFrom(this.usersApi.list()),
      firstValueFrom(this.grantsApi.list(initiativeId)),
    ]);
    const ids = new Set(grants.map((grant) => grant.user_id));
    return this.unverifiedUsers(users.filter((user) => ids.has(user.id)));
  }

  /** The users, except oneself, whose attestation is missing or wrong. */
  unverifiedUsers(users: User[]): Promise<HolderToCompare[]> {
    return this.unverified(users.filter((user) => user.public_key !== null));
  }

  /**
   * The holders of a snapshot still to compare; `compared` has the
   * {@link comparedKey} of those the principal has confirmed.
   */
  async missingComparisons(
    holders: KeyHolder[],
    compared: ReadonlySet<string>,
  ): Promise<HolderToCompare[]> {
    const unverified = await this.unverified(
      holders.map(({ user_id, ...holder }) => ({ id: user_id, ...holder })),
    );
    return unverified.filter((holder) => !compared.has(comparedKey(holder)));
  }

  /** Wraps `key` for every holder. Only after the comparisons. */
  wrapFor(holders: KeyHolder[], key: Bytes): Promise<{ user_id: string; wrapped_key: string }[]> {
    return mapInBatches(holders, async (holder) => ({
      user_id: holder.user_id,
      wrapped_key: await wrapKeyBase64(key, this.publicKeyFor(holder)),
    }));
  }

  /** For oneself, the key computed from the private one: never the server's word. */
  publicKeyFor(holder: KeyHolder): Bytes {
    return this.isSelf(holder.user_id)
      ? publicKeyFromPrivate(this.keyring.privateKey())
      : fromBase64Url(holder.public_key);
  }

  private async unverified(holders: HolderToCompare[]): Promise<HolderToCompare[]> {
    const checks = await Promise.all(
      holders.map(async (holder) => {
        if (this.isSelf(holder.id)) return true;
        return (await this.recipients.check(holder)) === 'verified';
      }),
    );
    return holders.filter((_, i) => !checks[i]);
  }

  private isSelf(userId: string): boolean {
    return this.session.session()?.user.id === userId;
  }
}

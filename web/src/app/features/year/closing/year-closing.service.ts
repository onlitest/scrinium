import { inject, Injectable } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import {
  apiErrorCode,
  ClosingAction,
  ClosingSnapshotInitiative,
  CloseYearRequest,
  GrantsApi,
  InitiativeRenewal,
  InitiativesApi,
  KeyHolder,
  SchoolYear,
  TargetYear,
  User,
  UsersApi,
  YearClosed,
  YearClosingApi,
} from '../../../core/api';
import { HolderToCompare, KeyHoldersService } from '../../../core/access/key-holders.service';
import { NewKeysService } from '../../../core/access/new-keys.service';
import { mapInBatches } from '../../../core/batches';
import {
  Bytes,
  extendCredential,
  fromBase64Url,
  generateDataKey,
  keyIdOf,
  replaceCredential,
  toBase64Url,
  wrapKeyBase64,
} from '../../../core/crypto';
import { KeyringService } from '../../../core/session/keyring.service';
import { StepUpService } from '../../../core/session/step-up.service';

/** What the principal decided for an initiative that expires after the year. */
export interface ClosingDecision {
  initiativeId: string;
  action: ClosingAction;
  reason: string;
}

/** Someone who loses the grant with a renewal: they do not have the new year's key. */
export interface SkippedHolder {
  id: string;
  first_name: string;
  last_name: string;
}

/** Who would receive the new key of an initiative, and who would not. */
export interface RenewalRecipients {
  toCompare: HolderToCompare[];
  skipped: SkippedHolder[];
}

/** What the principal has seen before confirming. */
export interface ClosingReview {
  /** `comparedKey` of the confirmed fingerprints. */
  compared: ReadonlySet<string>;
  /** Ids of the users shown as losing the grant. */
  skipped: ReadonlySet<string>;
}

/** `review`: nothing was changed, the principal has to see these people first. */
export type ClosingOutcome =
  { status: 'done'; result: YearClosed } | ({ status: 'review' } & RenewalRecipients);

/** Keys of an initiative to renew. */
interface RenewalKeys {
  action: ClosingAction;
  oldKey: Bytes;
  newKey: Bytes;
}

/**
 * Closing of a school year (US-35, spec fetta-5 §3): downloads the ciphertexts
 * of the initiatives to renew, seals them in the browser with new keys, wraps
 * those keys for their holders and for the recovery sheet of the target year,
 * and sends everything with the decisions in one request.
 */
@Injectable()
export class YearClosingService {
  private readonly api = inject(YearClosingApi);
  private readonly initiativesApi = inject(InitiativesApi);
  private readonly usersApi = inject(UsersApi);
  private readonly grantsApi = inject(GrantsApi);
  private readonly holders = inject(KeyHoldersService);
  private readonly newKeys = inject(NewKeysService);
  private readonly keyring = inject(KeyringService);
  private readonly stepUp = inject(StepUpService);

  /**
   * The recipients of each renewal, as far as the lists of users and grants
   * tell: lets the page show them before the step-up. {@link close} checks
   * again on the snapshot.
   */
  async recipients(
    initiativeIds: string[],
    targetYearId: string,
  ): Promise<Map<string, RenewalRecipients>> {
    const users = new Map(
      (await firstValueFrom(this.usersApi.list())).map((user) => [user.id, user]),
    );
    const entries = await Promise.all(
      initiativeIds.map(async (id): Promise<[string, RenewalRecipients]> => {
        const grants = await firstValueFrom(this.grantsApi.list(id));
        const holders = grants
          // The dates of a principal's grant do not count (spec fetta-3 §4.4).
          .filter((grant) => grant.role === 'principal' || grant.state !== 'ended')
          .map((grant) => users.get(grant.user_id))
          .filter((user): user is User => user?.status === 'active' || user?.status === 'locked');
        const hasKey = (user: User): boolean => user.school_year_ids.includes(targetYearId);
        return [
          id,
          {
            toCompare: await this.holders.unverifiedUsers(holders.filter(hasKey)),
            skipped: holders.filter((user) => !hasKey(user)),
          },
        ];
      }),
    );
    return new Map(entries);
  }

  /** Reads the keys again if one of those needed was granted after the unlock. */
  async refreshKeys(initiativeIds: string[]): Promise<void> {
    if (initiativeIds.some((id) => !this.keyring.hasInitiativeKey(id))) {
      await this.keyring.refresh();
    }
  }

  /**
   * Closes the year, with step-up. Cannot be undone.
   *
   * @throws StepUpCancelled, the HTTP error, or a CryptoError if a credential
   *   does not open: in every case but a lost answer the year is still open.
   */
  async close(
    year: SchoolYear,
    decisions: ClosingDecision[],
    target: TargetYear | null,
    review: ClosingReview,
  ): Promise<ClosingOutcome> {
    const renewed = decisions.filter((decision) => decision.action !== 'close');
    if (renewed.length === 0) {
      return this.send(year, { label: year.label, decisions: decisions.map(toWire) }, new Map());
    }
    if (!target) throw new Error('No target year');
    await this.refreshKeys(renewed.map((decision) => decision.initiativeId));
    const keys = new Map<string, RenewalKeys>();
    try {
      for (const { initiativeId, action } of renewed) {
        keys.set(initiativeId, {
          action,
          // A copy: the keyring zeroes its own if it locks for inactivity halfway through.
          oldKey: this.keyring.initiativeKey(initiativeId).slice(),
          newKey: generateDataKey(),
        });
      }
      return await this.renewAndClose(year, decisions, target, keys, review);
    } finally {
      for (const { oldKey, newKey } of keys.values()) {
        oldKey.fill(0);
        newKey.fill(0);
      }
    }
  }

  private async renewAndClose(
    year: SchoolYear,
    decisions: ClosingDecision[],
    target: TargetYear,
    keys: Map<string, RenewalKeys>,
    review: ClosingReview,
  ): Promise<ClosingOutcome> {
    const snapshot = await this.stepUp.run(() =>
      firstValueFrom(this.api.snapshot(year.id, target.id, [...keys.keys()])),
    );
    const missing = await this.missingReview(snapshot.initiatives, review);
    if (missing.toCompare.length > 0 || missing.skipped.length > 0) {
      return { status: 'review', ...missing };
    }
    const attempt = async (): Promise<ClosingOutcome> => {
      const renewals = new Map<string, InitiativeRenewal>();
      for (const initiative of snapshot.initiatives) {
        renewals.set(
          initiative.id,
          await this.renewal(initiative, keys.get(initiative.id)!, target),
        );
      }
      const request: CloseYearRequest = {
        label: year.label,
        target_year_id: target.id,
        revision: snapshot.revision,
        decisions: decisions.map((decision) => ({
          ...toWire(decision),
          renewal: renewals.get(decision.initiativeId),
        })),
      };
      return this.send(year, request, keys);
    };
    try {
      return await attempt();
    } catch (error) {
      if (apiErrorCode(error) !== 'ai_id_collision') throw error;
      return attempt(); // Once more, with other pseudonyms.
    }
  }

  private async send(
    year: SchoolYear,
    request: CloseYearRequest,
    keys: Map<string, RenewalKeys>,
  ): Promise<ClosingOutcome> {
    const result = await this.newKeys.send(
      () => this.api.close(year.id, request),
      ({ renewed }) => ({
        initiativeKeys: Object.fromEntries(
          renewed.map(({ from_id, id }) => [id, keys.get(from_id)!.newKey]),
        ),
      }),
    );
    return { status: 'done', result };
  }

  private async missingReview(
    initiatives: ClosingSnapshotInitiative[],
    review: ClosingReview,
  ): Promise<RenewalRecipients> {
    const holders = new Map<string, KeyHolder>();
    const skipped = new Map<string, SkippedHolder>();
    for (const initiative of initiatives) {
      for (const holder of initiative.holders) holders.set(holder.user_id, holder);
      for (const { user_id, ...name } of initiative.skipped_holders) {
        if (!review.skipped.has(user_id)) skipped.set(user_id, { id: user_id, ...name });
      }
    }
    return {
      toCompare: await this.holders.missingComparisons([...holders.values()], review.compared),
      skipped: [...skipped.values()],
    };
  }

  private async renewal(
    initiative: ClosingSnapshotInitiative,
    { action, oldKey, newKey }: RenewalKeys,
    target: TargetYear,
  ): Promise<InitiativeRenewal> {
    const withPassword =
      action === 'replace' &&
      (await firstValueFrom(this.initiativesApi.get(initiative.id))).requires_initial_password;
    const credentials = await mapInBatches(initiative.credentials, async (c) => {
      const renewed =
        action === 'replace'
          ? await replaceCredential(c.id, newKey, withPassword)
          : await extendCredential(
              {
                id: c.id,
                aiIdEnc: fromBase64Url(c.ai_id_enc),
                initialPasswordEnc: c.initial_password_enc
                  ? fromBase64Url(c.initial_password_enc)
                  : null,
              },
              oldKey,
              newKey,
            );
      return {
        source_id: renewed.sourceId,
        ai_id_enc: toBase64Url(renewed.aiIdEnc),
        ai_id_index: toBase64Url(renewed.aiIdIndex),
        initial_password_enc: renewed.initialPasswordEnc && toBase64Url(renewed.initialPasswordEnc),
      };
    });
    return {
      key_id: toBase64Url(await keyIdOf(newKey)),
      wrapped_key_recovery: await wrapKeyBase64(newKey, fromBase64Url(target.recovery_public_key)),
      holders: await this.holders.wrapFor(initiative.holders, newKey),
      credentials,
    };
  }
}

function toWire(decision: ClosingDecision): CloseYearRequest['decisions'][number] {
  return {
    initiative_id: decision.initiativeId,
    action: decision.action,
    reason: decision.reason.trim(),
  };
}

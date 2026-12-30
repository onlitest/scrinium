import { DOCUMENT } from '@angular/common';
import { inject, Injectable, OnDestroy, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { MeApi, MyKeys } from '../api';
import {
  Bytes,
  decryptPrivateKey,
  derivePasswordSecrets,
  fromBase64Url,
  unwrapKey,
} from '../crypto';

/** Inactivity after which the keys are wiped automatically (15 minutes). */
export const KEYRING_IDLE_TIMEOUT_MS = 15 * 60 * 1000;

/** DOM events on `document` that count as user activity. */
const ACTIVITY_EVENTS = ['keydown', 'pointerdown'] as const;

/** Decrypted key material held while the keyring is unlocked. */
interface UnlockedKeys extends SharedKeys {
  privateKey: Bytes;
}

/** Keys wrapped for the user, which others can deliver or revoke at any time. */
interface SharedKeys {
  registryKey: Bytes | null;
  yearKeys: Map<string, Bytes>;
  initiativeKeys: Map<string, Bytes>;
}

/**
 * Holds the user's unlocked keys (private key, registry key, year keys,
 * initiative keys) in
 * memory only: never in localStorage, sessionStorage or IndexedDB.
 *
 * The keys are wiped (buffers zeroed, then dropped) by {@link lock}, which
 * runs automatically after {@link KEYRING_IDLE_TIMEOUT_MS} without keyboard
 * or pointer activity, and must also be called on logout.
 *
 * The getters return the internal buffers, not copies: callers must not
 * modify or retain them beyond the operation at hand.
 */
@Injectable({ providedIn: 'root' })
export class KeyringService implements OnDestroy {
  private readonly meApi = inject(MeApi);
  private readonly document = inject(DOCUMENT);

  private readonly unlockedState = signal(false);
  /** True while keys are available. */
  readonly unlocked = this.unlockedState.asReadonly();

  private readonly lockedByInactivityState = signal(false);
  /**
   * True from the automatic lock to the next unlock or explicit {@link lock}:
   * the page is still open, and `UnlockDialogComponent` asks the password on
   * top of it.
   */
  readonly lockedByInactivity = this.lockedByInactivityState.asReadonly();

  private keys: UnlockedKeys | null = null;
  private idleTimer: ReturnType<typeof setTimeout> | null = null;
  /** Incremented by lock(): an unlock that started earlier is discarded. */
  private generation = 0;
  private readonly onActivity = (): void => this.restartIdleTimer();

  /**
   * Unlocks with the password: fetches `GET /api/v1/me/keys`, derives the
   * unlock key with the returned Argon2id parameters, decrypts the private
   * key and unwraps the registry, year and initiative keys.
   *
   * @throws CryptoError('key_mismatch') for a wrong password; the keyring
   *   stays locked on any error.
   */
  async unlock(password: string): Promise<void> {
    await this.unlockFrom(async (material) => {
      const { authSecret, unlockKey } = await derivePasswordSecrets(password, material.argon2);
      authSecret.fill(0);
      return unlockKey;
    }, true);
  }

  /**
   * Unlocks with an unlock key derived earlier (right after login), so the
   * user does not type the password twice. The caller keeps ownership of
   * `secrets.unlockKey` and should wipe it when done.
   *
   * @throws CryptoError('key_mismatch') for a wrong unlock key.
   */
  async unlockWith(secrets: { unlockKey: Bytes }): Promise<void> {
    await this.unlockFrom(async () => secrets.unlockKey, false);
  }

  /**
   * Adds keys that this client has just created (e.g. the year key and the
   * registry key generated when a school year is opened), so they can be
   * used without fetching and unwrapping them again. The keyring takes
   * ownership of the buffers: they are wiped by {@link lock}.
   *
   * @throws Error if locked.
   */
  addKeys(added: {
    registryKey?: Bytes;
    yearKeys?: Record<string, Bytes>;
    initiativeKeys?: Record<string, Bytes>;
  }): void {
    const keys = this.requireKeys();
    if (added.registryKey) {
      keys.registryKey?.fill(0);
      keys.registryKey = added.registryKey;
    }
    for (const [yearId, key] of Object.entries(added.yearKeys ?? {})) {
      keys.yearKeys.get(yearId)?.fill(0);
      keys.yearKeys.set(yearId, key);
    }
    for (const [initiativeId, key] of Object.entries(added.initiativeKeys ?? {})) {
      keys.initiativeKeys.get(initiativeId)?.fill(0);
      keys.initiativeKeys.set(initiativeId, key);
    }
  }

  /**
   * Fetches `GET /api/v1/me/keys` again and unwraps it with the private key
   * already in memory, replacing the registry, year and initiative keys: picks
   * up what a principal has delivered since the unlock. On error the previous
   * keys stay.
   *
   * @throws Error if locked, or if {@link lock} runs in the meantime.
   */
  async refresh(): Promise<void> {
    const generation = this.generation;
    // A copy: lock() zeroes the original, possibly halfway through.
    const privateKey = this.requireKeys().privateKey.slice();
    let shared: SharedKeys;
    try {
      shared = await unwrapSharedKeys(await firstValueFrom(this.meApi.keys()), privateKey);
    } finally {
      privateKey.fill(0);
    }
    if (generation !== this.generation) {
      wipeShared(shared);
      this.requireKeys();
      return; // Unlocked again meanwhile: those keys are at least as recent.
    }
    const keys = this.requireKeys();
    const previous: SharedKeys = { ...keys };
    Object.assign(keys, shared);
    wipeShared(previous);
  }

  /** Zeroes and drops every key, stops the inactivity timer. Idempotent. */
  lock(): void {
    this.generation++;
    this.stopIdleTracking();
    if (this.keys) wipe(this.keys);
    this.keys = null;
    this.unlockedState.set(false);
    this.lockedByInactivityState.set(false);
  }

  /** True if the registry key is available; false if locked. */
  hasRegistryKey(): boolean {
    return !!this.keys?.registryKey;
  }

  /** True if the key of the school year is available; false if locked. */
  hasYearKey(schoolYearId: string): boolean {
    return !!this.keys?.yearKeys.has(schoolYearId);
  }

  /** True if the key of the initiative is available; false if locked. */
  hasInitiativeKey(initiativeId: string): boolean {
    return !!this.keys?.initiativeKeys.has(initiativeId);
  }

  /**
   * The registry key (encrypts student profiles).
   *
   * @throws Error if locked or if the school has no registry key yet.
   */
  registryKey(): Bytes {
    const key = this.requireKeys().registryKey;
    if (!key) throw new Error('No registry key available');
    return key;
  }

  /**
   * The key of a school year.
   *
   * @throws Error if locked or if the user has no key for that year.
   */
  yearKey(schoolYearId: string): Bytes {
    const key = this.requireKeys().yearKeys.get(schoolYearId);
    if (!key) throw new Error('No key available for this school year');
    return key;
  }

  /**
   * The key of an AI initiative (seals pseudonyms and initial passwords).
   *
   * @throws Error if locked or if the user has no key for that initiative.
   */
  initiativeKey(initiativeId: string): Bytes {
    const key = this.requireKeys().initiativeKeys.get(initiativeId);
    if (!key) throw new Error('No key available for this initiative');
    return key;
  }

  /**
   * The user's P-256 private key (32-byte scalar).
   *
   * @throws Error if locked.
   */
  privateKey(): Bytes {
    return this.requireKeys().privateKey;
  }

  /** Wipes the keys when the injector is destroyed. */
  ngOnDestroy(): void {
    this.lock();
  }

  /**
   * Shared unlock flow: fetch the key material, obtain the unlock key, decrypt
   * everything, then publish the keys unless lock() ran in the meantime.
   */
  private async unlockFrom(
    getUnlockKey: (material: MyKeys) => Promise<Bytes>,
    ownsUnlockKey: boolean,
  ): Promise<void> {
    const generation = ++this.generation;
    const material = await firstValueFrom(this.meApi.keys());
    const unlockKey = await getUnlockKey(material);
    let keys: UnlockedKeys;
    try {
      keys = await decryptKeyMaterial(material, unlockKey);
    } finally {
      if (ownsUnlockKey) unlockKey.fill(0);
    }
    if (generation !== this.generation) {
      wipe(keys);
      return;
    }
    if (this.keys) wipe(this.keys);
    this.keys = keys;
    this.unlockedState.set(true);
    this.lockedByInactivityState.set(false);
    this.startIdleTracking();
  }

  private requireKeys(): UnlockedKeys {
    if (!this.keys) throw new Error('Keyring is locked');
    return this.keys;
  }

  private startIdleTracking(): void {
    this.stopIdleTracking();
    for (const type of ACTIVITY_EVENTS) {
      this.document.addEventListener(type, this.onActivity, { capture: true, passive: true });
    }
    this.restartIdleTimer();
  }

  private stopIdleTracking(): void {
    for (const type of ACTIVITY_EVENTS) {
      this.document.removeEventListener(type, this.onActivity, { capture: true });
    }
    if (this.idleTimer !== null) clearTimeout(this.idleTimer);
    this.idleTimer = null;
  }

  private restartIdleTimer(): void {
    if (this.idleTimer !== null) clearTimeout(this.idleTimer);
    this.idleTimer = setTimeout(() => {
      this.lock();
      this.lockedByInactivityState.set(true);
    }, KEYRING_IDLE_TIMEOUT_MS);
  }
}

/**
 * Decrypts the private key with the unlock key and unwraps the registry,
 * year and initiative keys with it. On failure, whatever was already decrypted is zeroed.
 */
async function decryptKeyMaterial(material: MyKeys, unlockKey: Bytes): Promise<UnlockedKeys> {
  const privateKey = await decryptPrivateKey(
    fromBase64Url(material.encrypted_private_key),
    unlockKey,
  );
  try {
    return { privateKey, ...(await unwrapSharedKeys(material, privateKey)) };
  } catch (error) {
    privateKey.fill(0);
    throw error;
  }
}

/** Unwraps the registry, year and initiative keys; on failure zeroes those already unwrapped. */
async function unwrapSharedKeys(material: MyKeys, privateKey: Bytes): Promise<SharedKeys> {
  const keys: SharedKeys = { registryKey: null, yearKeys: new Map(), initiativeKeys: new Map() };
  try {
    if (material.registry_key !== null) {
      keys.registryKey = await unwrapKey(fromBase64Url(material.registry_key), privateKey);
    }
    for (const year of material.school_years) {
      keys.yearKeys.set(
        year.school_year_id,
        await unwrapKey(fromBase64Url(year.wrapped_year_key), privateKey),
      );
    }
    for (const grant of material.initiatives ?? []) {
      keys.initiativeKeys.set(
        grant.initiative_id,
        await unwrapKey(fromBase64Url(grant.wrapped_key), privateKey),
      );
    }
    return keys;
  } catch (error) {
    wipeShared(keys);
    throw error;
  }
}

/** Zeroes every buffer of the key set. */
function wipe(keys: UnlockedKeys): void {
  keys.privateKey.fill(0);
  wipeShared(keys);
}

function wipeShared(keys: SharedKeys): void {
  keys.registryKey?.fill(0);
  for (const key of keys.yearKeys.values()) key.fill(0);
  keys.yearKeys.clear();
  for (const key of keys.initiativeKeys.values()) key.fill(0);
  keys.initiativeKeys.clear();
}

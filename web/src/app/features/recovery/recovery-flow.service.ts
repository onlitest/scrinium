import { computed, inject, Injectable, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import {
  ActivationCompleteRequest,
  ActivationTotp,
  RecoveryAnswer,
  RecoveryApi,
  RecoveryChallenge,
  RecoveryMaterial,
  RecoveryMode,
  RecoveryPrincipal,
} from '../../core/api';
import {
  Bytes,
  CryptoError,
  fromBase64Url,
  KeyPair,
  publicKeyFromPrivate,
  toBase64Url,
  unwrapKey,
  wordsToBytes,
  wrapKeyBase64,
} from '../../core/crypto';
import { AccountActivationService } from '../setup/account-activation.service';

/** What the user is doing and on whose account. */
export interface RecoveryChoice {
  mode: RecoveryMode;
  principal: RecoveryPrincipal;
}

/** The words are a key already given: the recovery needs the sheet of another year. */
export class SheetAlreadyAddedError extends Error {
  constructor() {
    super('Recovery sheet already added');
    this.name = 'SheetAlreadyAddedError';
  }
}

/** A recovery whose sheets have been proved to the server. */
interface ProvedRecovery {
  id: string;
  material: RecoveryMaterial;
  /** Recovery private key by school year. */
  privateKeys: Map<string, Bytes>;
}

/**
 * Access recovery with the recovery sheet (`/recupero`, US-34, spec fetta-4
 * §5). The recovery private keys stay in memory here: the server only gets
 * their public keys, the answers to its challenges and the data keys wrapped
 * again for the new key pair of the user. Provided by the page and wiped with it.
 */
@Injectable()
export class RecoveryFlowService extends AccountActivationService {
  private readonly api = inject(RecoveryApi);

  /** One key pair per sheet given. */
  private sheets: KeyPair[] = [];
  private readonly proved = signal<ProvedRecovery | null>(null);

  /** The principals and years opened by the sheets, or null before the first one. */
  readonly material = computed(() => this.proved()?.material ?? null);
  readonly choice = signal<RecoveryChoice | null>(null);

  override readonly accountErrors: Record<string, string> = {
    not_found: 'Il recupero è scaduto: ricarica la pagina e ricomincia dal foglio.',
    recovery_failed: 'Il recupero non è più valido: ricarica la pagina e ricomincia dal foglio.',
  };
  override readonly activationErrors: Record<string, string> = {
    ...this.accountErrors,
    invalid_request: 'Alcuni dati non sono validi: torna indietro e controllali.',
    stale_snapshot:
      'Le iniziative sono cambiate nel frattempo: ricarica la pagina e ricomincia dal foglio.',
  };

  /** Only a new principal types a name and a username. */
  override get nameEditable(): boolean {
    return this.choice()?.mode === 'takeover';
  }

  override get usernameEditable(): boolean {
    return this.nameEditable;
  }

  /**
   * Adds the sheet with these 24 words and proves all the sheets given so far.
   * On error the ones accepted before stay valid.
   *
   * @throws SheetAlreadyAddedError, CryptoError or the HTTP error
   *   (`404 unknown_recovery_key`, `403 recovery_failed`).
   */
  async addSheet(words: string[]): Promise<void> {
    const privateKey = wordsToBytes(words);
    try {
      const publicKey = publicKeyFromPrivate(privateKey);
      const encoded = toBase64Url(publicKey);
      if (this.sheets.some((sheet) => toBase64Url(sheet.publicKey) === encoded)) {
        throw new SheetAlreadyAddedError();
      }
      const sheets = [...this.sheets, { privateKey, publicKey }];
      this.proved.set(await this.prove(sheets));
      this.sheets = sheets;
    } catch (error) {
      privateKey.fill(0);
      throw error;
    }
  }

  /** Sets what to do; a different choice empties the account step. */
  choose(mode: RecoveryMode, principal: RecoveryPrincipal): void {
    const previous = this.choice();
    if (previous?.mode === mode && previous.principal.id === principal.id) return;
    this.choice.set({ mode, principal });
    this.account.set(
      mode === 'reset'
        ? {
            lastName: principal.last_name,
            firstName: principal.first_name,
            username: principal.username,
          }
        : { lastName: '', firstName: '', username: '' },
    );
  }

  override register(password: string): Promise<void> {
    return this.enrol(password, this.requireProved().material.argon2);
  }

  protected override createTotp(username: string): Promise<ActivationTotp> {
    return firstValueFrom(this.api.createTotp(this.requireProved().id, username));
  }

  /** Wraps every recovered key for the new public key and completes the recovery. */
  protected override async complete(
    { username, ...credentials }: ActivationCompleteRequest,
    publicKey: Bytes,
  ): Promise<void> {
    const choice = this.choice();
    if (!choice) throw new Error('Nothing chosen');
    const { id, material, privateKeys } = this.requireProved();
    const account = this.account();
    const years = material.school_years.map((year) => {
      const privateKey = privateKeys.get(year.id);
      if (!privateKey) throw new Error('No recovery key for a school year');
      return { ...year, rewrap: (key: string) => rewrap(key, privateKey, publicKey) };
    });
    if (years.length === 0) throw new Error('No school year recovered');
    await firstValueFrom(
      this.api.complete(id, {
        ...credentials,
        mode: choice.mode,
        user_id: choice.principal.id,
        ...(choice.mode === 'takeover'
          ? {
              first_name: account.firstName.trim(),
              last_name: account.lastName.trim(),
              username,
            }
          : {}),
        // The registry key is the same on every sheet.
        wrapped_registry_key: await years[0].rewrap(years[0].wrapped_registry_key),
        school_years: await Promise.all(
          years.map(async (year) => ({
            id: year.id,
            wrapped_year_key: await year.rewrap(year.wrapped_year_key),
          })),
        ),
        initiatives: await Promise.all(
          years.flatMap((year) =>
            year.initiatives.map(async (initiative) => ({
              id: initiative.id,
              wrapped_key: await year.rewrap(initiative.wrapped_key),
            })),
          ),
        ),
      }),
    );
    this.wipeSheets();
  }

  override ngOnDestroy(): void {
    super.ngOnDestroy();
    this.wipeSheets();
  }

  /** A recovery is used once: every new sheet starts another one with all of them. */
  private async prove(sheets: KeyPair[]): Promise<ProvedRecovery> {
    const { recovery_id, challenges } = await firstValueFrom(
      this.api.start(sheets.map((sheet) => toBase64Url(sheet.publicKey))),
    );
    const privateKeys = new Map<string, Bytes>();
    const answers: RecoveryAnswer[] = [];
    for (const challenge of challenges) {
      const { privateKey, answer } = await answerChallenge(challenge, sheets);
      privateKeys.set(challenge.school_year_id, privateKey);
      answers.push({ school_year_id: challenge.school_year_id, answer });
    }
    const material = await firstValueFrom(this.api.prove(recovery_id, answers));
    return { id: recovery_id, material, privateKeys };
  }

  private requireProved(): ProvedRecovery {
    const proved = this.proved();
    if (!proved) throw new Error('No recovery sheet given');
    return proved;
  }

  private wipeSheets(): void {
    for (const sheet of this.sheets) sheet.privateKey.fill(0);
    this.sheets = [];
    this.proved.set(null);
  }
}

/** Decrypts a challenge: the server does not say which sheet it is for, so tries them all. */
async function answerChallenge(
  { challenge }: RecoveryChallenge,
  sheets: KeyPair[],
): Promise<{ privateKey: Bytes; answer: string }> {
  const wrapped = fromBase64Url(challenge);
  for (const { privateKey } of sheets) {
    try {
      const answer = await unwrapKey(wrapped, privateKey);
      const encoded = toBase64Url(answer);
      answer.fill(0);
      return { privateKey, answer: encoded };
    } catch (error) {
      if (!(error instanceof CryptoError) || error.code !== 'auth_failed') throw error;
    }
  }
  throw new CryptoError('auth_failed', 'no recovery key opens the challenge');
}

/** A data key wrapped for the recovery sheet, wrapped again for the user. */
async function rewrap(wrapped: string, privateKey: Bytes, publicKey: Bytes): Promise<string> {
  const key = await unwrapKey(fromBase64Url(wrapped), privateKey);
  try {
    return await wrapKeyBase64(key, publicKey);
  } finally {
    key.fill(0);
  }
}

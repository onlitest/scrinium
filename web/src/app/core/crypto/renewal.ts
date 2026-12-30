/**
 * Credentials of an initiative renewed in the next school year (US-35, spec
 * fetta-5 §7). The new initiative has its own key.
 */
import { newCredential } from './credential';
import { Bytes } from './encoding';
import { CredentialRecord, rotateCredential } from './rotation';

/** A credential of the renewed initiative, with the id of the one it comes from. */
export interface RenewedCredential {
  sourceId: string;
  aiIdEnc: Bytes;
  aiIdIndex: Bytes;
  initialPasswordEnc: Bytes | null;
}

/**
 * Same pseudonym and password, sealed with `newKey`.
 *
 * @throws CryptoError if the record does not open with `oldKey`: the caller
 *   must then stop and send nothing.
 */
export async function extendCredential(
  c: CredentialRecord,
  oldKey: Bytes,
  newKey: Bytes,
): Promise<RenewedCredential> {
  const { id, ...sealed } = await rotateCredential(c, oldKey, newKey);
  return { sourceId: id, ...sealed };
}

/** New random pseudonym and, if `withPassword`, a new initial password. */
export async function replaceCredential(
  sourceId: string,
  newKey: Bytes,
  withPassword: boolean,
): Promise<RenewedCredential> {
  return { sourceId, ...(await newCredential(newKey, withPassword)) };
}

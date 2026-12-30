import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';
import { Base64Url, Role, Uuid } from './api-types';
import { BackupFile } from './backups.api';

/** A revoked user who had a key: the reason to rotate it. */
export interface RevokedHolder {
  first_name: string;
  last_name: string;
  /** RFC 3339. */
  revoked_at: string;
}

/** Keys that can be rotated (`KeyList` schema). */
export interface KeyList {
  registry: { suggested_by: RevokedHolder[] };
  /** Initiatives not closed of the open years; `held` if the caller has the key. */
  initiatives: { id: Uuid; name: string; held: boolean; suggested_by: RevokedHolder[] }[];
}

/** A user who holds the key being rotated. */
export interface KeyHolder {
  user_id: Uuid;
  first_name: string;
  last_name: string;
  role: Role;
  public_key: Base64Url;
  key_attestation: Base64Url | null;
}

/** Everything encrypted or wrapped with the registry key. */
export interface RegistrySnapshot {
  /** Fingerprint of the content, checked again by the rotation. */
  revision: string;
  students: { id: Uuid; encrypted_profile: Base64Url }[];
  holders: KeyHolder[];
  school_years: { id: Uuid; label: string; recovery_public_key: Base64Url }[];
}

/** Body of `POST /api/v1/keys/registry/rotate`. */
export interface RegistryRotation {
  revision: string;
  students: { id: Uuid; encrypted_profile: Base64Url; lookup_hmac: Base64Url | null }[];
  holders: { user_id: Uuid; wrapped_key: Base64Url; key_attestation: Base64Url }[];
  school_years: { id: Uuid; wrapped_registry_key: Base64Url }[];
}

/** Everything encrypted or wrapped with the key of an initiative. */
export interface InitiativeSnapshot {
  revision: string;
  key_id: Base64Url;
  credentials: { id: Uuid; ai_id_enc: Base64Url; initial_password_enc: Base64Url | null }[];
  holders: KeyHolder[];
  recovery_public_key: Base64Url;
}

/** Body of `POST /api/v1/keys/initiatives/{id}/rotate`. */
export interface InitiativeRotation {
  revision: string;
  /** Id of the new key. */
  key_id: Base64Url;
  credentials: {
    id: Uuid;
    ai_id_enc: Base64Url;
    ai_id_index: Base64Url;
    initial_password_enc: Base64Url | null;
  }[];
  holders: { user_id: Uuid; wrapped_key: Base64Url }[];
  wrapped_key_recovery: Base64Url;
}

/** Outcome of a rotation; `backup` is null if the second backup failed. */
export interface RotationResult {
  records: number;
  backup: BackupFile | null;
}

const BASE = '/api/v1/keys';

/**
 * Typed client for the key rotation (US-11). Principal only; every route but
 * the list needs a step-up. The rotations also answer the errors of
 * `BackupsApi.create`, and close the other sessions of the school.
 */
@Injectable({ providedIn: 'root' })
export class KeysApi {
  private readonly http = inject(HttpClient);

  list(): Observable<KeyList> {
    return this.http.get<KeyList>(BASE);
  }

  /** `409 key_not_held`. */
  registrySnapshot(): Observable<RegistrySnapshot> {
    return this.http.post<RegistrySnapshot>(`${BASE}/registry/snapshot`, {});
  }

  /** `409 stale_snapshot`, `409 key_not_held`. */
  rotateRegistry(rotation: RegistryRotation): Observable<RotationResult> {
    return this.http.post<RotationResult>(`${BASE}/registry/rotate`, rotation);
  }

  /** `409 key_not_held`, `409 initiative_not_active`. */
  initiativeSnapshot(initiativeId: Uuid): Observable<InitiativeSnapshot> {
    return this.http.post<InitiativeSnapshot>(`${this.initiative(initiativeId)}/snapshot`, {});
  }

  /** `409 stale_snapshot`, `409 key_not_held`, `409 initiative_not_active`. */
  rotateInitiative(initiativeId: Uuid, rotation: InitiativeRotation): Observable<RotationResult> {
    return this.http.post<RotationResult>(`${this.initiative(initiativeId)}/rotate`, rotation);
  }

  private initiative(id: Uuid): string {
    return `${BASE}/initiatives/${encodeURIComponent(id)}`;
  }
}

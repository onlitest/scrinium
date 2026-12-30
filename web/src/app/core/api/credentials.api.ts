import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { Base64Url, Uuid } from './api-types';

/** Lifecycle state of a credential. */
export type CredentialStatus = 'active' | 'suspended' | 'revoked' | 'expired';

/** A credential as listed: never the pseudonym or the password. */
export interface CredentialSummary {
  id: Uuid;
  student_id: Uuid;
  status: CredentialStatus;
  created_at: number;
  revoked_at: number | null;
  revocation_reason: string | null;
  printed: boolean;
}

/** A new credential, encrypted in the browser with the initiative key. */
export interface NewCredential {
  /** Envelope of the 16 raw bytes of the pseudonym. */
  ai_id_enc: Base64Url;
  /** 32-byte blind index of the pseudonym. */
  ai_id_index: Base64Url;
  /** Envelope of the UTF-8 password; only if the initiative requires one. */
  initial_password_enc?: Base64Url;
}

/** Reasons accepted by the export (labels in `CONSULTATION_REASON_LABELS`). */
export type ExportReason = 'platform_provisioning' | 'security' | 'audit' | 'platform_withdrawal';

/**
 * Accounts of an export: every active one, only the new ones, or those to
 * suspend on the platform (`platform_withdrawal` only).
 */
export type ExportScope = 'all' | 'new' | 'withdraw' | 'withdraw_all';

/** A credential returned by export. */
export interface ExportRow {
  credential_id: Uuid;
  ai_id_enc: Base64Url;
  initial_password_enc: Base64Url | null;
}

/** A credential returned by print. */
export interface PrintRow extends ExportRow {
  student_id: Uuid;
}

const INITIATIVES = '/api/v1/initiatives';
const CREDENTIALS = '/api/v1/credentials';

/**
 * Typed client for the credentials of an initiative (US-20 – US-25). The
 * routes marked «step-up» answer `401 step_up_required` when the last
 * authentication is older than 15 minutes: call them through
 * `StepUpService.run`.
 */
@Injectable({ providedIn: 'root' })
export class CredentialsApi {
  private readonly http = inject(HttpClient);

  /** Credentials of an initiative, by creation time (not a consultation). */
  list(initiativeId: Uuid): Observable<CredentialSummary[]> {
    return this.http
      .get<{ items: CredentialSummary[] }>(`${this.initiative(initiativeId)}/credentials`)
      .pipe(map((r) => r.items));
  }

  /**
   * Generates credentials (all or nothing). Errors: `409 credential_exists`,
   * `409 ai_id_collision`, `409 initiative_not_active`, `400 invalid_request`.
   */
  generate(
    initiativeId: Uuid,
    credentials: (NewCredential & { student_id: Uuid })[],
  ): Observable<{ created: number }> {
    return this.http.post<{ created: number }>(`${this.initiative(initiativeId)}/credentials`, {
      credentials,
    });
  }

  /** Step-up. The credentials of a scope, recorded as a consultation; they then count as exported. */
  export(
    initiativeId: Uuid,
    scope: ExportScope,
    reason: ExportReason,
    note: string,
  ): Observable<{ consultation_id: Uuid | null; rows: ExportRow[] }> {
    return this.http.post<{ consultation_id: Uuid | null; rows: ExportRow[] }>(
      `${this.initiative(initiativeId)}/export`,
      note ? { scope, reason, note } : { scope, reason },
    );
  }

  /** Step-up. The given credentials in that order; `note` is required for a reprint. */
  print(
    initiativeId: Uuid,
    credentialIds: Uuid[],
    note: string,
  ): Observable<{ consultation_id: Uuid; rows: PrintRow[] }> {
    const body: { credential_ids: Uuid[]; note?: string } = { credential_ids: credentialIds };
    if (note) body.note = note;
    return this.http.post<{ consultation_id: Uuid; rows: PrintRow[] }>(
      `${this.initiative(initiativeId)}/print`,
      body,
    );
  }

  /** Step-up. Replaces the initial password envelope. */
  resetPassword(credentialId: Uuid, initialPasswordEnc: Base64Url): Observable<void> {
    return this.http.post<void>(`${this.credential(credentialId)}/password`, {
      initial_password_enc: initialPasswordEnc,
    });
  }

  /** Step-up. Revokes an active or suspended credential. */
  revoke(credentialId: Uuid, reason: string): Observable<void> {
    return this.http.post<void>(`${this.credential(credentialId)}/revoke`, { reason });
  }

  /** Step-up. Revokes the credential («replaced») and creates a new one for the same student. */
  replace(credentialId: Uuid, credential: NewCredential): Observable<{ id: Uuid }> {
    return this.http.post<{ id: Uuid }>(`${this.credential(credentialId)}/replace`, credential);
  }

  private initiative(id: Uuid): string {
    return `${INITIATIVES}/${encodeURIComponent(id)}`;
  }

  private credential(id: Uuid): string {
    return `${CREDENTIALS}/${encodeURIComponent(id)}`;
  }
}

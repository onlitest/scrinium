import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';
import { Base64Url, Uuid } from './api-types';
import { SchoolClass } from './classes.api';
import { CredentialStatus } from './credentials.api';

/** Reasons accepted by a lookup. */
export type LookupReason = 'teaching_support' | 'security' | 'audit';

/** Blind index of the typed pseudonym under the key of one initiative. */
export interface PseudonymLookup {
  initiative_id: Uuid;
  /** base64url of 32 bytes. */
  ai_id_index: Base64Url;
}

/** Body of `POST /api/v1/consultations` (`LookupRequest` schema). */
export type LookupRequest = { reason: LookupReason; note?: string } & (
  | { kind: 'pseudonym'; lookups: PseudonymLookup[] }
  | { kind: 'student'; initiative_id: Uuid; student_id: Uuid }
);

/** The credential found and its student, both still encrypted. */
export interface LookupResult {
  consultation_id: Uuid;
  initiative_id: Uuid;
  credential: { id: Uuid; status: CredentialStatus; ai_id_enc: Base64Url };
  student: { id: Uuid; encrypted_profile: Base64Url; classes: SchoolClass[] };
}

/** Typed client for lookups (US-26 – US-28). */
@Injectable({ providedIn: 'root' })
export class ConsultationsApi {
  private readonly http = inject(HttpClient);

  /**
   * Step-up: call `StepUpService.ensureFresh` first, because here an expired
   * step-up is recorded as a denied attempt. Errors: `404 not_found`,
   * `409 initiative_not_active`, `423 account_locked` (the sessions are closed).
   */
  lookup(request: LookupRequest): Observable<LookupResult> {
    return this.http.post<LookupResult>('/api/v1/consultations', request);
  }
}

import { HttpClient, HttpResponse } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { Base64Url, Role, Uuid } from './api-types';

export type ConsultationOperation = 'export' | 'print' | 'password' | 'read' | 'reidentify';
export type ConsultationOutcome = 'allowed' | 'denied' | 'not_found';

/** One page of a long list; `total` counts every page. */
export interface ListPage<T> {
  items: T[];
  total: number;
}

/** Days in Europe/Rome, both included (`YYYY-MM-DD`). */
interface Period {
  from?: string;
  to?: string;
}

/** Filters of the register of the consultations. */
export interface ConsultationFilter extends Period {
  school_year_id: Uuid;
  user_id?: Uuid;
  initiative_id?: Uuid;
  operation?: ConsultationOperation;
  outcome?: ConsultationOutcome;
}

/** Filters of the audit log. */
export interface AuditFilter extends Period {
  school_year_id?: Uuid;
  user_id?: Uuid;
  entity?: string;
}

/** A row of the register (`Consultation` schema): never pseudonyms. */
export interface Consultation {
  id: Uuid;
  /** RFC 3339. */
  occurred_at: string;
  user: { id: Uuid; first_name: string; last_name: string; role: Role };
  initiative: { id: Uuid; name: string } | null;
  operation: ConsultationOperation;
  reason: string | null;
  outcome: ConsultationOutcome;
  denial_cause: string | null;
  credential_count: number;
  /** Null for the rows written before devices were recorded. */
  device: string | null;
  has_note: boolean;
  /** Sealed with the audit key; null without a note or when the year is closed. */
  note_enc: Base64Url | null;
}

/** How the values of an audit row can be read. */
export type AuditContent = 'none' | 'clear' | 'sealed' | 'destroyed';

/** A row of the audit log (`AuditEntry` schema). */
export interface AuditEntry {
  seq: number;
  /** RFC 3339. */
  occurred_at: string;
  actor: { id: Uuid; first_name: string; last_name: string } | null;
  actor_role: string | null;
  entity: string;
  action: string;
  school_year_id: Uuid | null;
  content: AuditContent;
  before_data: Base64Url | null;
  after_data: Base64Url | null;
}

const YEARS = '/api/v1/school-years';
const CONSULTATIONS = '/api/v1/consultations';

/** Typed client for the registers (US-29). Principal only. */
@Injectable({ providedIn: 'root' })
export class RegisterApi {
  private readonly http = inject(HttpClient);

  /** Newest first; `page` from 1. */
  consultations(
    filter: ConsultationFilter,
    page: number,
    perPage: number,
  ): Observable<ListPage<Consultation>> {
    return this.http.get<ListPage<Consultation>>(CONSULTATIONS, {
      params: { ...filter, page, per_page: perPage },
    });
  }

  /** Step-up. Errors: `409 year_not_open`, `409 too_many_rows`. */
  exportConsultations(
    filter: ConsultationFilter,
    includeNotes: boolean,
  ): Observable<HttpResponse<ArrayBuffer>> {
    return this.http.post(
      `${CONSULTATIONS}/export`,
      { ...filter, include_notes: includeNotes },
      { responseType: 'arraybuffer', observe: 'response' },
    );
  }

  /** Newest first; `page` from 1. */
  audit(filter: AuditFilter, page: number, perPage: number): Observable<ListPage<AuditEntry>> {
    return this.http.get<ListPage<AuditEntry>>('/api/v1/audit', {
      params: { ...filter, page, per_page: perPage },
    });
  }

  /** Step-up. Audit key of an open year; `409 year_not_open`. */
  auditKey(schoolYearId: Uuid): Observable<Base64Url> {
    return this.http
      .get<{ key: Base64Url }>(`${YEARS}/${encodeURIComponent(schoolYearId)}/audit-key`)
      .pipe(map((r) => r.key));
  }
}

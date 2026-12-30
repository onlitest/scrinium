import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { Uuid } from './api-types';
import { ListPage } from './register.api';

export type IntegrityStatus = 'ok' | 'broken';

/** Outcome of a verification (`AuditVerification` schema). */
export interface AuditVerification {
  status: IntegrityStatus;
  rows_checked: number;
  /** First broken row of the chain. */
  first_broken_seq: number | null;
  consultations: { rows_checked: number; mismatches: number };
  anchors: {
    checked: number;
    first_broken_seq: number | null;
    /** With a Bitcoin attestation. */
    confirmed: number;
    /** Confirmed ones that match the header of their block. */
    verified: number;
    latest: { seq: number; block_height: number; block_time: string | null } | null;
  };
}

/** A signed report. */
export interface IntegrityReport {
  id: Uuid;
  /** RFC 3339. */
  occurred_at: string;
  actor_name: string;
  status: IntegrityStatus;
}

/** State of the daily anchoring. */
export interface Anchoring {
  /** The installation has a calendar. */
  available: boolean;
  enabled: boolean;
  queued: number;
  submitted: number;
  confirmed: number;
  /** RFC 3339; null if the last submission worked. */
  last_error_at: string | null;
}

/** A daily anchor of the audit log. */
export interface Anchor {
  id: Uuid;
  /** ISO date. */
  day: string;
  seq: number;
  /** Hexadecimal. */
  hash: string;
  status: 'queued' | 'submitted' | 'confirmed';
  /** RFC 3339. */
  submitted_at: string | null;
  block_height: number | null;
}

const BASE = '/api/v1/audit';

/** Typed client for the integrity of the registers (US-30, US-31). Principal only. */
@Injectable({ providedIn: 'root' })
export class IntegrityApi {
  private readonly http = inject(HttpClient);

  verify(): Observable<AuditVerification> {
    return this.http.post<AuditVerification>(`${BASE}/verify`, null);
  }

  /** Newest first. */
  reports(): Observable<IntegrityReport[]> {
    return this.http
      .get<{ items: IntegrityReport[] }>(`${BASE}/integrity-reports`)
      .pipe(map((r) => r.items));
  }

  /** Repeats the verification and stores its signed result. */
  createReport(): Observable<IntegrityReport> {
    return this.http.post<IntegrityReport>(`${BASE}/integrity-reports`, null);
  }

  /** URL of the PDF, for `DownloadService.saveAttachment`. */
  reportUrl(id: Uuid): string {
    return `${BASE}/integrity-reports/${encodeURIComponent(id)}/pdf`;
  }

  anchoring(): Observable<Anchoring> {
    return this.http.get<Anchoring>(`${BASE}/anchoring`);
  }

  /** `409 anchoring_unavailable`. */
  setAnchoring(enabled: boolean): Observable<Anchoring> {
    return this.http.put<Anchoring>(`${BASE}/anchoring`, { enabled });
  }

  /** Newest first; `page` from 1. */
  anchors(page: number, perPage: number): Observable<ListPage<Anchor>> {
    return this.http.get<ListPage<Anchor>>(`${BASE}/anchors`, {
      params: { page, per_page: perPage },
    });
  }

  /** URL of the proof, for `DownloadService.saveAttachment`. */
  proofUrl(id: Uuid): string {
    return `${BASE}/anchors/${encodeURIComponent(id)}/proof`;
  }
}

import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';
import { Base64Url, Uuid } from './api-types';

/** An uploaded backup, ready to be restored (`RestoreCandidate` schema). */
export interface RestoreCandidate {
  /** Valid for 30 minutes. */
  restore_id: string;
  /** RFC 3339. */
  created_at: string;
  school_code: string;
  school_name: string;
  /** The years whose epoch key is needed. */
  school_years: { id: Uuid; label: string }[];
}

/** The epoch key of a year, read from its recovery sheet. */
export interface EpochKeyEntry {
  school_year_id: Uuid;
  /** 32 bytes. */
  epoch_key: Base64Url;
}

const BASE = '/api/v1/restore';

/** Typed client for the restore on a new installation (US-33). No session. */
@Injectable({ providedIn: 'root' })
export class RestoreApi {
  private readonly http = inject(HttpClient);

  /** Errors: `409 already_configured`, `413`, `422 backup_invalid`, `422 backup_too_new`. */
  upload(file: Blob): Observable<RestoreCandidate> {
    return this.http.post<RestoreCandidate>(BASE, file, {
      headers: { 'Content-Type': 'application/octet-stream' },
    });
  }

  /**
   * Errors: `404 not_found` (expired), `409 already_configured`,
   * `422 epoch_key_mismatch` (with `fields`), `422 backup_invalid`.
   */
  restore(restoreId: string, epochKeys: EpochKeyEntry[]): Observable<void> {
    return this.http.post<void>(`${BASE}/${encodeURIComponent(restoreId)}`, {
      epoch_keys: epochKeys,
    });
  }
}

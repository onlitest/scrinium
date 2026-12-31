import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';

/** A version of Scrinium with what changed in it (`AppVersion` schema). */
export interface AppVersion {
  version: string;
  /** ISO date. */
  date: string;
  /** Groups of changes; a title may be empty. */
  changes: { title: string; items: string[] }[];
}

/** A message about the version in use. */
export interface UpdateNotice {
  id: string;
  severity: 'info' | 'warning' | 'critical';
  title: string;
  text: string;
}

/** What is known about newer versions (`Updates` schema). */
export interface Updates {
  /** The installation has an address to check. */
  available: boolean;
  enabled: boolean;
  /** Version in use. */
  current: string;
  /** RFC 3339: last successful check. */
  checked_at: string | null;
  /** RFC 3339; null after a successful check. */
  last_error_at: string | null;
  outdated: boolean;
  /** Newer than `current`, newest first. */
  versions: AppVersion[];
  /** The most severe first. */
  notices: UpdateNotice[];
}

const URL = '/api/v1/updates';

/** Typed client for the check of new versions (US-43). Principal only. */
@Injectable({ providedIn: 'root' })
export class UpdatesApi {
  private readonly http = inject(HttpClient);

  /** The result of the last check: it makes no request to the site. */
  get(): Observable<Updates> {
    return this.http.get<Updates>(URL);
  }

  /** `409 updates_unavailable`. */
  setEnabled(enabled: boolean): Observable<Updates> {
    return this.http.put<Updates>(URL, { enabled });
  }

  /** Checks now. `502 updates_unreachable`. */
  check(): Observable<Updates> {
    return this.http.post<Updates>(`${URL}/check`, null);
  }
}

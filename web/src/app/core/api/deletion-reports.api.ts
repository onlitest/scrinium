import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { Uuid } from './api-types';

/** A deletion report: never names of students or pseudonyms. */
export interface DeletionReport {
  id: Uuid;
  kind: 'year_closing' | 'student_cleanup';
  /** Null for a cleanup of the students. */
  school_year_label: string | null;
  /** RFC 3339. */
  occurred_at: string;
  actor_name: string;
  /** Credentials or students deleted. */
  records: number;
}

const BASE = '/api/v1/deletion-reports';

/** Typed client for the deletion reports (US-36, US-15). Principal only. */
@Injectable({ providedIn: 'root' })
export class DeletionReportsApi {
  private readonly http = inject(HttpClient);

  /** Newest first. */
  list(): Observable<DeletionReport[]> {
    return this.http.get<{ items: DeletionReport[] }>(BASE).pipe(map((r) => r.items));
  }

  /** URL of the PDF, for `DownloadService.saveAttachment`. */
  pdfUrl(id: Uuid): string {
    return `${BASE}/${encodeURIComponent(id)}/pdf`;
  }
}

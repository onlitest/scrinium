import { HttpClient, HttpResponse } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';

/** Documents of the annex (US-39, US-40; docs/specs/fetta-8.md §2). Principal only. */
@Injectable({ providedIn: 'root' })
export class ComplianceApi {
  private readonly http = inject(HttpClient);

  /** The dossier of an initiative, as a PDF. */
  createDossier(initiativeId: string): Observable<HttpResponse<ArrayBuffer>> {
    return this.pdf(`/api/v1/initiatives/${encodeURIComponent(initiativeId)}/dossier`);
  }

  /** The technical sheet of the school, as a PDF. */
  createTechnicalSheet(): Observable<HttpResponse<ArrayBuffer>> {
    return this.pdf('/api/v1/technical-sheet');
  }

  private pdf(url: string): Observable<HttpResponse<ArrayBuffer>> {
    return this.http.post(url, null, { responseType: 'arraybuffer', observe: 'response' });
  }
}

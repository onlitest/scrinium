import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';

export interface Health {
  status: string;
  version: string;
}

/** Interroga l'API locale. Le chiamate restano sempre sulla stessa origine (CSP connect-src 'self'). */
@Injectable({ providedIn: 'root' })
export class HealthService {
  private readonly http = inject(HttpClient);

  get(): Observable<Health> {
    return this.http.get<Health>('/api/v1/health');
  }
}

import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';

/** The school's technology partner (`TechnologyPartner` schema). */
export interface TechnologyPartner {
  name: string;
  /** Tax code or VAT number. */
  tax_code: string;
  address: string;
  representative: string;
  email: string;
}

export type ManagedBy = 'school' | 'partner';

/** Who installs and manages Scrinium; null until the principal says so. */
export interface SchoolManagement {
  managed_by: ManagedBy | null;
  partner: TechnologyPartner | null;
}

export interface SchoolManagementUpdate extends SchoolManagement {
  managed_by: ManagedBy;
}

const PATH = '/api/v1/school/management';

/** Typed client for who manages Scrinium (US-40; docs/specs/fetta-8.md §2.8). Principal only. */
@Injectable({ providedIn: 'root' })
export class SchoolManagementApi {
  private readonly http = inject(HttpClient);

  get(): Observable<SchoolManagement> {
    return this.http.get<SchoolManagement>(PATH);
  }

  update(management: SchoolManagementUpdate): Observable<SchoolManagement> {
    return this.http.put<SchoolManagement>(PATH, management);
  }
}

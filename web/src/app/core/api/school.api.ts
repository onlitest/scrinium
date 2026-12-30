import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';

/** Optional texts shared by every authorization report. */
export interface SchoolProfileUpdate {
  /** Name and contacts of the data protection officer (RPD/DPO). */
  dpo: string;
  /** How teachers and students are informed. */
  training_info: string;
}

/** School data used in the documents (`SchoolProfile` schema). */
export interface SchoolProfile extends SchoolProfileUpdate {
  code: string;
  name: string;
}

const PATH = '/api/v1/school';

/** Typed client for the school profile (US-17). Principal only. */
@Injectable({ providedIn: 'root' })
export class SchoolApi {
  private readonly http = inject(HttpClient);

  get(): Observable<SchoolProfile> {
    return this.http.get<SchoolProfile>(PATH);
  }

  update(profile: SchoolProfileUpdate): Observable<SchoolProfile> {
    return this.http.put<SchoolProfile>(PATH, profile);
  }
}

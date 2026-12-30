import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { Uuid } from './api-types';

/** Attributes of a class (`ClassInput` schema). */
export interface ClassInput {
  /** Year of study («anno di corso»), 1–5. */
  grade: number;
  /** 1–3 letters; the server trims and uppercases it. */
  section: string;
  /** Study track or building («indirizzo»); empty when absent. */
  track?: string;
}

/** A class of a school year (`Class` schema). */
export interface SchoolClass {
  id: Uuid;
  school_year_id: Uuid;
  grade: number;
  section: string;
  track: string;
  /** `grade` + `section`, e.g. `2C`. */
  name: string;
}

/** Typed client for the classes of a school year. */
@Injectable({ providedIn: 'root' })
export class ClassesApi {
  private readonly http = inject(HttpClient);

  /** Classes of the year, ordered by grade, section, track. */
  list(schoolYearId: Uuid): Observable<SchoolClass[]> {
    return this.http
      .get<{ items: SchoolClass[] }>(this.base(schoolYearId))
      .pipe(map((r) => r.items));
  }

  /** Creates a class; `409 class_exists` if the same class already exists. */
  create(schoolYearId: Uuid, input: ClassInput): Observable<SchoolClass> {
    return this.http.post<SchoolClass>(this.base(schoolYearId), input);
  }

  private base(schoolYearId: Uuid): string {
    return `/api/v1/school-years/${encodeURIComponent(schoolYearId)}/classes`;
  }
}

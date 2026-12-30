import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { Base64Url, Uuid } from './api-types';
import { BackupFile } from './backups.api';
import { ClassInput, SchoolClass } from './classes.api';
import { CredentialStatus } from './credentials.api';
import { InitiativeStatus } from './initiatives.api';
import { RegistryRotation } from './keys.api';

/** A student as stored by the server (`Student` schema): the profile is opaque. */
export interface StudentDto {
  id: Uuid;
  /** Profile sealed with the registry key (`Envelope`). */
  encrypted_profile: Base64Url;
  lookup_hmac: Base64Url | null;
  status: 'active' | 'not_enrolled';
  /** Enrollments in the requested school year. */
  classes: SchoolClass[];
}

/** An initiative in which a student has a credential: never the pseudonym. */
export interface StudentInitiative {
  initiative_id: Uuid;
  name: string;
  initiative_status: InitiativeStatus;
  /** Of the active credential, otherwise of the most recent one. */
  credential_status: CredentialStatus;
}

/** Body of create and update (`StudentInput` schema). */
export interface StudentInput {
  school_year_id: Uuid;
  encrypted_profile: Base64Url;
  /** Blind index of the register code or email, or null. */
  lookup_hmac: Base64Url | null;
  /** Classes of `school_year_id` only (at most 5). */
  class_ids: Uuid[];
}

/** Query of `GET /api/v1/students`. */
export interface StudentQuery {
  school_year_id: Uuid;
  grade?: number;
  section?: string;
  track?: string;
  class_id?: Uuid;
  /** Also return students without a class in the year. */
  include_unassigned?: boolean;
}

/** One student of an import: only ciphertext, blind index and class attributes. */
export interface ImportRow {
  /** Profile sealed with the registry key (`Envelope`). */
  encrypted_profile: Base64Url;
  /** Blind index of the register code or email, or null. */
  lookup_hmac: Base64Url | null;
  /** Class of the year to enroll the student in (created if missing), or null. */
  class: ClassInput | null;
}

/** Body of `POST /api/v1/students/import` (`ImportRequest` schema). */
export interface ImportRequest {
  school_year_id: Uuid;
  /** 1 to {@link MAX_IMPORT_ROWS} rows. */
  rows: ImportRow[];
}

/** Maximum number of rows of one import request (`ImportRequest.rows.maxItems`). */
export const MAX_IMPORT_ROWS = 5000;

/** Result of an import. */
export interface ImportResult {
  created: number;
  updated: number;
  classes_created: number;
}

/** Students who take part in no initiative in progress (`StudentCleanup` schema). */
export interface StudentCleanup {
  student_ids: Uuid[];
  /** How many of them are in a class of an open year. */
  enrolled: number;
  /** How many students would remain. */
  kept: number;
  /** Accounts to suspend on a platform that would go with the students (US-42). */
  to_withdraw: { initiative_id: Uuid; name: string; template_id: string; credentials: number }[];
}

/** Body of `POST /api/v1/students/cleanup`: `students` lists only those that remain. */
export interface StudentCleanupRequest extends RegistryRotation {
  delete_student_ids: Uuid[];
}

/** Outcome of a cleanup; `backup` is null if the second backup failed. */
export interface StudentCleanupResult {
  deleted: number;
  report_id: Uuid;
  backup: BackupFile | null;
}

const BASE = '/api/v1/students';

/** Typed client for students (US-12, US-13, US-14). */
@Injectable({ providedIn: 'root' })
export class StudentsApi {
  private readonly http = inject(HttpClient);

  /** Students of a school year, optionally filtered by class attributes. */
  list(query: StudentQuery): Observable<StudentDto[]> {
    let params = new HttpParams();
    for (const [key, value] of Object.entries(query)) {
      if (value !== undefined && value !== '') params = params.set(key, String(value));
    }
    return this.http.get<{ items: StudentDto[] }>(BASE, { params }).pipe(map((r) => r.items));
  }

  /** Initiatives of the year in which the student has a credential, by name. */
  initiatives(studentId: Uuid, schoolYearId: Uuid): Observable<StudentInitiative[]> {
    const params = new HttpParams().set('school_year_id', schoolYearId);
    return this.http
      .get<{ items: StudentInitiative[] }>(`${BASE}/${encodeURIComponent(studentId)}/initiatives`, {
        params,
      })
      .pipe(map((r) => r.items));
  }

  /** Adds one student; `409 student_exists` if the lookup HMAC is taken. */
  create(input: StudentInput): Observable<StudentDto> {
    return this.http.post<StudentDto>(BASE, input);
  }

  /** Replaces profile, lookup HMAC and the enrollments of `input.school_year_id`. */
  update(studentId: Uuid, input: StudentInput): Observable<StudentDto> {
    return this.http.put<StudentDto>(`${BASE}/${encodeURIComponent(studentId)}`, input);
  }

  /** Bulk import (all or nothing). */
  import(request: ImportRequest): Observable<ImportResult> {
    return this.http.post<ImportResult>(`${BASE}/import`, request);
  }

  /** Who a cleanup would delete (US-15). Principal only. */
  cleanupPreview(): Observable<StudentCleanup> {
    return this.http.get<StudentCleanup>(`${BASE}/cleanup`);
  }

  /**
   * Step-up. Deletes those students and rotates the registry key. Errors:
   * `409 nothing_to_clean`, and those of `KeysApi.rotateRegistry`.
   */
  cleanUp(request: StudentCleanupRequest): Observable<StudentCleanupResult> {
    return this.http.post<StudentCleanupResult>(`${BASE}/cleanup`, request);
  }
}

import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';

/** A backup file in the folder. */
export interface BackupFile {
  file_name: string;
  /** RFC 3339. */
  created_at: string;
  /** Bytes. */
  size: number;
}

/** Folder and outcome of the backups (`BackupStatus` schema). */
export interface BackupStatus {
  /** Absolute path on the computer that runs Scrinium. */
  folder: string | null;
  /** The folder is set by whoever runs the server and cannot be changed here. */
  folder_managed: boolean;
  folder_available: boolean;
  last_backup: BackupFile | null;
  /** Reset by the first successful backup. */
  last_error: { code: string; occurred_at: string } | null;
  /** No successful backup in the last 7 days. */
  reminder: boolean;
  backup_count: number;
}

/** A backup just written, with the number of old ones deleted. */
export interface BackupCreated extends BackupFile {
  deleted: number;
}

const BASE = '/api/v1/backups';

/** Typed client for the backups (US-32). Principal only. */
@Injectable({ providedIn: 'root' })
export class BackupsApi {
  private readonly http = inject(HttpClient);

  status(): Observable<BackupStatus> {
    return this.http.get<BackupStatus>(BASE);
  }

  /** Errors: `400 invalid_request` (`fields.folder`), `409 backup_folder_managed`. */
  setFolder(folder: string): Observable<BackupStatus> {
    return this.http.put<BackupStatus>(`${BASE}/folder`, { folder });
  }

  /**
   * Writes and verifies a backup. Errors: `409 backup_folder_missing`,
   * `409 backup_folder_unavailable`, `409 no_open_year`, `503 backup_failed`.
   */
  create(): Observable<BackupCreated> {
    return this.http.post<BackupCreated>(BASE, {});
  }

  /** Step-up. Deletes the backups older than the last one; `409 backup_missing`. */
  cleanUp(): Observable<{ deleted: number }> {
    return this.http.post<{ deleted: number }>(`${BASE}/cleanup`, {});
  }
}

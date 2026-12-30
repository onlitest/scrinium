/**
 * Shared wire types of the Scrinium REST API (api/openapi.yaml).
 * JSON field names stay in snake_case, exactly as on the wire.
 */
import { HttpErrorResponse } from '@angular/common/http';

/** Unpadded base64url text of binary data. */
export type Base64Url = string;

/** UUID in its canonical textual form. */
export type Uuid = string;

/** Role of a user (`Role` schema): «DS» or «docente» in the interface. */
export type Role = 'principal' | 'teacher';

/** Body of every error response (`Error` schema). */
export interface ApiErrorBody {
  error: {
    code: string;
    message: string;
    /** Invalid fields, keyed by JSON path (e.g. `school.code`, `rows[3].class.section`). */
    fields?: Record<string, string>;
  };
}

/**
 * Extracts the API error code (`error.code`) from a failed request.
 *
 * @returns the code, or `null` when the failure is not an API error
 *   (network failure, unexpected body…).
 */
export function apiErrorCode(error: unknown): string | null {
  if (!(error instanceof HttpErrorResponse)) return null;
  const body = errorBody(error.error);
  return typeof body?.error?.code === 'string' ? body.error.code : null;
}

/** The answer to a request for a file (`arraybuffer`) is binary also when it is an error. */
function errorBody(body: unknown): Partial<ApiErrorBody> | null {
  if (!(body instanceof ArrayBuffer)) return body as Partial<ApiErrorBody> | null;
  try {
    return JSON.parse(new TextDecoder().decode(body)) as Partial<ApiErrorBody>;
  } catch {
    return null;
  }
}

/** HTTP status of a failed request, or `null` when it is not an HTTP error. */
export function httpStatus(error: unknown): number | null {
  return error instanceof HttpErrorResponse ? error.status : null;
}

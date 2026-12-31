/**
 * Typed HTTP clients of the Scrinium API, one file per backend area.
 * Components use these clients instead of calling `HttpClient` directly.
 */
export * from './api-types';
export * from './activation.api';
export * from './auth.api';
export * from './classes.api';
export * from './compliance.api';
export * from './me.api';
export * from './school-years.api';
export * from './setup.api';
export * from './students.api';
export * from './initiatives.api';
export * from './credentials.api';
export * from './users.api';
export * from './grants.api';
export * from './consultations.api';
export * from './backups.api';
export * from './restore.api';
export * from './recovery.api';
export * from './keys.api';
export * from './year-closing.api';
export * from './deletion-reports.api';
export * from './school.api';
export * from './school-management.api';
export * from './register.api';
export * from './integrity.api';
export * from './updates.api';

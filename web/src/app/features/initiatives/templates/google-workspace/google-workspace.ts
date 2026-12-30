import type { InitiativeTemplate } from '../initiative-template';
import { buildGoogleFile, checkGoogleFile } from './google-file';
import { GoogleWorkspaceForm } from './google-form';

/** Google Workspace, for Gemini and Gemini Notebook. */
export const GOOGLE_WORKSPACE: InitiativeTemplate = {
  id: 'google-workspace',
  label: 'Google Workspace',
  shortLabel: 'Google',
  guide: 'google-workspace',
  hint: 'Gemini e Gemini Notebook',
  createForm: (host, params) => new GoogleWorkspaceForm(host, params),
  accountsFile: (rows, o) => buildGoogleFile(rows, 'accounts', o),
  withdrawalFile: (rows, o) => buildGoogleFile(rows, 'withdrawal', o),
  check: checkGoogleFile,
};

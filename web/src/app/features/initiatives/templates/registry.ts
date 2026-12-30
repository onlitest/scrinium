import { GOOGLE_WORKSPACE } from './google-workspace/google-workspace';
import type { InitiativeTemplate } from './initiative-template';

/** The templates, in the order of the menu. */
export const TEMPLATES: readonly InitiativeTemplate[] = [GOOGLE_WORKSPACE];

/** The template with the given id; null if there is none. */
export function findTemplate(id: string | null | undefined): InitiativeTemplate | null {
  return TEMPLATES.find((t) => t.id === id) ?? null;
}

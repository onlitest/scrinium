import { Injectable } from '@angular/core';
import { Updates } from '../../core/api';

const KEY = 'scrinium.updates-seen';

/**
 * The new version and the notices each user has already closed, on this browser
 * or computer. Without a usable `localStorage` they last as long as the page.
 */
@Injectable({ providedIn: 'root' })
export class UpdatesSeenStore {
  private seen: Record<string, string[]> = read();

  /** Whether there is something this user has not closed yet. */
  hasNews(userId: string, updates: Updates): boolean {
    const seen = Object.hasOwn(this.seen, userId) ? this.seen[userId] : [];
    return keys(updates).some((key) => !seen.includes(key));
  }

  /** What is no longer announced is forgotten. */
  close(userId: string, updates: Updates): void {
    this.seen = { ...read(), ...this.seen, [userId]: keys(updates) };
    try {
      localStorage.setItem(KEY, JSON.stringify(this.seen));
    } catch {
      // Storage full or disabled: see the class comment.
    }
  }
}

function keys({ versions, notices }: Updates): string[] {
  const latest = versions.slice(0, 1).map((v) => `version:${v.version}`);
  return [...latest, ...notices.map((n) => `notice:${n.id}`)];
}

function read(): Record<string, string[]> {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(KEY) ?? '{}');
    if (typeof stored !== 'object' || stored === null) return {};
    return Object.fromEntries(Object.entries(stored).filter(([, seen]) => Array.isArray(seen)));
  } catch {
    return {};
  }
}

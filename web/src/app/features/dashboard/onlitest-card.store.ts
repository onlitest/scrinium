import { Injectable } from '@angular/core';

const KEY = 'scrinium.onlitest-card-hidden';

/**
 * Who has hidden the Onlitest card of the dashboard, on this browser or
 * computer: only the ids of the users, in `localStorage`. Without a usable
 * storage the choice lasts as long as the page.
 */
@Injectable({ providedIn: 'root' })
export class OnlitestCardStore {
  private readonly hiddenNow = new Set<string>();

  isHidden(userId: string): boolean {
    return this.hiddenNow.has(userId) || read().includes(userId);
  }

  hide(userId: string): void {
    this.hiddenNow.add(userId);
    try {
      localStorage.setItem(KEY, JSON.stringify([...new Set([...read(), userId])]));
    } catch {
      // Storage full or disabled: see the class comment.
    }
  }
}

function read(): string[] {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(KEY) ?? '[]');
    return Array.isArray(stored) ? stored.filter((id) => typeof id === 'string') : [];
  } catch {
    return [];
  }
}

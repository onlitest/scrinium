import { computed, signal } from '@angular/core';
import { comparedKey, HolderToCompare } from './key-holders.service';

/** Fingerprints to compare before an operation, and those already confirmed. */
export class FingerprintComparisons {
  private readonly holdersState = signal<HolderToCompare[]>([]);
  private readonly comparedState = signal<ReadonlySet<string>>(new Set());

  readonly holders = this.holdersState.asReadonly();
  /** The {@link comparedKey} of the confirmed ones. */
  readonly compared = this.comparedState.asReadonly();
  readonly complete = computed(() => this.holders().every((holder) => this.isCompared(holder)));

  isCompared(holder: HolderToCompare): boolean {
    return this.compared().has(comparedKey(holder));
  }

  setCompared(holder: HolderToCompare, accepted: boolean): void {
    this.comparedState.update((compared) => {
      const next = new Set(compared);
      if (accepted) next.add(comparedKey(holder));
      else next.delete(comparedKey(holder));
      return next;
    });
  }

  /** Replaces the list; what was confirmed stays confirmed. */
  set(holders: HolderToCompare[]): void {
    this.holdersState.set(holders);
  }

  /** Adds holders; they replace the entries of the same users: their key may have changed. */
  add(holders: HolderToCompare[]): void {
    const ids = new Set(holders.map((holder) => holder.id));
    this.holdersState.update((current) => [
      ...current.filter((holder) => !ids.has(holder.id)),
      ...holders,
    ]);
  }
}

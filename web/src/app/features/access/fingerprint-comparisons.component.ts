import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { FingerprintComparisons } from '../../core/access/fingerprint-comparisons';
import { comparedKey } from '../../core/access/key-holders.service';
import { KeyCheckComponent } from '../teachers/key-check.component';
import { fullName } from '../teachers/teacher-labels';

/** Shown when an operation stops because of keys that nobody has compared yet. */
export const COMPARE_FIRST = "Prima di continuare confronta l'impronta delle persone indicate.";

/**
 * The fingerprints to compare before wrapping a new key for its holders:
 * rotation, cleanup of the students, renewal of initiatives. Empty if there is
 * nothing to compare.
 */
@Component({
  selector: 'app-fingerprint-comparisons',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [KeyCheckComponent],
  template: `
    @for (holder of comparisons().holders(); track key(holder)) {
      <section class="holder" [attr.aria-label]="'Impronta di ' + name(holder)">
        <h3>{{ name(holder) }}</h3>
        <app-key-check
          [user]="holder"
          [accepted]="comparisons().isCompared(holder)"
          (acceptedChange)="comparisons().setCompared(holder, $event)"
        />
      </section>
    }
  `,
  styles: `
    .holder {
      margin: 1rem 0;
      padding: 0.75rem 1rem;
      border: 1px solid var(--line);
      border-radius: var(--radius);
    }
    h3 {
      margin: 0 0 0.5rem;
      font-size: 1rem;
    }
  `,
})
export class FingerprintComparisonsComponent {
  readonly comparisons = input.required<FingerprintComparisons>();
  protected readonly key = comparedKey;
  protected readonly name = fullName;
}

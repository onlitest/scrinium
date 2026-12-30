import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { itDate } from '../initiative-labels';
import { DeliveryItem } from './delivery-layout';
import { MarkedTextComponent } from './marked-text.component';

/** Font sizes of the pseudonym, in points. */
const LARGEST = 11.5;
const SMALLEST = 8;
/** Characters per line at 1 pt: the 117 mm of the box over the 0.6 em of the font. */
const LINE_AT_ONE_POINT = 550;

/** The largest size that keeps `length` characters on one line, never below the smallest. */
function usernameSize(length: number): number {
  const fitting = Math.floor((LINE_AT_ONE_POINT / length) * 10) / 10;
  return Math.min(LARGEST, Math.max(SMALLEST, fitting));
}

/**
 * One delivery slip (spec fetta-2 §6 «Tagliando»): the stub with the name and
 * the part the student keeps. It fills its container; the column widths match
 * the Z fold of the sheet, so they must not depend on the content.
 */
@Component({
  selector: 'app-delivery-slip',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MarkedTextComponent],
  templateUrl: './delivery-slip.component.html',
  styleUrl: './delivery-slip.component.scss',
})
export class DeliverySlipComponent {
  readonly item = input.required<DeliveryItem>();
  readonly schoolName = input('');
  readonly initiativeName = input.required<string>();
  /** ISO date printed as «Valida fino al GG/MM/AAAA». */
  readonly validUntil = input.required<string>();
  /** The points for the student. */
  readonly instructions = input.required<readonly string[]>();

  protected readonly validUntilText = computed(() => itDate(this.validUntil()));
  protected readonly usernameSize = computed(() => `${usernameSize(this.item().aiId.length)}pt`);
}

import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  computed,
  ElementRef,
  inject,
  input,
  output,
  viewChild,
} from '@angular/core';
import { PrintService } from '../../../core/print/print.service';
import { DeliveryGuideComponent } from './delivery-guide.component';
import { DeliveryItem, layoutDeliveryBlocks } from './delivery-layout';
import { DeliverySlipComponent } from './delivery-slip.component';
import { printedInstructions } from './student-instructions';

/** Slots per A4 portrait page. */
export const SLIPS_PER_PAGE = 5;

/**
 * Preview and print of the delivery slips (US-22, spec fetta-2 §6
 * «Tagliando»): one block of pages per class, the instructions in the first
 * slot of each block. Only `.print-sheet` is printed.
 * The parent removes the component (and the decrypted data) on `closed`.
 */
@Component({
  selector: 'app-delivery-sheet',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DeliveryGuideComponent, DeliverySlipComponent],
  templateUrl: './delivery-sheet.component.html',
  styleUrl: './delivery-sheet.component.scss',
})
export class DeliverySheetComponent {
  /** Decrypted slips; dropped by the parent when the preview closes. */
  readonly items = input.required<DeliveryItem[]>();
  readonly schoolName = input('');
  readonly initiativeName = input.required<string>();
  /** ISO date printed as «Valida fino al GG/MM/AAAA». */
  readonly validUntil = input.required<string>();
  /** `student_instructions` of the initiative; empty for the default text. */
  readonly studentInstructions = input('');
  /** Whether the initiative uses initial passwords. */
  readonly withPassword = input.required<boolean>();
  /** «Chiudi». */
  readonly closed = output<void>();

  private readonly printer = inject(PrintService);
  private readonly heading = viewChild.required<ElementRef<HTMLElement>>('heading');

  protected readonly blocks = computed(() => layoutDeliveryBlocks(this.items(), SLIPS_PER_PAGE));
  protected readonly points = computed(() =>
    printedInstructions(this.studentInstructions(), this.withPassword()),
  );

  constructor() {
    afterNextRender(() => {
      const h = this.heading().nativeElement;
      h.focus();
      h.scrollIntoView?.({ block: 'start' });
    });
  }

  protected print(): Promise<void> {
    return this.printer.print();
  }
}

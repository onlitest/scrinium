import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { FoldGuideComponent } from './fold-guide.component';

/**
 * First slot of every class block (spec fetta-2 §6 «Tagliando»): what the
 * person in charge of the initiative does before the delivery and what whoever
 * hands out the slips does in class.
 */
@Component({
  selector: 'app-delivery-guide',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [FoldGuideComponent],
  templateUrl: './delivery-guide.component.html',
  styleUrl: './delivery-guide.component.scss',
})
export class DeliveryGuideComponent {
  /** Null for the students without a class. */
  readonly className = input.required<string | null>();
  /** Slips of the block. */
  readonly count = input.required<number>();
  readonly initiativeName = input.required<string>();

  protected readonly classLabel = computed(() => {
    const name = this.className();
    return name ? `Classe ${name}` : 'Studenti senza classe';
  });
  protected readonly countLabel = computed(() => {
    const n = this.count();
    return n === 1 ? '1 tagliando' : `${n} tagliandi`;
  });
}

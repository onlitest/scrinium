import { ChangeDetectionStrategy, Component, input, signal } from '@angular/core';

/** Button that puts `text` on the clipboard and says next to it how it went. */
@Component({
  selector: 'app-copy-button',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <button class="btn btn-secondary" type="button" (click)="copy()">{{ label() }}</button>
    <span class="success" role="status">{{ outcome() === 'copied' ? copied() : '' }}</span>
    @if (outcome() === 'failed') {
      <p class="alert" role="alert">{{ failed() }}</p>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 0.5rem 0.75rem;
    }
    .alert {
      flex-basis: 100%;
      margin: 0;
    }
  `,
})
export class CopyButtonComponent {
  readonly text = input.required<string>();
  readonly label = input.required<string>();
  /** Message shown when the text is on the clipboard. */
  readonly copied = input.required<string>();
  /** Message shown when the clipboard cannot be written. */
  readonly failed = input.required<string>();

  protected readonly outcome = signal<'copied' | 'failed' | null>(null);

  protected async copy(): Promise<void> {
    this.outcome.set(null);
    try {
      // Undefined outside a secure context: the error ends in the catch below.
      await navigator.clipboard.writeText(this.text());
      this.outcome.set('copied');
    } catch {
      this.outcome.set('failed');
    }
  }
}

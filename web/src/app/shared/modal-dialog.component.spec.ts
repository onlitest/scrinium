// Spec: docs/specs/fetta-8.md §3.2: when a dialog closes, focus returns to the
// element that opened it, or to the page's h1; never to body.
import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  inject,
  Injector,
  signal,
} from '@angular/core';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { ModalDialogComponent } from './modal-dialog.component';

/**
 * A page with a first dialog, whose action can open a second one. `before` and
 * `after` are the second dialog placed on either side of the first in the
 * template: when one replaces the other, creation and removal swap order.
 */
@Component({
  selector: 'app-dialog-host',
  imports: [ModalDialogComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <h1>Pagina</h1>
    @if (openerPresent()) {
      <button id="opener" [disabled]="openerDisabled()" (click)="first.set(true)">Apri</button>
    }
    <button id="elsewhere">Altro</button>

    @if (second() === 'before') {
      <app-modal-dialog heading="Secondo" (dismissed)="second.set(null)">
        <button id="second-cancel" (click)="second.set(null)">Annulla</button>
      </app-modal-dialog>
    }
    @if (first()) {
      <app-modal-dialog heading="Primo" (dismissed)="first.set(false)">
        <button id="first-cancel" (click)="first.set(false)">Annulla</button>
        <button id="first-next" (click)="second.set('after')">Avanti</button>
      </app-modal-dialog>
    }
    @if (second() === 'after') {
      <app-modal-dialog heading="Secondo" (dismissed)="second.set(null)">
        <button id="second-cancel" (click)="second.set(null)">Annulla</button>
      </app-modal-dialog>
    }
  `,
})
class HostComponent {
  private readonly injector = inject(Injector);
  readonly openerPresent = signal(true);
  readonly openerDisabled = signal(false);
  readonly first = signal(false);
  readonly second = signal<'before' | 'after' | null>(null);

  /** Closes the first dialog; the page then puts focus where it wants. */
  closeAndFocus(id: string): void {
    this.first.set(false);
    afterNextRender(() => document.getElementById(id)?.focus(), { injector: this.injector });
  }
}

const FOCUSABLE = 'button:not([disabled]), input:not([disabled]), [href], [tabindex]';

describe('ModalDialogComponent: focus after closing', () => {
  const proto = HTMLDialogElement.prototype;
  const originals = {
    showModal: Object.getOwnPropertyDescriptor(proto, 'showModal'),
    close: Object.getOwnPropertyDescriptor(proto, 'close'),
  };
  let fixture: ComponentFixture<HostComponent>;
  let host: HostComponent;

  // jsdom has no showModal/close. The stub restores no focus on close, so the
  // tests see only what the component does.
  beforeEach(async () => {
    Object.defineProperty(proto, 'showModal', {
      configurable: true,
      writable: true,
      value(this: HTMLDialogElement) {
        this.setAttribute('open', '');
        const target = this.querySelector<HTMLElement>(FOCUSABLE);
        if (!target) this.tabIndex = -1;
        (target ?? this).focus();
      },
    });
    Object.defineProperty(proto, 'close', {
      configurable: true,
      writable: true,
      value(this: HTMLDialogElement) {
        if (!this.hasAttribute('open')) return;
        this.removeAttribute('open');
        this.dispatchEvent(new Event('close'));
      },
    });
    fixture = TestBed.createComponent(HostComponent);
    host = fixture.componentInstance;
    await settle();
  });

  afterEach(() => {
    fixture.destroy();
    for (const name of ['showModal', 'close'] as const) {
      const original = originals[name];
      if (original) Object.defineProperty(proto, name, original);
      else Reflect.deleteProperty(proto, name);
    }
  });

  /** Rendering, then anything the component schedules right after removal. */
  const settle = async () => {
    for (let i = 0; i < 2; i++) {
      await fixture.whenStable();
      await new Promise((resolve) => setTimeout(resolve));
    }
  };

  const byId = (id: string): HTMLElement => {
    const element = document.getElementById(id);
    if (!element) throw new Error(`#${id} is not in the page`);
    return element;
  };
  const dialogs = () => Array.from(document.querySelectorAll('dialog'));

  /** Like a person: the button has focus when it is pressed. */
  const press = async (id: string) => {
    byId(id).focus();
    byId(id).click();
    await settle();
  };

  /** Esc as the browser reports it: `cancel`, then close unless prevented. */
  const pressEscape = async () => {
    const dialog = dialogs().at(-1);
    if (!dialog) throw new Error('no dialog is open');
    if (dialog.dispatchEvent(new Event('cancel', { cancelable: true }))) dialog.close();
    await settle();
  };

  const openFirst = async () => {
    await press('opener');
    expect(dialogs()).toHaveLength(1);
    expect(dialogs()[0].hasAttribute('open')).toBe(true);
    expect(dialogs()[0].contains(document.activeElement)).toBe(true);
  };

  const expectFocusOn = (id: string) => expect(document.activeElement).toBe(byId(id));
  const expectFocusOnHeading = () => {
    const heading = document.querySelector('h1');
    expect(document.activeElement).toBe(heading);
    expect(heading?.getAttribute('tabindex')).toBe('-1');
  };

  it('returns focus to the opener after a button closes it', async () => {
    await openFirst();
    await press('first-cancel');
    expect(dialogs()).toHaveLength(0);
    expectFocusOn('opener');
  });

  it('returns focus to the opener after Esc', async () => {
    await openFirst();
    await pressEscape();
    expect(dialogs()).toHaveLength(0);
    expectFocusOn('opener');
  });

  it('returns focus to the opener every time it is used', async () => {
    for (let i = 0; i < 2; i++) {
      await openFirst();
      await press('first-cancel');
      expectFocusOn('opener');
    }
  });

  it('moves focus to the h1 if the opener disappeared while it was open', async () => {
    await openFirst();
    host.openerPresent.set(false);
    await settle();
    await press('first-cancel');
    expectFocusOnHeading();
  });

  it('moves focus to the h1 if the opener disappears as it closes', async () => {
    await openFirst();
    host.openerPresent.set(false);
    host.first.set(false);
    await settle();
    expectFocusOnHeading();
  });

  it('moves focus to the h1 if the opener is disabled', async () => {
    await openFirst();
    host.openerDisabled.set(true);
    await press('first-cancel');
    expectFocusOnHeading();
  });

  it('moves focus to the h1 if nothing had focus before it opened', async () => {
    expect(document.activeElement).toBe(document.body);
    host.first.set(true);
    await settle();
    await press('first-cancel');
    expectFocusOnHeading();
  });

  it('does not take focus back if the page moved it elsewhere', async () => {
    await openFirst();
    host.closeAndFocus('elsewhere');
    await settle();
    expect(dialogs()).toHaveLength(0);
    expectFocusOn('elsewhere');
  });

  describe('a dialog opened by the action of another', () => {
    it('returns focus one step at a time if the first stays open', async () => {
      await openFirst();
      await press('first-next');
      expect(dialogs()).toHaveLength(2);
      await press('second-cancel');
      expectFocusOn('first-next');
      await press('first-cancel');
      expectFocusOn('opener');
    });

    it('returns focus to the first opener if the first closed meanwhile', async () => {
      await openFirst();
      await press('first-next');
      host.first.set(false);
      await settle();
      expectFocusOn('second-cancel');
      await press('second-cancel');
      expectFocusOn('opener');
    });

    // The new dialog is created before or after the old one is removed.
    for (const position of ['before', 'after'] as const) {
      const replaceFirst = async () => {
        await openFirst();
        byId('first-next').focus();
        host.first.set(false);
        host.second.set(position);
        await settle();
        expect(dialogs()).toHaveLength(1);
        expectFocusOn('second-cancel');
      };

      it(`returns focus to the first opener if it replaces it (${position})`, async () => {
        await replaceFirst();
        await press('second-cancel');
        expectFocusOn('opener');
      });

      it(`moves focus to the h1 if the first opener is gone too (${position})`, async () => {
        await replaceFirst();
        host.openerPresent.set(false);
        await settle();
        await press('second-cancel');
        expectFocusOnHeading();
      });
    }
  });
});

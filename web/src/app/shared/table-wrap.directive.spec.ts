// Spec: docs/13-stile.md, «Tabelle» (TableWrapDirective).
import { ChangeDetectionStrategy, Component } from '@angular/core';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { TableWrapDirective } from './table-wrap.directive';

@Component({
  selector: 'app-table-host',
  imports: [TableWrapDirective],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="table-wrap extra">
      <table>
        <tbody>
          <tr>
            <td>1</td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="other"><table></table></div>
  `,
})
class HostComponent {}

/** jsdom has no ResizeObserver and no layout. */
class FakeResizeObserver implements ResizeObserver {
  static all: FakeResizeObserver[] = [];
  readonly observed = new Set<Element>();
  disconnected = false;

  constructor(private readonly callback: ResizeObserverCallback) {
    FakeResizeObserver.all.push(this);
  }
  observe(target: Element): void {
    this.observed.add(target);
  }
  unobserve(target: Element): void {
    this.observed.delete(target);
  }
  disconnect(): void {
    this.disconnected = true;
    this.observed.clear();
  }
  trigger(): void {
    this.callback([], this);
  }
}

describe('TableWrapDirective', () => {
  let fixture: ComponentFixture<HostComponent>;

  const wrap = (): HTMLElement => fixture.nativeElement.querySelector('.table-wrap');
  const table = (): HTMLElement => wrap().querySelector('table')!;
  const active = () => FakeResizeObserver.all.filter((o) => !o.disconnected);
  const observed = () => active().flatMap((o) => [...o.observed]);

  const width = (element: HTMLElement, names: string[], value: number) => {
    for (const name of names) {
      Object.defineProperty(element, name, { configurable: true, value });
    }
  };

  /** Gives a layout to the elements and tells the observers. */
  const layout = async (box: number, content: number) => {
    width(wrap(), ['clientWidth'], box);
    // A box that scrolls is as wide inside as its content.
    width(wrap(), ['scrollWidth'], Math.max(box, content));
    width(table(), ['offsetWidth', 'scrollWidth'], content);
    for (const o of active()) o.trigger();
    fixture.detectChanges();
    await fixture.whenStable();
  };

  beforeEach(async () => {
    FakeResizeObserver.all = [];
    vi.stubGlobal('ResizeObserver', FakeResizeObserver);
    TestBed.configureTestingModule({ imports: [HostComponent] });
    fixture = TestBed.createComponent(HostComponent);
    fixture.detectChanges();
    await fixture.whenStable();
  });

  afterEach(() => vi.unstubAllGlobals());

  it('observes the box and its table, and nothing else', () => {
    expect(new Set(observed())).toEqual(new Set([wrap(), table()]));
  });

  it.each([
    ['narrower than the box', 800, 600, true],
    ['as wide as the box', 800, 800, true],
    ['wider by one pixel', 800, 801, false],
    ['much wider', 375, 1200, false],
  ])('a table %s', async (_case, box, content, fits) => {
    await layout(box, content);
    expect(wrap().classList.contains('fits')).toBe(fits);
  });

  it('follows the changes of the widths', async () => {
    await layout(800, 600);
    expect(wrap().classList.contains('fits')).toBe(true);
    await layout(400, 600); // a narrower window
    expect(wrap().classList.contains('fits')).toBe(false);
    await layout(400, 300); // fewer columns
    expect(wrap().classList.contains('fits')).toBe(true);
  });

  it('keeps the other classes of the box', async () => {
    await layout(800, 600);
    expect([...wrap().classList].sort()).toEqual(['extra', 'fits', 'table-wrap']);
    await layout(400, 600);
    expect([...wrap().classList].sort()).toEqual(['extra', 'table-wrap']);
  });

  it('stops observing when it is destroyed', () => {
    expect(active()).not.toHaveLength(0);
    fixture.destroy();
    expect(active()).toHaveLength(0);
  });
});

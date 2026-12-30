// Spec: docs/specs/fetta-1.md §5 «Servizi con stato» (PrintService).
import { TestBed } from '@angular/core/testing';
import { PrintService } from './print.service';

type GoWindow = Window & { go?: unknown };
const win = window as GoWindow;

/** Installs a Wails-like binding at window.go.main.Desktop.Print. */
const setBinding = (print: unknown) => {
  win.go = { main: { Desktop: { Print: print } } };
};

describe('PrintService', () => {
  let service: PrintService;
  let windowPrint: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    delete win.go;
    TestBed.configureTestingModule({});
    service = TestBed.inject(PrintService);
    windowPrint = vi.spyOn(window, 'print').mockImplementation(() => {});
  });

  afterEach(() => {
    delete win.go;
    vi.restoreAllMocks();
  });

  it('is provided in root', () => {
    expect(service).toBeInstanceOf(PrintService);
  });

  it('without window.go calls window.print() once', async () => {
    await service.print();
    expect(windowPrint).toHaveBeenCalledTimes(1);
  });

  it('with window.go but no main.Desktop calls window.print() once', async () => {
    win.go = { main: {} };
    await service.print();
    expect(windowPrint).toHaveBeenCalledTimes(1);
  });

  it('with the desktop binding calls it once and not window.print()', async () => {
    const binding = vi.fn(() => Promise.resolve());
    setBinding(binding);
    await service.print();
    expect(binding).toHaveBeenCalledTimes(1);
    expect(windowPrint).not.toHaveBeenCalled();
  });

  it('print() resolves only after the binding resolves', async () => {
    let release!: () => void;
    const binding = vi.fn(() => new Promise<void>((resolve) => (release = resolve)));
    setBinding(binding);

    let done = false;
    const pending = service.print().then(() => (done = true));
    await Promise.resolve();
    await Promise.resolve();
    expect(binding).toHaveBeenCalledTimes(1);
    expect(done).toBe(false);

    release();
    await pending;
    expect(done).toBe(true);
    expect(windowPrint).not.toHaveBeenCalled();
  });

  it('falls back to window.print() once when the binding rejects', async () => {
    const binding = vi.fn(() => Promise.reject(new Error('no printer')));
    setBinding(binding);
    await expect(service.print()).resolves.toBeUndefined();
    expect(binding).toHaveBeenCalledTimes(1);
    expect(windowPrint).toHaveBeenCalledTimes(1);
  });

  it('with Desktop.Print undefined calls window.print() once', async () => {
    setBinding(undefined);
    await service.print();
    expect(windowPrint).toHaveBeenCalledTimes(1);
  });

  it('with Desktop.Print not a function (a string) calls window.print() once', async () => {
    setBinding('Print');
    await service.print();
    expect(windowPrint).toHaveBeenCalledTimes(1);
  });
});

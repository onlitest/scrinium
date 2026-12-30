// Spec: docs/specs/fetta-4.md §8.1 (h2 «Backup»); api/openapi.yaml (backups routes).
// Real BackupStore over a fake server: only HTTP and the desktop folder dialog are replaced.
import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  type TestRequest,
} from '@angular/common/http/testing';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { BackupSectionComponent } from './backup-section.component';
import { BackupStore } from './backup.store';

const OLD_FOLDER = '/Volumes/Chiavetta/backup';
const NEW_FOLDER = '/Users/prova/Backup nuovi';

const CHOOSE = 'Scegli una cartella';
const BACK_UP = 'Fai un backup ora';
const EDIT = 'Modifica la cartella';
const NO_FOLDER = 'Nessuna cartella scelta';
const MANAGED = 'La cartella è impostata da chi gestisce il server.';
const UNAVAILABLE = 'La cartella non è raggiungibile. Collega la chiavetta o controlla la rete.';

interface Status {
  folder: string | null;
  folder_managed: boolean;
  folder_available: boolean;
  last_backup: { file_name: string; created_at: string; size: number } | null;
  last_error: { code: string; occurred_at: string } | null;
  reminder: boolean;
  backup_count: number;
}

const NOTHING_CHOSEN: Status = {
  folder: null,
  folder_managed: false,
  folder_available: false,
  last_backup: null,
  last_error: null,
  reminder: false,
  backup_count: 0,
};
const CHOSEN: Status = { ...NOTHING_CHOSEN, folder: OLD_FOLDER, folder_available: true };

const collapse = (text: string | null | undefined) => (text ?? '').replace(/\s+/g, ' ').trim();

describe('BackupSectionComponent: backup folder', () => {
  const win = window as unknown as { go?: unknown };
  let originalGo: PropertyDescriptor | undefined;
  let http: HttpTestingController;
  let fixture: ComponentFixture<BackupSectionComponent>;
  let status: Status;
  let refuseFolder: boolean;
  let puts: unknown[];
  let unexpected: string[];

  beforeEach(() => {
    originalGo = Object.getOwnPropertyDescriptor(window, 'go');
    delete win.go;
    refuseFolder = false;
    puts = [];
    unexpected = [];
  });

  afterEach(() => {
    delete win.go;
    if (originalGo) Object.defineProperty(window, 'go', originalGo);
    expect(unexpected).toEqual([]);
  });

  /** Makes the page run in the desktop app; the folder dialog answers `chosen`. */
  const desktop = (chosen = '') => {
    const ChooseFolder = vi.fn(async () => chosen);
    win.go = { main: { Desktop: { ChooseFolder } } };
    return ChooseFolder;
  };

  const respond = (req: TestRequest): void => {
    const { method, url, body } = req.request;
    switch (`${method} ${url}`) {
      case 'GET /api/v1/backups':
        return req.flush(status);
      case 'GET /api/v1/keys':
        return req.flush({ registry: { suggested_by: [] }, initiatives: [] });
      case 'GET /api/v1/school-years':
        return req.flush({ items: [] });
      case 'PUT /api/v1/backups/folder':
        puts.push(body);
        if (refuseFolder) {
          return req.flush(
            { error: { code: 'validation_failed', message: 'x', fields: { folder: 'x' } } },
            { status: 400, statusText: 'Bad Request' },
          );
        }
        status = {
          ...status,
          folder: (body as { folder: string }).folder,
          folder_available: true,
        };
        return req.flush(status);
      default:
        unexpected.push(`${method} ${url}`);
        return req.flush(
          { error: { code: 'not_found', message: 'x' } },
          { status: 404, statusText: 'Not Found' },
        );
    }
  };

  /** Serves requests until none has arrived for several turns of the event loop. */
  const settle = async (): Promise<void> => {
    for (let quiet = 0; quiet < 5; quiet++) {
      await new Promise((resolve) => setTimeout(resolve));
      for (const req of http.match(() => true)) {
        respond(req);
        quiet = -1;
      }
    }
  };

  /** Loads the store as the page does, then renders the section. */
  const render = async (initial: Status): Promise<void> => {
    status = initial;
    TestBed.configureTestingModule({
      imports: [BackupSectionComponent],
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), BackupStore],
    });
    http = TestBed.inject(HttpTestingController);
    const loaded = TestBed.inject(BackupStore).load();
    await settle();
    await loaded;
    fixture = TestBed.createComponent(BackupSectionComponent);
    await settle();
    await fixture.whenStable();
  };

  const root = () => fixture.nativeElement as HTMLElement;
  const text = () => collapse(root().textContent);
  const buttons = () => Array.from(root().querySelectorAll('button'));
  const nameOf = (button: HTMLButtonElement) =>
    collapse(button.getAttribute('aria-label') ?? button.textContent);
  const names = () => buttons().map(nameOf).sort();
  const alerts = () =>
    Array.from(root().querySelectorAll('[role=alert]'))
      .map((el) => collapse(el.textContent))
      .filter((message) => message !== '');

  const click = async (name: string): Promise<void> => {
    const button = buttons().find((b) => nameOf(b) === name);
    if (!button) throw new Error(`no button «${name}» among: ${names().join(', ')}`);
    button.click();
    await settle();
    await fixture.whenStable();
  };

  describe('desktop app', () => {
    it('without a folder, offers only to choose one', async () => {
      desktop();
      await render(NOTHING_CHOSEN);

      expect(names()).toEqual([CHOOSE]);
      expect(text()).toContain(NO_FOLDER);
      expect(text()).not.toContain(MANAGED);
    });

    it('with a folder, offers the backup and a «Modifica» button', async () => {
      desktop();
      await render(CHOSEN);

      expect(names()).toEqual([BACK_UP, EDIT]);
      const edit = buttons().find((b) => nameOf(b) === EDIT);
      expect(collapse(edit?.textContent)).toBe('Modifica');
      expect(text()).toContain(OLD_FOLDER);
      expect(text()).not.toContain(NO_FOLDER);
      expect(alerts()).toEqual([]);
    });

    for (const [button, initial] of [
      [CHOOSE, NOTHING_CHOSEN],
      [EDIT, CHOSEN],
    ] as const) {
      it(`«${button}» saves the chosen folder and shows it`, async () => {
        const chooseFolder = desktop(NEW_FOLDER);
        await render(initial);
        await click(button);

        expect(chooseFolder).toHaveBeenCalledTimes(1);
        expect(puts).toEqual([{ folder: NEW_FOLDER }]);
        expect(text()).toContain(NEW_FOLDER);
        expect(text()).not.toContain(OLD_FOLDER);
        expect(text()).not.toContain(NO_FOLDER);
        expect(names()).toEqual([BACK_UP, EDIT]);
        expect(alerts()).toEqual([]);
      });

      it(`«${button}» changes nothing when the dialog is cancelled`, async () => {
        const chooseFolder = desktop('');
        await render(initial);
        const before = { text: text(), names: names() };
        await click(button);

        expect(chooseFolder).toHaveBeenCalledTimes(1);
        expect(puts).toEqual([]);
        expect({ text: text(), names: names() }).toEqual(before);
        expect(alerts()).toEqual([]);
      });
    }

    it('keeps the old folder and shows an alert when the new one is refused', async () => {
      desktop(NEW_FOLDER);
      refuseFolder = true;
      await render(CHOSEN);
      await click(EDIT);

      expect(puts).toEqual([{ folder: NEW_FOLDER }]);
      expect(alerts()).toHaveLength(1);
      expect(text()).toContain(OLD_FOLDER);
      expect(names()).toEqual([BACK_UP, EDIT]);
    });

    it('still offers both buttons when the folder is not reachable', async () => {
      desktop();
      await render({ ...CHOSEN, folder_available: false });

      expect(names()).toEqual([BACK_UP, EDIT]);
      expect(text()).toContain(OLD_FOLDER);
      expect(text()).toContain(UNAVAILABLE);
    });
  });

  describe('browser, with the folder managed by the server', () => {
    it('with a folder, offers only the backup', async () => {
      await render({ ...CHOSEN, folder_managed: true });

      expect(names()).toEqual([BACK_UP]);
      expect(text()).toContain(OLD_FOLDER);
      expect(text()).toContain(MANAGED);
    });

    it('without a folder, offers no button', async () => {
      await render({ ...NOTHING_CHOSEN, folder_managed: true });

      expect(names()).toEqual([]);
      expect(text()).toContain(NO_FOLDER);
    });
  });
});

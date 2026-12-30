import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { BackupsApi, BackupStatus, KeyList, KeysApi } from '../../core/api';
import { fullName } from '../teachers/teacher-labels';

/**
 * Dashboard notices about the backups (US-32) and the keys to rotate after a
 * revocation (US-08), with a link to `/backup`. Render it for principals only.
 */
@Component({
  selector: 'app-backup-notices',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  template: `
    @if (notices().length) {
      <section class="notice notices" role="status" aria-labelledby="dash-backup">
        <h2 id="dash-backup" class="visually-hidden">Avvisi su backup e chiavi</h2>
        <ul>
          @for (notice of notices(); track notice) {
            <li>
              <a routerLink="/backup">{{ notice }}</a>
            </li>
          }
        </ul>
      </section>
    }
  `,
  styles: `
    .notices {
      margin-bottom: 1rem;
    }
    ul {
      margin: 0;
      padding-left: 1.25rem;
    }
  `,
})
export class BackupNoticesComponent implements OnInit {
  private readonly backupsApi = inject(BackupsApi);
  private readonly keysApi = inject(KeysApi);
  protected readonly notices = signal<string[]>([]);

  ngOnInit(): void {
    // Notices are a convenience: the dashboard works without them.
    void this.add(async () => backupNotices(await firstValueFrom(this.backupsApi.status())));
    void this.add(async () => rotationNotices(await firstValueFrom(this.keysApi.list())));
  }

  private async add(load: () => Promise<string[]>): Promise<void> {
    try {
      const added = await load();
      this.notices.update((notices) => [...notices, ...added]);
    } catch {
      // See ngOnInit.
    }
  }
}

function backupNotices(status: BackupStatus): string[] {
  const notices: string[] = [];
  if (status.reminder) notices.push('Nessun backup negli ultimi 7 giorni');
  if (status.last_error) notices.push("L'ultimo backup non è riuscito");
  return notices;
}

/** One notice per revoked user, however many keys they had. */
function rotationNotices(keys: KeyList): string[] {
  const holders = [keys.registry, ...keys.initiatives].flatMap((key) => key.suggested_by);
  const names = new Set(holders.map(fullName));
  return [...names].map((name) => `Consigliato cambiare una chiave: revocato ${name}`);
}

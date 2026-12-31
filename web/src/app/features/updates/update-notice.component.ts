import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Updates, UpdatesApi } from '../../core/api';
import { SessionService } from '../../core/session/session.service';
import { UpdateDialogComponent } from './update-dialog.component';
import { noticeTitle } from './update-labels';
import { UpdatesSeenStore } from './updates-seen.store';

/**
 * Dashboard notice of a new version (US-43): it stays while the version is
 * outdated, and opens the dialog by itself for what the user has not closed
 * yet. Render it for principals only.
 */
@Component({
  selector: 'app-update-notice',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [UpdateDialogComponent],
  template: `
    @if (news(); as updates) {
      <section [class]="critical() ? 'alert' : 'notice'" aria-labelledby="dash-updates">
        <h2 id="dash-updates" class="visually-hidden">Aggiornamenti di Scrinium</h2>
        @if (updates.outdated) {
          <p>
            È disponibile la versione {{ updates.versions[0].version }}: stai usando la
            {{ updates.current }}.
          </p>
        }
        @for (notice of updates.notices; track notice.id) {
          <p>{{ title(notice) }}</p>
        }
        <button class="btn btn-secondary" type="button" (click)="open.set(true)">
          Leggi i dettagli
        </button>
      </section>
      @if (open()) {
        <app-update-dialog [updates]="updates" (closed)="close(updates)" />
      }
    }
  `,
  styles: `
    section {
      margin-bottom: 1rem;
      overflow-wrap: anywhere;
    }
    p {
      margin: 0 0 0.75rem;
    }
  `,
})
export class UpdateNoticeComponent implements OnInit {
  private readonly api = inject(UpdatesApi);
  private readonly session = inject(SessionService);
  private readonly seen = inject(UpdatesSeenStore);

  protected readonly title = noticeTitle;
  protected readonly open = signal(false);
  /** Null while there is nothing to say. */
  protected readonly news = signal<Updates | null>(null);
  protected readonly critical = computed(() =>
    this.news()?.notices.some((n) => n.severity === 'critical'),
  );

  ngOnInit(): void {
    void this.load();
  }

  protected close(updates: Updates): void {
    this.open.set(false);
    this.seen.close(this.userId(), updates);
  }

  private async load(): Promise<void> {
    try {
      const updates = await firstValueFrom(this.api.get());
      if (!updates.outdated && !updates.notices.length) return;
      this.news.set(updates);
      this.open.set(this.seen.hasNews(this.userId(), updates));
    } catch {
      // A convenience: the dashboard works without it.
    }
  }

  private userId(): string {
    return this.session.session()?.user.id ?? '';
  }
}

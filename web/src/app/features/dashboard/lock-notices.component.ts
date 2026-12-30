import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { LockCause, LockNotice, UsersApi } from '../../core/api';
import { itDateTime } from '../../shared/date-time';
import { fullName } from '../teachers/teacher-labels';

const CAUSES: Record<LockCause, string> = {
  login_failures: 'troppi accessi falliti',
  denied_attempts: 'troppi tentativi di ricerca non consentiti',
};

/** «Account bloccati» on the dashboard (US-28). Render it for principals only. */
@Component({
  selector: 'app-lock-notices',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (notices().length) {
      <section class="notice notices" role="status" aria-labelledby="dash-locks">
        <h2 id="dash-locks">Account bloccati</h2>
        <ul>
          @for (n of notices(); track n.id) {
            <li>
              <strong>{{ name(n) }}</strong>: {{ causes[n.cause] }}, {{ when(n.locked_at) }}
            </li>
          }
        </ul>
        <button class="btn btn-secondary" type="button" [disabled]="busy()" (click)="ack()">
          Ho preso nota
        </button>
      </section>
    }
  `,
  styles: `
    .notices {
      margin-bottom: 1rem;
    }
    h2 {
      font-size: 1rem;
      margin: 0.25rem 0 0.5rem;
    }
    ul {
      margin: 0 0 0.75rem;
      padding-left: 1.25rem;
    }
  `,
})
export class LockNoticesComponent implements OnInit {
  private readonly api = inject(UsersApi);
  protected readonly notices = signal<LockNotice[]>([]);
  protected readonly busy = signal(false);
  protected readonly causes = CAUSES;
  protected readonly name = fullName;
  protected readonly when = itDateTime;

  async ngOnInit(): Promise<void> {
    try {
      this.notices.set(await firstValueFrom(this.api.lockNotices()));
    } catch {
      // Notices are a convenience: the dashboard works without them.
    }
  }

  protected async ack(): Promise<void> {
    this.busy.set(true);
    try {
      await firstValueFrom(this.api.acknowledgeLockNotices());
      this.notices.set([]);
    } catch {
      // Left visible: the user can try again.
    } finally {
      this.busy.set(false);
    }
  }
}

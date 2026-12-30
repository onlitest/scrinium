import { Component, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationCancel, NavigationEnd, Router, RouterOutlet } from '@angular/router';
import { catchError, filter, map, of, take } from 'rxjs';

import { HealthService } from './core/health.service';
import { BrandComponent } from './shared/brand.component';
import { LeaveDialogComponent } from './shared/leave-dialog.component';
import { UnlockDialogComponent } from './shared/unlock-dialog.component';

/**
 * Root component. Shows a start-up screen with the backend status until the
 * first navigation settles (guards may call the server and leave the SPA for
 * the login), then only the routed page. If the server is unreachable the
 * start-up screen stays and says so. Also hosts the dialog that unlocks the
 * keys after inactivity and the one that asks before leaving an unverified
 * recovery sheet, on top of whatever page is open.
 */
@Component({
  imports: [BrandComponent, LeaveDialogComponent, RouterOutlet, UnlockDialogComponent],
  selector: 'app-root',
  styleUrl: './app.scss',
  templateUrl: './app.html',
})
export class App {
  private readonly health = inject(HealthService);
  private readonly router = inject(Router);

  /** Backend status; null while the request is in flight. */
  protected readonly backend = toSignal(
    this.health.get().pipe(
      map((h) => `${h.status} (versione ${h.version})`),
      catchError(() => of('non raggiungibile')),
    ),
    { initialValue: null },
  );

  /** True once the first navigation has ended or was redirected. */
  protected readonly booted = toSignal(
    this.router.events.pipe(
      // A failed first navigation (server unreachable) keeps the start-up screen.
      filter((e) => e instanceof NavigationEnd || e instanceof NavigationCancel),
      take(1),
      map(() => true),
    ),
    { initialValue: false },
  );
}

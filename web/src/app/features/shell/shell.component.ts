import { ChangeDetectionStrategy, Component, inject, OnInit } from '@angular/core';
import { Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { LeaveGuardService } from '../../core/leave/leave-guard.service';
import { dataAccess } from '../../core/session/guards';
import { KeyringService } from '../../core/session/keyring.service';
import { SessionService } from '../../core/session/session.service';
import { CurrentYearService } from '../../core/years/current-year.service';
import { BrandComponent } from '../../shared/brand.component';
import { StepUpDialogComponent } from '../../shared/step-up-dialog.component';
import { YearSelectComponent } from '../../shared/year-select.component';

/**
 * Application layout: side bar with the navigation «Sezioni», the
 * current school year (a select if more are open), the user and the logout button; the page on the right.
 * Also hosts the step-up dialog of sensitive operations.
 */
@Component({
  selector: 'app-shell',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    BrandComponent,
    RouterOutlet,
    RouterLink,
    RouterLinkActive,
    StepUpDialogComponent,
    YearSelectComponent,
  ],
  templateUrl: './shell.component.html',
  styleUrl: './shell.component.scss',
})
export class ShellComponent implements OnInit {
  protected readonly session = inject(SessionService);
  protected readonly year = inject(CurrentYearService);
  private readonly keyring = inject(KeyringService);
  private readonly leave = inject(LeaveGuardService);
  private readonly router = inject(Router);

  ngOnInit(): void {
    void this.year.load().catch(() => undefined);
  }

  /** Without the key of the chosen year only the pages that work on every year can stay. */
  protected async onYearPicked(): Promise<void> {
    const everyYear = ['/anno', '/registro'].some((path) => this.router.url.startsWith(path));
    if (!this.keyring.unlocked() || everyYear) return;
    if ((await dataAccess(this.keyring, this.year)) !== 'ready') {
      await this.router.navigateByUrl('/attesa-chiavi');
    }
  }

  protected async logout(): Promise<void> {
    if (!(await this.leave.confirmLeave())) return;
    try {
      await this.session.logout();
    } finally {
      void this.session.startLogin('/dashboard');
    }
  }
}

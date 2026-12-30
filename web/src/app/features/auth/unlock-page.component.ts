import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';
import { Router } from '@angular/router';
import { safeReturnPath } from '../../core/session/browser-location';
import { KeyringService } from '../../core/session/keyring.service';
import { BrandComponent } from '../../shared/brand.component';
import { UnlockFormComponent } from '../../shared/unlock-form.component';

/**
 * `/sblocca`: the server session is alive but the keys are not in memory
 * (reload). The password unlocks them again.
 */
@Component({
  selector: 'app-unlock-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [BrandComponent, UnlockFormComponent],
  template: `
    <main class="page-center">
      <app-brand />
      <div class="card">
        <h1>Sblocca le chiavi</h1>
        <p>
          Per proteggere i dati le chiavi restano in memoria solo mentre lavori. Inserisci la
          password per riaprirle.
        </p>
        <app-unlock-form (unlocked)="goBack()" />
      </div>
    </main>
  `,
})
export class UnlockPageComponent {
  /** Page to go back to after unlocking (query parameter). */
  readonly return_to = input<string | undefined>();

  private readonly router = inject(Router);

  constructor() {
    // Reached with «Indietro» while the dialog of the inactivity was open:
    // from here on this page asks the password, not the dialog too.
    inject(KeyringService).lock();
  }

  protected goBack(): void {
    void this.router.navigateByUrl(safeReturnPath(this.return_to()));
  }
}

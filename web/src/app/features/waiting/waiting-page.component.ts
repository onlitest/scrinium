import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { publicKeyFingerprint, publicKeyFromPrivate } from '../../core/crypto';
import { dataAccess } from '../../core/session/guards';
import { KeyringService } from '../../core/session/keyring.service';
import { SessionService } from '../../core/session/session.service';
import { CurrentYearService } from '../../core/years/current-year.service';
import { CodeTextComponent } from '../../shared/code-text.component';
import { YearSelectComponent } from '../../shared/year-select.component';
import { BrandComponent } from '../../shared/brand.component';

/**
 * `/attesa-chiavi` (US-05, US-06): the account is active but a principal has
 * not delivered the registry key or the current year's key yet. The
 * fingerprint is computed from the private key in memory, never from the
 * public key the server returns. With more open years the user can pick another
 * one; with none, a teacher waits here for the principal to open it.
 */
@Component({
  selector: 'app-waiting-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [BrandComponent, CodeTextComponent, RouterLink, YearSelectComponent],
  template: `
    <main class="page-center">
      <app-brand />
      <section class="card">
        <h1>In attesa delle chiavi</h1>
        @if (years.noneOpen()) {
          <p>
            Nessun anno scolastico aperto. Rientra quando il dirigente avrà aperto il nuovo anno.
          </p>
        } @else {
          @if (years.openYears().length > 1) {
            <app-year-select class="field" (picked)="onYearPicked()" />
          }
          <p>
            Il tuo account è attivo, ma non hai ancora le chiavi per leggere i dati di quest'anno.
            Comunica questa impronta al dirigente: la confronterà e ti consegnerà le chiavi.
          </p>
          @if (fingerprint()) {
            <app-code-text [text]="fingerprint()" label="Impronta della tua chiave" />
          }
        }
        @if (session.isPrincipal()) {
          <p><a routerLink="/anno">Vai ad «Anno scolastico»</a></p>
        }
        <p><a routerLink="/account">Il tuo account</a></p>
        <div role="status">
          @if (message()) {
            <p>{{ message() }}</p>
          }
        </div>
        @if (error()) {
          <p class="alert" role="alert">{{ error() }}</p>
        }
        <div class="actions">
          <button class="btn" type="button" [disabled]="busy()" (click)="check()">
            Controlla di nuovo
          </button>
          <span class="spacer"></span>
          <button class="btn btn-quiet" type="button" (click)="logout()">
            Esci e richiudi le chiavi
          </button>
        </div>
      </section>
    </main>
  `,
})
export class WaitingPageComponent implements OnInit {
  private readonly keyring = inject(KeyringService);
  protected readonly years = inject(CurrentYearService);
  protected readonly session = inject(SessionService);
  private readonly router = inject(Router);

  protected readonly fingerprint = signal('');
  protected readonly message = signal('');
  protected readonly error = signal('');
  protected readonly busy = signal(false);

  async ngOnInit(): Promise<void> {
    if (!this.keyring.unlocked()) return;
    const publicKey = publicKeyFromPrivate(this.keyring.privateKey());
    this.fingerprint.set(await publicKeyFingerprint(publicKey));
  }

  protected async onYearPicked(): Promise<void> {
    this.message.set('');
    this.error.set('');
    if (!this.keyring.unlocked() || (await dataAccess(this.keyring, this.years)) === 'ready') {
      await this.router.navigateByUrl('/dashboard');
    }
  }

  protected async check(): Promise<void> {
    if (this.busy()) return;
    if (!this.keyring.unlocked()) {
      // Closed for inactivity: the guards ask for the password first.
      await this.router.navigateByUrl('/dashboard');
      return;
    }
    this.busy.set(true);
    this.message.set('');
    this.error.set('');
    try {
      // The year too: a new one may have been opened while waiting.
      await Promise.all([this.keyring.refresh(), this.years.load()]);
      const access = await dataAccess(this.keyring, this.years);
      if (access === 'waiting') this.message.set('Le chiavi non sono ancora arrivate.');
      else if (access === 'no-year' && !this.session.isPrincipal()) {
        this.message.set('Il nuovo anno non è ancora aperto.');
      } else await this.router.navigateByUrl('/dashboard');
    } catch {
      this.error.set('Controllo non riuscito: riprova tra poco.');
    } finally {
      this.busy.set(false);
    }
  }

  protected async logout(): Promise<void> {
    await this.session.logout().catch(() => undefined);
    void this.session.startLogin('/dashboard');
  }
}

import { ChangeDetectionStrategy, Component, computed, inject, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { itDate } from '../../../shared/date-time';
import { findTemplate } from '../../initiatives/templates/registry';
import { YearClosingStore } from './year-closing.store';

/** Step 1 «Che cosa viene distrutto». */
@Component({
  selector: 'app-consequences-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  template: `
    <h2>Che cosa viene distrutto</h2>
    @if (store.closing(); as closing) {
      <ul>
        @for (item of destroyed(); track item.name) {
          <li>{{ item.name }}: {{ item.count }}</li>
        }
      </ul>
      <p>
        Restano gli studenti, le classi e il registro. Nel registro si leggono ancora date, utenti,
        operazioni e causali, e lo si può sempre verificare. Le note e i dettagli delle operazioni
        non si potranno più leggere.
      </p>
      @if (closing.early) {
        <p class="alert" role="alert">
          L'anno finisce il {{ date(closing.school_year.ends_on) }}: se lo chiudi ora le credenziali
          smettono di esistere da subito.
        </p>
      }
      @if (!closing.registry_recovery_left) {
        <p class="alert" role="alert">
          Non c'è un altro anno aperto. Finché non ne apri uno non potrai fare backup né recuperare
          l'accesso con il foglio: se puoi, apri prima il nuovo anno.
        </p>
      }
      <p class="notice">Ricorda di disattivare le utenze anche sulla piattaforma IA.</p>
      @for (i of toWithdraw(); track i.id) {
        <p class="alert">
          Account da sospendere su {{ i.platform }}: {{ i.to_withdraw }}.
          <a [routerLink]="['/iniziative', i.id]">{{ i.name }}</a>
        </p>
      }
      @for (i of stillLive(); track i.id) {
        <p class="alert">
          Account ancora attivi su {{ i.platform }}: {{ i.exported_live }}.
          <a [routerLink]="['/iniziative', i.id]">{{ i.name }}</a>. Se non continua nel nuovo anno
          con gli stessi account, prima di chiudere imposta la scadenza a oggi: da domani puoi
          esportare il file per sospenderli.
        </p>
      }
    }
    <div class="actions">
      <span class="spacer"></span>
      <button class="btn btn-secondary" type="button" (click)="cancelled.emit()">Annulla</button>
      <button class="btn" type="button" (click)="store.next()">Avanti</button>
    </div>
  `,
})
export class ConsequencesStepComponent {
  readonly cancelled = output<void>();
  protected readonly store = inject(YearClosingStore);
  protected readonly date = itDate;

  /**
   * Initiatives with accounts on their platform: after the closing the file
   * that suspends them cannot be made any more (US-42).
   */
  private readonly onPlatform = computed(() =>
    (this.store.closing()?.initiatives ?? []).flatMap((i) => {
      const template = findTemplate(i.template_id);
      return template ? [{ ...i, platform: template.shortLabel }] : [];
    }),
  );
  protected readonly toWithdraw = computed(() =>
    this.onPlatform().filter((i) => i.to_withdraw > 0),
  );
  protected readonly stillLive = computed(() =>
    this.onPlatform().filter((i) => i.exported_live > 0),
  );

  protected readonly destroyed = computed(() => {
    const closing = this.store.closing();
    if (!closing) return [];
    return [
      { name: 'Credenziali e pseudonimi', count: closing.credentials },
      { name: 'Chiavi delle iniziative', count: closing.initiatives.length },
      { name: "Chiave dell'anno", count: 1 },
      { name: 'Chiave dei backup', count: 1 },
      { name: 'Chiave di recupero', count: 1 },
    ];
  });
}

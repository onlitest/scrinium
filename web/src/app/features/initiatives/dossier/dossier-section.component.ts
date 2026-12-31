import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';
import { ComplianceApi } from '../../../core/api';
import { RecordedPdfComponent } from '../../../shared/recorded-pdf.component';

/** «Fascicolo dell'iniziativa», principal only (US-39). */
@Component({
  selector: 'app-dossier-section',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RecordedPdfComponent],
  template: `
    <section aria-labelledby="ds-title">
      <h2 id="ds-title">Fascicolo dell'iniziativa</h2>
      <p>
        L'Allegato tecnico (§6) chiede di avere questi documenti prima di avviare l'iniziativa. Il
        PDF contiene l'elenco dei documenti da conservare, la checklist per il DS (§15.3), i docenti
        autorizzati e la checklist da trasmettere al fornitore dell'IA (§15.5). Scrinium compila ciò
        che può verificare; il resto lo completi e lo firmi tu, con il parere dell'RPD.
      </p>
      <app-recorded-pdf [create]="create" fallbackName="fascicolo.pdf"
        >Scarica il fascicolo</app-recorded-pdf
      >
    </section>
  `,
  styles: `
    section {
      max-width: 44rem;
      margin-top: 1.5rem;
    }
  `,
})
export class DossierSectionComponent {
  readonly initiativeId = input.required<string>();

  private readonly api = inject(ComplianceApi);
  protected readonly create = () => this.api.createDossier(this.initiativeId());
}

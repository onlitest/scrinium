import { ChangeDetectionStrategy, Component, inject, OnDestroy, signal } from '@angular/core';
import { AuditReaderService } from '../../core/audit/audit-reader.service';
import { Tab, TabsComponent } from '../../shared/tabs.component';
import { ConsultationsTabComponent } from './consultations-tab.component';
import { IntegrityTabComponent } from './integrity-tab.component';
import { OperationsTabComponent } from './operations-tab.component';

type TabId = 'consultazioni' | 'operazioni' | 'integrita';

/**
 * `/registro` (US-29, US-30, US-31). Principal only; it needs no data key, so
 * it also opens after the last year has been closed. A tab is built again each
 * time it is chosen, so that it shows what the others have just recorded.
 */
@Component({
  selector: 'app-register-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    TabsComponent,
    ConsultationsTabComponent,
    OperationsTabComponent,
    IntegrityTabComponent,
  ],
  template: `
    <h1>Registro</h1>
    <app-tabs
      label="Sezioni del registro"
      [tabs]="tabs"
      [selected]="tab()"
      (selectedChange)="tab.set($any($event))"
    />
    @for (t of tabs; track t.id) {
      <div
        class="panel"
        role="tabpanel"
        [id]="'panel-' + t.id"
        [attr.aria-labelledby]="'tab-' + t.id"
        [hidden]="t.id !== tab()"
      >
        @if (t.id === tab()) {
          @switch (t.id) {
            @case ('consultazioni') {
              <app-consultations-tab />
            }
            @case ('operazioni') {
              <app-operations-tab />
            }
            @case ('integrita') {
              <app-integrity-tab />
            }
          }
        }
      </div>
    }
  `,
  styles: `
    .panel {
      padding-top: 1rem;
    }
  `,
})
export class RegisterPageComponent implements OnDestroy {
  private readonly reader = inject(AuditReaderService);

  protected readonly tabs: readonly Tab<TabId>[] = [
    { id: 'consultazioni', label: 'Consultazioni' },
    { id: 'operazioni', label: 'Operazioni' },
    { id: 'integrita', label: 'Integrità' },
  ];
  protected readonly tab = signal<TabId>('consultazioni');

  ngOnDestroy(): void {
    this.reader.forget();
  }
}

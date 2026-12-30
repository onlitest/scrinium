import { NgTemplateOutlet } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  linkedSignal,
  OnDestroy,
  OnInit,
  signal,
} from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';
import { SessionService } from '../../core/session/session.service';
import { reloadOnYearChange } from '../../core/years/reload-on-year-change';
import { ConfirmDialogComponent, ConfirmRequest } from '../../shared/confirm-dialog.component';
import { PaginatorComponent } from '../../shared/paginator.component';
import { Tab, TabsComponent } from '../../shared/tabs.component';
import { StudentFiltersBarComponent } from '../students/student-filters-bar.component';
import { AuthorizationSectionComponent } from './authorization/authorization-section.component';
import { DossierSectionComponent } from './dossier/dossier-section.component';
import {
  ExportDialogComponent,
  NewPasswordDialogComponent,
  operationError,
  ReprintDialogComponent,
  RevokeDialogComponent,
} from './credential-dialogs.component';
import {
  accountsExport,
  type ExportChoices,
  exportLabel,
  withdrawalExport,
} from './export/export-choices';
import { GrantsSectionComponent } from './grants/grants-section.component';
import {
  CREDENTIAL_STATUS_LABELS,
  idFormatLabel,
  INITIATIVE_STATUS_LABELS,
  itDate,
} from './initiative-labels';
import { CredentialRow, ExportOutcome, InitiativeDetailStore } from './initiative-detail.store';
import { DeliveryItem } from './print/delivery-layout';
import { DeliverySheetComponent } from './print/delivery-sheet.component';
import { findTemplate } from './templates/registry';
import { GuideLinkComponent } from '../../shared/guide-link.component';
import { TableWrapDirective } from '../../shared/table-wrap.directive';

type TabId = 'studenti' | 'docenti' | 'verbale' | 'fascicolo';

const TABS: readonly Tab<TabId>[] = [
  { id: 'studenti', label: 'Studenti' },
  { id: 'docenti', label: 'Docenti' },
  { id: 'verbale', label: 'Verbale' },
  { id: 'fascicolo', label: 'Fascicolo' },
];

/** Which dialog is open on the page. */
type OpenDialog =
  | { kind: 'export'; choices: ExportChoices }
  | { kind: 'reprint'; rows: CredentialRow[] }
  | { kind: 'revoke'; row: CredentialRow }
  | { kind: 'confirm'; request: ConfirmRequest }
  | { kind: 'password'; studentName: string; password: string }
  | null;

/**
 * `/iniziative/:id`: an initiative with its students and credentials
 * (US-18, US-20 – US-25) and, for a principal, in three more tabs, its grants
 * (US-07), its authorization report (US-17) and its dossier (US-39). Decrypted
 * pseudonyms and passwords exist only while the slips preview or the «Nuova password» dialog is open.
 */
@Component({
  selector: 'app-initiative-detail',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [InitiativeDetailStore],
  imports: [
    TableWrapDirective,
    GuideLinkComponent,
    NgTemplateOutlet,
    TabsComponent,
    PaginatorComponent,
    StudentFiltersBarComponent,
    GrantsSectionComponent,
    AuthorizationSectionComponent,
    DossierSectionComponent,
    DeliverySheetComponent,
    ExportDialogComponent,
    ReprintDialogComponent,
    RevokeDialogComponent,
    ConfirmDialogComponent,
    NewPasswordDialogComponent,
  ],
  templateUrl: './initiative-detail.component.html',
  styleUrls: ['./initiatives.scss', './initiative-detail.component.scss'],
})
export class InitiativeDetailComponent implements OnInit, OnDestroy {
  /** Route parameter. */
  readonly id = input.required<string>();
  /** Query parameter: the open tab, `studenti` if missing or unknown. */
  readonly scheda = input<string>();

  protected readonly store = inject(InitiativeDetailStore);
  protected readonly session = inject(SessionService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);

  protected readonly statusLabels = INITIATIVE_STATUS_LABELS;
  protected readonly credentialLabels = CREDENTIAL_STATUS_LABELS;
  protected readonly formatLabel = idFormatLabel;
  protected readonly date = itDate;
  protected readonly describeError = operationError;

  protected readonly dialog = signal<OpenDialog>(null);
  /** Outcome of the last operation (`role="status"`). */
  protected readonly message = signal('');
  /** Failure of the last operation (`role="alert"`). */
  protected readonly error = signal('');
  protected readonly busy = signal(false);
  /** Decrypted slips while the preview is open. */
  protected readonly printItems = signal<DeliveryItem[] | null>(null);

  protected readonly tabs = TABS;
  protected readonly tab = computed<TabId>(
    () => TABS.find((tab) => tab.id === this.scheda())?.id ?? 'studenti',
  );
  /** Tabs opened so far. */
  protected readonly opened = linkedSignal<TabId, ReadonlySet<TabId>>({
    source: this.tab,
    computation: (tab, previous) => new Set([...(previous?.value ?? []), tab]),
  });

  protected readonly schoolName = computed(() => this.session.session()?.school.name ?? '');
  protected readonly template = computed(() => findTemplate(this.store.initiative()?.template_id));
  protected readonly platformGuide = computed(() => this.template()?.guide);
  protected readonly exportLabel = computed(() => exportLabel(this.template()));
  /** Exported accounts to suspend on the platform of the template (US-42). */
  protected readonly canWithdraw = computed(() => {
    const i = this.store.initiative();
    return (
      !!i &&
      !!this.template() &&
      (i.status === 'active' || i.status === 'expired') &&
      i.credential_counts.withdrawable > 0
    );
  });
  protected readonly editable = computed(() => {
    const s = this.store.initiative()?.status;
    return s === 'active' || s === 'suspended';
  });

  constructor() {
    // The initiative belongs to its year: another year has other initiatives.
    reloadOnYearChange(() => void this.router.navigateByUrl('/iniziative'));
  }

  ngOnInit(): void {
    void this.store.load(this.id());
  }

  ngOnDestroy(): void {
    this.printItems.set(null);
    this.dialog.set(null);
  }

  protected credentialLabel(row: CredentialRow): string {
    return row.credential ? this.credentialLabels[row.credential.status] : 'Nessuna';
  }

  protected selectTab(id: string): void {
    this.clearMessages();
    void this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { scheda: id === 'studenti' ? null : id },
      queryParamsHandling: 'merge',
      replaceUrl: true,
    });
  }

  protected edit(): void {
    void this.router.navigate(['/iniziative', this.id(), 'modifica']);
  }

  protected onToggle(row: CredentialRow, event: Event): void {
    this.store.toggle(row.studentId, (event.target as HTMLInputElement).checked);
  }

  protected onToggleAll(event: Event): void {
    this.store.toggleAllVisible((event.target as HTMLInputElement).checked);
  }

  protected openSuspend(): void {
    this.openConfirm({
      heading: "Sospendi l'iniziativa",
      text: 'Finché è sospesa nessuno può generare, consultare, esportare o stampare le sue credenziali.',
      confirmLabel: 'Sospendi',
      action: () => this.store.setSuspended(true),
      done: () =>
        this.message.set('Iniziativa sospesa. Sospendi le utenze anche sulla piattaforma IA.'),
    });
  }

  protected openResume(): void {
    this.openConfirm({
      heading: "Riattiva l'iniziativa",
      text: 'Le sue credenziali si potranno di nuovo generare, consultare, esportare e stampare.',
      confirmLabel: 'Riattiva',
      action: () => this.store.setSuspended(false),
      done: () =>
        this.message.set('Iniziativa riattivata. Riattiva le utenze anche sulla piattaforma IA.'),
    });
  }

  protected openGenerate(): void {
    let created = 0;
    this.openConfirm({
      heading: 'Genera le credenziali',
      text: `Studenti selezionati senza credenziale attiva: ${this.store.toGenerate().length}. Ognuno ne riceve una nuova.`,
      confirmLabel: 'Genera',
      action: async () => {
        created = await this.store.generate();
      },
      done: () => this.message.set(`Credenziali generate: ${created}`),
    });
  }

  protected openExport(): void {
    this.clearMessages();
    this.dialog.set({
      kind: 'export',
      choices: accountsExport(this.store.initiative()!, this.template()),
    });
  }

  protected openWithdrawal(): void {
    const template = this.template();
    if (!template) return;
    this.clearMessages();
    this.dialog.set({
      kind: 'export',
      choices: withdrawalExport(this.store.initiative()!, template),
    });
  }

  protected onExportClosed(choices: ExportChoices, outcome: ExportOutcome | null): void {
    this.dialog.set(null);
    if (outcome === 'invalid') {
      this.error.set('Il file non è stato salvato: il contenuto non è quello atteso.');
    } else if (outcome === 'saved' || outcome === 'empty') {
      this.message.set(choices[outcome]);
    }
  }

  protected startPrint(): void {
    const rows = this.store.toPrint();
    if (rows.length === 0) return;
    this.clearMessages();
    if (this.store.isReprint(rows)) {
      this.dialog.set({ kind: 'reprint', rows });
    } else {
      this.openConfirm({
        heading: 'Stampa i tagliandi',
        text: `Tagliandi: ${rows.length}. L'anteprima mostra in chiaro nomi utente IA e password.`,
        confirmLabel: 'Mostra i tagliandi',
        action: () => this.showSlips(rows, ''),
      });
    }
  }

  protected onReprintClosed(rows: CredentialRow[], note: string | null): void {
    this.dialog.set(null);
    if (note) void this.print(rows, note);
  }

  private async print(rows: CredentialRow[], note: string): Promise<void> {
    await this.perform(async () => {
      await this.showSlips(rows, note);
      return '';
    });
  }

  private async showSlips(rows: CredentialRow[], note: string): Promise<void> {
    this.printItems.set(null);
    this.printItems.set(await this.store.fetchPrint(rows, note));
  }

  protected closePreview(): void {
    this.printItems.set(null);
  }

  protected openNewPassword(row: CredentialRow): void {
    let password = '';
    this.openConfirm({
      heading: 'Crea una nuova password',
      text: `Studente: ${row.name}. La password attuale viene sostituita: andrà aggiornata anche sulla piattaforma IA.`,
      confirmLabel: 'Crea la password',
      action: async () => {
        password = await this.store.resetPassword(row);
      },
      done: () => this.dialog.set({ kind: 'password', studentName: row.name, password }),
    });
  }

  protected closePassword(): void {
    this.dialog.set(null);
  }

  protected openRevoke(row: CredentialRow): void {
    this.clearMessages();
    this.dialog.set({ kind: 'revoke', row });
  }

  protected onRevokeClosed(done: boolean): void {
    this.dialog.set(null);
    if (done)
      this.message.set("Credenziale revocata. Disattiva l'utenza anche sulla piattaforma IA.");
  }

  protected openReplace(row: CredentialRow): void {
    this.openConfirm({
      heading: 'Sostituisci la credenziale',
      text: `Studente: ${row.name}. La credenziale attuale viene revocata e ne viene creata una nuova, con un nuovo nome utente IA.`,
      confirmLabel: 'Sostituisci',
      action: () => this.store.replace(row),
      done: () =>
        this.message.set(
          'Nuova credenziale creata. Disattiva la vecchia utenza sulla piattaforma IA e crea la nuova.',
        ),
    });
  }

  private openConfirm(request: ConfirmRequest): void {
    this.clearMessages();
    this.dialog.set({ kind: 'confirm', request });
  }

  /** Runs an operation with busy state; shows its message or its error. */
  private async perform(operation: () => Promise<string>): Promise<void> {
    if (this.busy()) return;
    this.clearMessages();
    this.busy.set(true);
    try {
      this.message.set(await operation());
    } catch (error) {
      this.error.set(operationError(error) ?? '');
    } finally {
      this.busy.set(false);
    }
  }

  private clearMessages(): void {
    this.message.set('');
    this.error.set('');
  }
}

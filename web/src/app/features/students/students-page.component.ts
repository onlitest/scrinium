import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { ImportResult } from '../../core/api';
import { DownloadService } from '../../core/download/download.service';
import { SessionService } from '../../core/session/session.service';
import { PaginatorComponent } from '../../shared/paginator.component';
import { SplitButtonComponent } from '../../shared/split-button.component';
import { CleanupDialogComponent } from './cleanup/cleanup-dialog.component';
import {
  ImportDialogComponent,
  downloadTemplate,
  importResultMessage,
  IMPORT_TEMPLATE_URL,
} from './import-dialog.component';
import { StudentDialogComponent } from './student-dialog.component';
import { StudentFiltersBarComponent } from './student-filters-bar.component';
import { StudentsStore } from './students.store';
import { StudentsTableComponent } from './students-table.component';
import { GuideLinkComponent } from '../../shared/guide-link.component';

/** Which dialog is open on the page. */
type OpenDialog = { kind: 'student' | 'import' | 'cleanup' } | null;

/** `/studenti`: students and classes of the current year (US-13, US-14, US-15). */
@Component({
  selector: 'app-students-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [StudentsStore],
  imports: [
    GuideLinkComponent,
    PaginatorComponent,
    SplitButtonComponent,
    StudentFiltersBarComponent,
    StudentsTableComponent,
    StudentDialogComponent,
    ImportDialogComponent,
    CleanupDialogComponent,
  ],
  templateUrl: './students-page.component.html',
  styleUrl: './students-page.component.scss',
})
export class StudentsPageComponent implements OnInit {
  protected readonly store = inject(StudentsStore);
  protected readonly session = inject(SessionService);
  private readonly downloads = inject(DownloadService);
  protected readonly templateUrl = IMPORT_TEMPLATE_URL;
  /** Error of the last template download, shown above the list. */
  protected readonly downloadError = signal('');
  protected readonly dialog = signal<OpenDialog>(null);
  /** Outcome of the last Excel import or cleanup, shown above the list. */
  protected readonly notice = signal('');

  protected readonly countHeading = computed(() => {
    const n = this.store.visibleRows().length;
    return `${this.store.filtersActive() ? 'Studenti filtrati' : 'Tutti gli studenti'} · ${n}`;
  });

  ngOnInit(): void {
    void this.store.load();
  }

  /** Saves the template natively in the desktop app; the browser follows the link. */
  protected async onTemplateClick(event: MouseEvent): Promise<void> {
    this.downloadError.set('');
    this.downloadError.set(await downloadTemplate(this.downloads, event));
  }

  protected openStudent(): void {
    this.dialog.set({ kind: 'student' });
  }

  protected openImport(): void {
    this.notice.set('');
    this.dialog.set({ kind: 'import' });
  }

  protected openCleanup(): void {
    this.notice.set('');
    this.dialog.set({ kind: 'cleanup' });
  }

  protected onCleanupClosed(message: string | null): void {
    this.notice.set(message ?? '');
    this.closeDialog();
  }

  protected onImportClosed(result: ImportResult | null): void {
    if (result) this.notice.set(importResultMessage(result));
    this.closeDialog();
  }

  protected closeDialog(): void {
    this.dialog.set(null);
  }
}

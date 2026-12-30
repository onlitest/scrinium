import { inject, Injectable, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { SchoolYear, SchoolYearsApi, User, UsersApi } from '../../core/api';
import { CurrentYearService } from '../../core/years/current-year.service';

/** What the filters of the register offer: every year, open or not, and every account. */
@Injectable()
export class RegisterListsService {
  private readonly yearsApi = inject(SchoolYearsApi);
  private readonly usersApi = inject(UsersApi);
  private readonly currentYear = inject(CurrentYearService);

  /** Newest first. */
  readonly years = signal<SchoolYear[]>([]);
  readonly users = signal<User[]>([]);

  async load(): Promise<void> {
    const [years, users] = await Promise.all([
      firstValueFrom(this.yearsApi.list()),
      firstValueFrom(this.usersApi.list()),
      this.currentYear.ensure(),
    ]);
    this.years.set(years);
    this.users.set(
      users.sort((a, b) =>
        `${a.last_name} ${a.first_name}`.localeCompare(`${b.last_name} ${b.first_name}`, 'it'),
      ),
    );
  }

  /** The year the user works on, or the newest if none is open. */
  startYear(): SchoolYear | null {
    return this.currentYear.year() ?? this.years()[0] ?? null;
  }
}

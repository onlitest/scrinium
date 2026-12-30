import { Routes } from '@angular/router';
import { leaveGuard } from './core/leave/leave-guard.service';
import {
  accessKeysGuard,
  appGuard,
  principalGuard,
  restoreGuard,
  setupGuard,
  unlockGuard,
  waitingGuard,
  WITHOUT_KEYS,
  WITHOUT_YEAR_KEY,
} from './core/session/guards';

/** Routes of the SPA (spec fetta-1 §6 «Instradamento»). Paths are Italian. */
export const routes: Routes = [
  {
    path: 'primo-avvio',
    title: 'Primo avvio · Scrinium',
    canActivate: [setupGuard],
    canDeactivate: [leaveGuard],
    loadComponent: () =>
      import('./features/setup/setup-wizard.component').then((m) => m.SetupWizardComponent),
  },
  {
    path: 'login',
    title: 'Accedi · Scrinium',
    loadComponent: () =>
      import('./features/auth/login-page.component').then((m) => m.LoginPageComponent),
  },
  {
    path: 'attiva',
    title: 'Attiva il tuo account · Scrinium',
    loadComponent: () =>
      import('./features/activation/activation-page.component').then(
        (m) => m.ActivationPageComponent,
      ),
  },
  {
    path: 'ripristino',
    title: 'Ripristina un backup · Scrinium',
    canActivate: [restoreGuard],
    loadComponent: () =>
      import('./features/restore/restore-page.component').then((m) => m.RestorePageComponent),
  },
  {
    path: 'recupero',
    title: 'Recupera l’accesso · Scrinium',
    loadComponent: () =>
      import('./features/recovery/recovery-page.component').then((m) => m.RecoveryPageComponent),
  },
  {
    path: 'login-error',
    title: 'Accesso non riuscito · Scrinium',
    loadComponent: () =>
      import('./features/auth/login-error-page.component').then((m) => m.LoginErrorPageComponent),
  },
  {
    path: 'sblocca',
    title: 'Sblocca le chiavi · Scrinium',
    canActivate: [unlockGuard],
    loadComponent: () =>
      import('./features/auth/unlock-page.component').then((m) => m.UnlockPageComponent),
  },
  {
    path: 'attesa-chiavi',
    title: 'In attesa delle chiavi · Scrinium',
    canActivate: [appGuard, waitingGuard],
    loadComponent: () =>
      import('./features/waiting/waiting-page.component').then((m) => m.WaitingPageComponent),
  },
  {
    path: '',
    canActivateChild: [appGuard, accessKeysGuard],
    loadComponent: () => import('./features/shell/shell.component').then((m) => m.ShellComponent),
    children: [
      { path: '', pathMatch: 'full', redirectTo: 'dashboard' },
      {
        path: 'dashboard',
        title: 'Dashboard · Scrinium',
        loadComponent: () =>
          import('./features/dashboard/dashboard.component').then((m) => m.DashboardComponent),
      },
      {
        path: 'studenti',
        title: 'Studenti e classi · Scrinium',
        loadComponent: () =>
          import('./features/students/students-page.component').then(
            (m) => m.StudentsPageComponent,
          ),
      },
      {
        path: 'studenti/:id',
        title: 'Scheda dello studente · Scrinium',
        loadComponent: () =>
          import('./features/students/student-page.component').then((m) => m.StudentPageComponent),
      },
      {
        path: 'iniziative',
        title: 'Iniziative IA · Scrinium',
        loadComponent: () =>
          import('./features/initiatives/initiatives-list.component').then(
            (m) => m.InitiativesListComponent,
          ),
      },
      {
        path: 'iniziative/nuova',
        title: 'Nuova iniziativa · Scrinium',
        canActivate: [principalGuard('/iniziative')],
        loadComponent: () =>
          import('./features/initiatives/initiative-form.component').then(
            (m) => m.InitiativeFormComponent,
          ),
      },
      {
        path: 'iniziative/:id',
        title: 'Iniziativa IA · Scrinium',
        loadComponent: () =>
          import('./features/initiatives/initiative-detail.component').then(
            (m) => m.InitiativeDetailComponent,
          ),
      },
      {
        path: 'iniziative/:id/modifica',
        title: 'Modifica iniziativa · Scrinium',
        canActivate: [principalGuard('/iniziative')],
        loadComponent: () =>
          import('./features/initiatives/initiative-form.component').then(
            (m) => m.InitiativeFormComponent,
          ),
      },
      {
        path: 'ricerca',
        title: 'Ricerca pseudonimo · Scrinium',
        loadComponent: () =>
          import('./features/lookup/lookup-page.component').then((m) => m.LookupPageComponent),
      },
      {
        path: 'account',
        title: 'Il tuo account · Scrinium',
        data: WITHOUT_KEYS,
        loadComponent: () =>
          import('./features/account/account-page.component').then((m) => m.AccountPageComponent),
      },
      {
        path: 'informazioni',
        title: 'Informazioni · Scrinium',
        data: WITHOUT_KEYS,
        loadComponent: () =>
          import('./features/about/about-page.component').then((m) => m.AboutPageComponent),
      },
      {
        path: 'utenti',
        title: 'Utenti · Scrinium',
        canActivate: [principalGuard('/dashboard')],
        loadComponent: () =>
          import('./features/teachers/teachers-page.component').then(
            (m) => m.TeachersPageComponent,
          ),
      },
      {
        path: 'utenti/:id',
        title: "Scheda dell'utente · Scrinium",
        canActivate: [principalGuard('/dashboard')],
        loadComponent: () =>
          import('./features/teachers/teacher-page.component').then((m) => m.TeacherPageComponent),
      },
      {
        path: 'registro',
        title: 'Registro · Scrinium',
        data: WITHOUT_YEAR_KEY,
        canActivate: [principalGuard('/dashboard')],
        loadComponent: () =>
          import('./features/register/register-page.component').then(
            (m) => m.RegisterPageComponent,
          ),
      },
      {
        path: 'anno',
        title: 'Anno scolastico · Scrinium',
        canDeactivate: [leaveGuard],
        data: WITHOUT_YEAR_KEY,
        canActivate: [principalGuard('/dashboard')],
        loadComponent: () =>
          import('./features/year/year-page.component').then((m) => m.YearPageComponent),
      },
      {
        path: 'anno/:id/chiudi',
        title: "Chiudi l'anno scolastico · Scrinium",
        data: WITHOUT_YEAR_KEY,
        canActivate: [principalGuard('/dashboard')],
        loadComponent: () =>
          import('./features/year/closing/closing-page.component').then(
            (m) => m.ClosingPageComponent,
          ),
      },
      {
        path: 'backup',
        title: 'Backup e chiavi · Scrinium',
        canDeactivate: [leaveGuard],
        canActivate: [principalGuard('/dashboard')],
        loadComponent: () =>
          import('./features/backup/backup-page.component').then((m) => m.BackupPageComponent),
      },
    ],
  },
  { path: '**', redirectTo: '' },
];

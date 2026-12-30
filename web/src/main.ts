import { bootstrapApplication } from '@angular/platform-browser';
import { appConfig } from './app/app.config';
import { App } from './app/app';
import { installDesktopBridge } from './app/core/desktop/desktop-bridge';

// The desktop bridge must be in place before the app's services are created.
installDesktopBridge(window)
  .catch(() => false)
  .then(() => bootstrapApplication(App, appConfig))
  .catch((err) => console.error(err));

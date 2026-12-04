import { defineConfig, devices } from '@playwright/test';

// Checks the built site in Chromium, Firefox and WebKit (Safari's engine), on
// desktop and phone. Build first with SITE_BASE=/gamepanel; SITE_DIR points
// at another folder (CI uses the assembled Pages folder, docs included).
const port = 4600;

export default defineConfig({
  testDir: 'tests',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  // One browser at a time locally, to keep memory use down.
  workers: process.env.CI ? 2 : 1,
  reporter: process.env.CI ? [['github'], ['html', { open: 'never' }]] : 'list',
  use: { baseURL: `http://127.0.0.1:${port}/gamepanel/`, trace: 'retain-on-failure' },
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } } },
    { name: 'firefox', use: { ...devices['Desktop Firefox'], viewport: { width: 1440, height: 900 } } },
    { name: 'webkit', use: { ...devices['Desktop Safari'], viewport: { width: 1440, height: 900 } } },
    { name: 'phone-chromium', use: { ...devices['Pixel 7'] } },
    { name: 'phone-webkit', use: { ...devices['iPhone 15'] } },
  ],
  webServer: {
    command: `node scripts/serve.mjs ${process.env.SITE_DIR ?? 'dist'} ${port} /gamepanel/`,
    url: `http://127.0.0.1:${port}/gamepanel/`,
    reuseExistingServer: !process.env.CI,
  },
});

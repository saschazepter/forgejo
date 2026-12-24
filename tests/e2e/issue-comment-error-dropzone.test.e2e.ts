// Copyright 2025 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

// @watch start
// web_src/js/features/common-global.js
// web_src/js/features/comp/Paste.js
// web_src/js/features/repo-issue.js
// web_src/js/features/repo-legacy.js
// @watch end

import {expect} from '@playwright/test';
import {test} from './utils_e2e.ts';
import {dropImage} from './shared/image.ts';

test.use({user: 'user2'});

test('Drop size-exceeding image in dropzone', async ({page}) => {
  await page.goto('/user2/repo1/issues/new');

  const dropzone = page.locator('.dropzone');
  await expect(dropzone.locator('.files')).toHaveCount(1);
  await dropImage(page, dropzone);

  const toast = page.locator('.toastify.on');
  await expect(toast).toHaveCount(1);
  await expect(toast.locator('.toast-body')).toBeVisible();
  await expect(toast.locator('.toast-body')).toHaveText('File size (0 MB) exceeds the maximum size of (0 MB).');
});

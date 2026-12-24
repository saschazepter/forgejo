// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

import {type Locator, type Page} from '@playwright/test';

const IMAGE_DATA = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAACAAAAAgCAYAAABzenr0AAAAAXNSR0IB2cksfwAAAARnQU1BAACxjwv8YQUAAAAgY0hSTQAAeiYAAICEAAD6AAAAgOgAAHUwAADqYAAAOpgAABdwnLpRPAAAA3BJREFUWMO91l2I1FUYx/HPMzP7opKZFhUmYoVJpZkpuVIZa0GyQRAJIhbmakEXmRddBElSdxGVgUiuQQR2E0aE4JVlgRDb4tsKQWKKmlgpm666bzNzuthRx80ddHbWB/4X/8N5eL7nefmdE2po64l1r1kZySvCFMn+fPJB/RZ7hvOJWgIUV9sQ4c3ytZQMFFmca7PzWj65agL1rzQrl7NU0ox7MBbZCOMhsTUlu4I1ER7OJJswfcQZuLjK5MbwifBSDOObkuPvt5m6ntTfanZd1l7o6TV57FdODt2fud7gAys91pjRHmFJVAZvXLFCPWTCraWMpEKjvqoz0PuqafU57RFuv+q0JMkJ4W9Jg/BQEIlfJLuF5cGdKWnPtHm8qh5YT9TX+TpcCZ7ol3zU22djeVoLq6wRPo4wX5hfKsmZfLKq6inIr/ZiNmwrq3FPMVmc2+Kna5aq1ZPZrJclU7CvJ2wYt9mpqgGKq22P0HL5P3kj22ZTrUa3YhMeXaFBWFR2+lN7Q1sttaNiD9xVb3LQWLb049zN8pV89jCjjiWYggNn+fIJzlcFkC2646ocxfC1hAMsC74oh57A2l95Zh5HbnwKkuyQlQJ8Tq6JhRma06ASjkmMyfAcconDQQeex72NbMazI5biYkGmk9fxXnB3eReXdfO/fcyZy7l9tOTYjuYOxs/lXNUAxQGOfu+F4L7KSdN1KVDijxJcJsME1QIU8xzdTu+ZysFLwaZ18mHih+CdEsjJORy74TG8ZKd20/PP/076S2J5nundTOxmYuLbEsTbGXYET5W2v1WVDkDvabp+H5IR1m1jwUy2zuZQE11NdP3G0kH1dgQD6Ei0zOSbqkRioNWCE9Olg658nWy83tfRiJUwX5DpLqtcZAyc593rBEgjBrhw3KRC75X/htsca6KrllJcEaDvtIlXKeNYZ9XYKgKkwuDL5vLmzKAS3jSAm2EVAQoXB990l5uyxy21Bhh2VPbxSF3YnZJxZeIjsXYWn446QCftwTwZ3bkx9qY+Uwt5UxP9Azw4h8OjVoIOJgXzoFjUMuOChX/lPYA/g/oczaPaAzkaymT3HOyiP9FTSlvDzSjBoeD+xMHEZ8HTwbJEKvDobPaPKsABFmXYgboht+CGmRVut5qN4Sx2Fplf5DscSfxcoHUba2s5hv8Bo0kfzScU5rkAAAAASUVORK5CYII=';

export async function pasteImage(el: Locator) {
  await el.evaluate(async (el, data) => {
    // eslint-disable-next-line no-restricted-syntax
    const response = await fetch(data);
    const blob = await response.blob();

    el.focus();

    let pasteEvent = new Event('paste', {bubbles: true, cancelable: true});
    pasteEvent = Object.assign(pasteEvent, {
      clipboardData: {
        items: [
          {
            kind: 'file',
            type: 'image/png',
            getAsFile() {
              return new File([blob], 'foo.png', {type: blob.type});
            },
          },
        ],
      },
    });

    el.dispatchEvent(pasteEvent);
  }, IMAGE_DATA);
}

export async function dropImage(page: Page, dropzone: Locator) {
  const dataTransfer = await page.evaluateHandle(async (data) => {
    const transfer = new DataTransfer();
    // eslint-disable-next-line no-restricted-syntax
    const response = await fetch(data);
    const blob = await response.blob();
    transfer.items.add(new File([blob], 'foo.png', {type: 'image/png'}));
    return transfer;
  }, IMAGE_DATA);
  dropzone.dispatchEvent('drop', {dataTransfer});
}

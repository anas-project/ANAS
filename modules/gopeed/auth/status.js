'use strict';

// Cold-start page: one explicit same-origin wake request, then a reload into
// the official UI. No timer, retry loop, stored credential or user selector.
(() => {
  const status = document.getElementById('status');
  const message = key => {
    const node = document.querySelector('#messages [data-state="' + key + '"]');
    if (node) status.textContent = node.textContent;
  };
  fetch('/_anas/wake', {method: 'POST', credentials: 'same-origin', cache: 'no-store', redirect: 'error'})
    .then(response => {
      const state = response.headers.get('X-ANAS-Download-State');
      if (response.status === 204) { location.replace('/'); return; }
      if (response.status === 401) { location.replace('/oidc/login'); return; }
      if (response.status === 403 && state === 'resume_required') { location.replace('/_anas/recovery'); return; }
      message(state === 'capacity_full' || state === 'space_low' ? state : 'unavailable');
    })
    .catch(() => message('unavailable'));
})();

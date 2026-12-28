// This guide uses the visitor's selections only. Device checks stay in the Windows app.
const card = document.getElementById('card');
const capacity = document.getElementById('capacity');
const results = ['general', 'original', 'automatic', 'unsupported'];

function explainMode() {
  const model = card.value;
  const size = capacity.value;
  const original = model === 'RTX 3090 Ti';
  const excluded = model === 'laptop' || model === 'other';
  capacity.disabled = excluded;
  let reason = '';
  if (excluded) {
    reason = 'This build recognises only the listed desktop GeForce RTX 30 and 40 series models.';
  } else if (size === 'outside') {
    reason = 'This build needs 8 to 24 GB of dedicated video memory. Shared system memory does not count.';
  } else if (original && size === 'standard') {
    reason = 'The original RTX 3090 Ti mode requires 24 GB of dedicated video memory.';
  }

  let result = 'general';
  if (reason) result = 'unsupported';
  else if (model && size) result = original ? 'original' : 'automatic';
  document.getElementById('selected-model').textContent = result === 'automatic' ? model : '';
  document.getElementById('reason').textContent = reason;
  for (const id of results) document.getElementById(id).hidden = id !== result;
  document.getElementById('condition').hidden = Boolean(reason);
}

document.getElementById('selection').hidden = false;
card.addEventListener('change', explainMode);
capacity.addEventListener('change', explainMode);
explainMode();

// Follow direct links to answers even if their disclosure is currently closed.
function revealAnswer(hash) {
  const answer = document.getElementById(hash.slice(1));
  if (answer instanceof HTMLDetailsElement) answer.open = true;
}
window.addEventListener('hashchange', () => revealAnswer(location.hash));
for (const link of document.querySelectorAll('a[href^="#"]')) {
  link.addEventListener('click', () => revealAnswer(link.hash));
}
revealAnswer(location.hash);

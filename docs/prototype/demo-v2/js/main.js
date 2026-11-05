/* Stackstead demo v2: start-up. */
(function () {
  // Generic switch: flips its own look. Real settings would save through the action layer.
  B.actions.toggle = function (el) {
    const on = el.getAttribute('aria-checked') !== 'true';
    el.setAttribute('aria-checked', on);
    el.className = el.className.replace(on ? /bg-zinc-300 dark:bg-zinc-700/ : /bg-zinc-900 dark:bg-zinc-100/, on ? 'bg-zinc-900 dark:bg-zinc-100' : 'bg-zinc-300 dark:bg-zinc-700');
    const knob = el.firstElementChild;
    knob.className = knob.className.replace(on ? 'translate-x-0.5' : 'translate-x-[18px]', on ? 'translate-x-[18px]' : 'translate-x-0.5');
  };
  if (!location.hash) location.hash = '#/home';
  B.render();
})();

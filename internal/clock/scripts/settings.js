(function () {
  'use strict';
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape') history.back(); });
  var iconMode = document.getElementById('settings-icon-mode');
  var iconDeps = document.getElementById('icon-auto-settings');
  if (iconMode && iconDeps) {
    iconMode.addEventListener('change', function () { iconDeps.hidden = !iconMode.checked; });
  }
  var settingsForm = document.querySelector('.setting-group-container form');
  if (settingsForm) {
    var sectionHeads = Array.prototype.slice.call(settingsForm.querySelectorAll('h2'));
    if (sectionHeads.length > 1) {
      var zh = (document.documentElement.lang || '').indexOf('zh') === 0;
      var bar = document.createElement('div');
      bar.className = 'settings-quickbar';
      var searchInput = document.createElement('input');
      searchInput.type = 'search';
      searchInput.className = 'settings-quickbar-search';
      searchInput.placeholder = zh ? '搜索设置…' : 'Search settings…';
      searchInput.setAttribute('aria-label', zh ? '搜索设置' : 'Search settings');
      searchInput.addEventListener('keydown', function (e) { if (e.key === 'Enter') e.preventDefault(); });
      bar.appendChild(searchInput);
      var chipBox = document.createElement('div');
      chipBox.className = 'settings-quickbar-chips';
      sectionHeads.forEach(function (h2, index) {
        if (!h2.id) h2.id = 'settings-section-' + index;
        var chip = document.createElement('button');
        chip.type = 'button';
        chip.className = 'settings-quickbar-chip';
        chip.textContent = h2.textContent;
        chip.addEventListener('click', function () {
          var all = chipBox.children;
          for (var c = 0; c < all.length; c++) all[c].classList.remove('active');
          chip.classList.add('active');
          h2.scrollIntoView({ behavior: 'smooth', block: 'start' });
        });
        chip.dataset.target = h2.id;
        chipBox.appendChild(chip);
      });
      bar.appendChild(chipBox);
      settingsForm.insertBefore(bar, settingsForm.firstChild);

      var ordered = Array.prototype.slice.call(settingsForm.querySelectorAll('h2, .form-group'));
      var sectionGroups = new Map();
      var currentHead = null;
      ordered.forEach(function (el) {
        if (el.tagName === 'H2') {
          currentHead = el;
          if (!sectionGroups.has(el)) sectionGroups.set(el, []);
        } else if (currentHead) {
          sectionGroups.get(currentHead).push(el);
        }
      });

      searchInput.addEventListener('input', function () {
        var q = searchInput.value.trim().toLowerCase();
        ordered.forEach(function (el) {
          if (el.tagName === 'H2') return;
          if (!q) { el.classList.remove('quickbar-hidden'); return; }
          el.classList.toggle('quickbar-hidden', el.textContent.toLowerCase().indexOf(q) === -1);
        });
        sectionHeads.forEach(function (h2) {
          if (!q) { h2.classList.remove('quickbar-hidden'); return; }
          var any = (sectionGroups.get(h2) || []).some(function (g) { return !g.classList.contains('quickbar-hidden'); });
          h2.classList.toggle('quickbar-hidden', !any);
        });
      });

      var spyTicking = false;
      function spy() {
        spyTicking = false;
        var line = window.scrollY + window.innerHeight * 0.35;
        var active = sectionHeads[0];
        sectionHeads.forEach(function (h2) {
          if (h2.getBoundingClientRect().top + window.scrollY <= line) active = h2;
        });
        if (window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 4) {
          active = sectionHeads[sectionHeads.length - 1];
        }
        var chips = chipBox.children;
        for (var i = 0; i < chips.length; i++) {
          chips[i].classList.toggle('active', chips[i].dataset.target === active.id);
        }
      }
      window.addEventListener('scroll', function () {
        if (!spyTicking) { spyTicking = true; requestAnimationFrame(spy); }
      }, { passive: true });
      spy();
    }
  }
  var show = document.getElementById('settings-show-datetime');
  var group = document.getElementById('clock-settings');
  var mode = document.getElementById('clock-mode');
  var zone = document.getElementById('clock-zone');
  var custom = document.getElementById('clock-custom');
  var preview = document.getElementById('clock-preview');
  if (!show || !group || !mode || !zone || !custom || !preview) return;
  var zones = ['UTC','Asia/Shanghai','Asia/Hong_Kong','Asia/Tokyo','Asia/Singapore','Asia/Kolkata','Asia/Kathmandu','Europe/London','Europe/Berlin','America/New_York','America/Los_Angeles','Australia/Sydney','Pacific/Auckland'];
  if (typeof Intl !== 'undefined' && typeof Intl.supportedValuesOf === 'function') {
    try { zones = ['UTC'].concat(Intl.supportedValuesOf('timeZone')); } catch (_) { /* common suggestions remain available */ }
  }
  var list = document.getElementById('clock-zones');
  zones.forEach(function (name) { var option = document.createElement('option'); option.value = name; list.appendChild(option); });
  function update() {
    group.hidden = show.value !== '1';
    custom.hidden = mode.value !== 'custom';
    zone.required = !group.hidden && mode.value === 'custom';
    var timezone = mode.value === 'custom' ? zone.value : mode.value === 'server' ? preview.dataset.serverZone : undefined;
    try {
      preview.textContent = new Intl.DateTimeFormat(preview.dataset.locale === 'zh' ? 'zh-CN' : 'en-US', {
        timeZone: timezone, year: 'numeric', month: '2-digit', day: '2-digit',
        weekday: 'long', hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23'
      }).format(new Date());
    } catch (_) { preview.textContent = preview.dataset.error; }
  }
  show.addEventListener('change', update);
  mode.addEventListener('change', update);
  zone.addEventListener('input', update);
  update();
}());

(function () {
  'use strict';
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape') history.back(); });
  var iconMode = document.getElementById('settings-icon-mode');
  var iconDeps = document.getElementById('icon-auto-settings');
  if (iconMode && iconDeps) {
    iconMode.addEventListener('change', function () { iconDeps.hidden = !iconMode.checked; });
  }
  // 时钟预览与时区候选：show/clock-settings 跨页联动已随结构调整移除
  // （show-datetime 在基础页、时钟设置在高级页，无法同页联动），
  // 其余逻辑（时区候选、custom 显隐、实时预览）在本页生效。
  var mode = document.getElementById('clock-mode');
  var zone = document.getElementById('clock-zone');
  var custom = document.getElementById('clock-custom');
  var preview = document.getElementById('clock-preview');
  if (!mode || !zone || !custom || !preview) return;
  var zones = ['UTC','Asia/Shanghai','Asia/Hong_Kong','Asia/Tokyo','Asia/Singapore','Asia/Kolkata','Asia/Kathmandu','Europe/London','Europe/Berlin','America/New_York','America/Los_Angeles','Australia/Sydney','Pacific/Auckland'];
  if (typeof Intl !== 'undefined' && typeof Intl.supportedValuesOf === 'function') {
    try { zones = ['UTC'].concat(Intl.supportedValuesOf('timeZone')); } catch (_) { /* common suggestions remain available */ }
  }
  var list = document.getElementById('clock-zones');
  zones.forEach(function (name) { var option = document.createElement('option'); option.value = name; list.appendChild(option); });
  function update() {
    custom.hidden = mode.value !== 'custom';
    var timezone = mode.value === 'custom' ? zone.value : mode.value === 'server' ? preview.dataset.serverZone : undefined;
    try {
      preview.textContent = new Intl.DateTimeFormat(preview.dataset.locale === 'zh' ? 'zh-CN' : 'en-US', {
        timeZone: timezone, year: 'numeric', month: '2-digit', day: '2-digit',
        weekday: 'long', hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23'
      }).format(new Date());
    } catch (_) { preview.textContent = preview.dataset.error; }
  }
  mode.addEventListener('change', update);
  zone.addEventListener('input', update);
  update();
}());

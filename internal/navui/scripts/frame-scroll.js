(function () {
  'use strict';
  // PageFrame 布局下滚动发生在内部 .page-scroller，window 不再滚动。
  // Chromium 原生键盘滚动只覆盖鼠标悬停链条命中的滚动容器；鼠标不在
  // 面板上方（纯键盘操作）时按键会失效，这里把滚动键委托给面板。
  // 交互控件（输入框/按钮/下拉等）上的按键不干预，保持原生语义。
  function editingTarget(el) {
    if (!el) return false;
    var tag = el.tagName;
    return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || tag === 'BUTTON' || el.isContentEditable;
  }
  document.addEventListener('keydown', function (e) {
    if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey) return;
    if (editingTarget(e.target)) return;
    var sc = document.querySelector('.page-scroller');
    if (!sc || sc.scrollHeight <= sc.clientHeight + 1) return;
    var page = sc.clientHeight * 0.9;
    var handled = true;
    switch (e.key) {
      case ' ':
      case 'PageDown':
        sc.scrollTop += page;
        break;
      case 'PageUp':
        sc.scrollTop -= page;
        break;
      case 'Home':
        sc.scrollTop = 0;
        break;
      case 'End':
        sc.scrollTop = sc.scrollHeight;
        break;
      case 'ArrowDown':
        sc.scrollTop += 40;
        break;
      case 'ArrowUp':
        sc.scrollTop -= 40;
        break;
      default:
        handled = false;
    }
    // preventDefault 同时抑制 Chromium 的原生滚动，避免悬停场景双重滚动。
    if (handled) e.preventDefault();
  });
})();

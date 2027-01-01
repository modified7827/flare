(function () {
  'use strict';
  var input = document.getElementById('search');
  if (!input) return;
  function editingTarget(target) {
    if (!target) return false;
    var tag = target.tagName;
    return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable;
  }
  document.addEventListener('keydown', function (event) {
    if (event.defaultPrevented) return;
    if ((event.ctrlKey || event.metaKey) && !event.altKey && event.key === 'f') {
      // 焦点已在搜索框时不拦截，交给浏览器原生查找。
      if (document.activeElement === input) return;
      event.preventDefault();
      input.focus();
      input.select();
      return;
    }
    if (event.key === '/' && !event.ctrlKey && !event.metaKey && !event.altKey && !editingTarget(event.target)) {
      event.preventDefault();
      input.focus();
    }
  });
})();

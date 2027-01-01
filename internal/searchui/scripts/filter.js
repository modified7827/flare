(function () {
  'use strict';
  var input = document.getElementById('search');
  if (!input) return;
  var composing = false, composingUntil = 0, timer = null;
  // 应用/书签条目及其文本提取器；只切换 hidden，不重建 DOM，
  // 输入框本身不被触碰，中文输入法 composition 不会因过滤中断。
  function entries() {
    var items = [];
    document.querySelectorAll('.app-container').forEach(function (box) {
      var title = box.querySelector('.app-title'), desc = box.querySelector('.app-desc');
      items.push({ node: box, text: ((title ? title.textContent : '') + ' ' + (desc ? desc.textContent : '')).toLowerCase() });
    });
    document.querySelectorAll('a.bookmark').forEach(function (link) {
      var li = link.closest('li');
      if (!li) return;
      var name = link.querySelector('.bookmark-name'), url = link.querySelector('.bookmark-url');
      items.push({ node: li, text: ((name ? name.textContent : '') + ' ' + (url ? url.textContent : '')).toLowerCase() });
    });
    return items;
  }
  function applyFilter() {
    var query = input.value.trim().toLowerCase();
    var items = entries();
    items.forEach(function (item) {
      item.node.hidden = query !== '' && item.text.indexOf(query) === -1;
    });
    // 分组容器：组内无可见条目时整体隐藏；有匹配时展开折叠组并记住原状态。
    document.querySelectorAll('.bookmark-group-container').forEach(function (group) {
      // 统计卡片（常用/最近添加）不参与搜索过滤：查询激活时整体隐藏，
      // 避免与分组内相同条目重复出现、重复占用键盘焦点。
      if (group.classList.contains('bookmark-top-card')) {
        group.hidden = query !== '';
        return;
      }
      var visible = 0;
      group.querySelectorAll('li').forEach(function (li) { if (!li.hidden) visible += 1; });
      group.hidden = query !== '' && visible === 0;
      if (group.tagName === 'DETAILS') {
        if (query !== '' && visible > 0) {
          if (!group.open && group.dataset.filterWasClosed === undefined) group.dataset.filterWasClosed = '1';
          group.open = true;
        } else if (query === '' && group.dataset.filterWasClosed === '1') {
          group.open = false;
          delete group.dataset.filterWasClosed;
        }
      }
    });
    // 应用区整体无匹配时隐藏区块标题，避免空壳占位。
    var appsBox = document.getElementById('container-apps');
    if (appsBox) {
      var anyApp = false;
      appsBox.querySelectorAll('.app-container').forEach(function (box) { if (!box.hidden) anyApp = true; });
      appsBox.hidden = query !== '' && !anyApp && appsBox.querySelector('.app-container') !== null;
    }
    var bookmarksBox = document.getElementById('container-bookmarks');
    if (bookmarksBox) {
      var anyGroup = false;
      bookmarksBox.querySelectorAll('.bookmark-group-container').forEach(function (group) { if (!group.hidden) anyGroup = true; });
      var hasGroups = bookmarksBox.querySelector('.bookmark-group-container') !== null;
      bookmarksBox.hidden = query !== '' && hasGroups && !anyGroup;
    }
  }
  function schedule() {
    if (composing) return;
    clearTimeout(timer);
    timer = setTimeout(applyFilter, 100);
  }
  input.addEventListener('input', schedule);
  input.addEventListener('compositionstart', function () {
    composing = true;
    clearTimeout(timer);
  });
  input.addEventListener('compositionend', function () {
    // 宽限期与 search.js 同源：Enter 上屏时 compositionend 可能先于 keydown 触发，
    // 此窗口内尾随的 Enter 仍须视为输入法按键，避免误提交表单刷新整页。
    composingUntil = Date.now() + 150;
    composing = false;
    applyFilter();
  });
  // 页面载入时若已有查询词（服务端搜索结果页），保持一致的过滤视图。
  if (input.value.trim()) applyFilter();
  input.addEventListener('keydown', function (event) {
    if (composing || event.isComposing || event.keyCode === 229 || Date.now() < composingUntil) return;
    // ESC 清空并恢复全量列表，比逐字删除更快退出搜索态。
    if (event.key === 'Escape' && input.value) {
      input.value = '';
      clearTimeout(timer);
      applyFilter();
    }
  });
  // 表单提交防护必须常驻于此：search.js 的同名防护仅在配置外部搜索时加载，
  // 无配置用户全靠这里拦截 composition 宽限期内穿透的 Enter 隐式提交——
  // 否则中文选词上屏即整页刷新、输入尽失（"输入中就退出编辑"的根因）。
  var form = document.getElementById('search-form');
  if (form) {
    form.addEventListener('submit', function (event) {
      if (composing || Date.now() < composingUntil) event.preventDefault();
    });
  }
})();

package linkpages

// 页面交互脚本（模板常量，渲染期注入 i18n 字符串后计算 CSP 哈希）。
// 两页共用回收站页的 lp-* 列表体系：chips 过滤、批量条、页内确认模态、tipbar。

const deadlinksPageJS = `
(function () {
  'use strict';
  var L = {
    deleteSel: '{{ T .Locale "deadlinks_delete_selected" }}',
    confirmDeleteTitle: '{{ T .Locale "deadlinks_delete_confirm_title" }}',
    confirmDeleteOne: '{{ T .Locale "deadlinks_delete_confirm_one" }}',
    confirmDeleteN: '{{ T .Locale "deadlinks_delete_confirm_n" }}',
    mixedWarning: '{{ T .Locale "deadlinks_mixed_warning" }}',
    failed: '{{ T .Locale "lp_error" }}',
    deleted: '{{ T .Locale "lp_deleted" }}',
    versionConflict: '{{ T .Locale "lp_version_conflict" }}',
    scanStarted: '{{ T .Locale "deadlinks_scan_started" }}',
    scanCancelled: '{{ T .Locale "deadlinks_scan_cancelled" }}',
    dismiss: '{{ T .Locale "deadlinks_dismiss" }}',
    redetect: '{{ T .Locale "deadlinks_remark" }}',
    scanning: '{{ T .Locale "deadlinks_scanning" }}',
    checkAll: '{{ T .Locale "lp_check_all" }}',
    uncheckAll: '{{ T .Locale "lp_uncheck_all" }}'
  };
  var csrf = (document.querySelector('meta[name="csrf-token"]') || {}).content || '';
  var list = document.getElementById('lp-list');
  var tip = document.getElementById('lp-tip');
  if (!list) return;
  var checked = {};
  var filter = 'all';
  var query = '';
  var version = list.getAttribute('data-version') || '';

  function rows() { return Array.prototype.slice.call(list.querySelectorAll('.lp-row')); }
  function visibleRows() {
    return rows().filter(function (r) {
      if (r.hidden) return false;
      return true;
    });
  }
  function rowKey(r) { return r.getAttribute('data-collection') + '|' + r.getAttribute('data-index'); }
  function checkedVisible() { return visibleRows().filter(function (r) { return checked[rowKey(r)]; }); }

  function showTip(text, isError) {
    tip.textContent = text;
    tip.setAttribute('data-error', isError ? 'true' : 'false');
  }

  function rowIdentity(r) {
    return {
      collection: r.getAttribute('data-collection'),
      index: parseInt(r.getAttribute('data-index'), 10),
      url: r.getAttribute('data-link'),
      name: r.getAttribute('data-name')
    };
  }

  function applyFilter() {
    var q = query.toLowerCase();
    rows().forEach(function (r) {
      var show = filter === 'all' || r.getAttribute('data-class') === filter;
      if (show && q) {
        var hay = (r.getAttribute('data-name') + ' ' + r.getAttribute('data-link') + ' ' + (r.getAttribute('data-detail') || '')).toLowerCase();
        show = hay.indexOf(q) >= 0;
      }
      r.hidden = !show;
    });
    var nm = document.getElementById('lp-no-match');
    if (nm) nm.hidden = visibleRows().length !== 0 || rows().length === 0;
    refreshBatchbar();
  }

  function refreshBatchbar() {
    var n = checkedVisible().length;
    var ds = document.getElementById('delete-selected');
    var st = document.getElementById('select-tip');
    var ca = document.getElementById('check-all');
    if (!ca) return;
    if (ds) { ds.hidden = n === 0; ds.textContent = L.deleteSel.replace('%d', n); }
    if (st) st.hidden = n !== 0;
    var vis = visibleRows();
    var allOn = vis.length > 0 && vis.every(function (r) { return checked[rowKey(r)]; });
    ca.textContent = allOn ? L.uncheckAll : L.checkAll;
    ca._allOn = allOn;
  }

  document.querySelectorAll('.lp-chips .ui-chip').forEach(function (chip) {
    chip.addEventListener('click', function () {
      document.querySelectorAll('.lp-chips .ui-chip').forEach(function (x) { x.classList.remove('active'); });
      chip.classList.add('active');
      filter = chip.getAttribute('data-filter');
      applyFilter();
    });
  });

  var search = document.getElementById('deadlinks-search');
  if (search) search.addEventListener('input', function () {
    query = search.value.trim();
    applyFilter();
  });

  function toggleRow(row) {
    var key = rowKey(row);
    checked[key] = !checked[key];
    row.classList.toggle('checked', checked[key]);
    var box = row.querySelector('.ui-check');
    box.classList.toggle('on', checked[key]);
    box.setAttribute('aria-checked', checked[key] ? 'true' : 'false');
    refreshBatchbar();
  }

  function post(path, body) {
    return fetch(path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
      body: JSON.stringify(body)
    }).then(function (r) {
      if (r.status === 409) return r.text().then(function (t) { return { conflict: t }; });
      return r.ok ? r.json() : null;
    }).catch(function () { return null; });
  }

  var modal = document.getElementById('lp-modal');
  var modalTitle = document.getElementById('lp-modal-title');
  var modalMsg = document.getElementById('lp-modal-msg');
  var okBtn = document.getElementById('lp-modal-ok');
  var cancelBtn = document.getElementById('lp-modal-cancel');
  var pending = null;
  function confirmDialog(title, msg, onOk) {
    modalTitle.textContent = title;
    modalMsg.textContent = msg;
    pending = onOk;
    modal.classList.add('open');
    okBtn.focus();
  }
  function closeModal() { modal.classList.remove('open'); pending = null; }
  okBtn.addEventListener('click', function () {
    var fn = pending;
    closeModal();
    if (fn) fn();
  });
  cancelBtn.addEventListener('click', closeModal);
  modal.addEventListener('click', function (e) { if (e.target === modal) closeModal(); });
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape' && modal.classList.contains('open')) closeModal(); });

  function doDelete(identities) {
    if (!identities.length) return;
    post('/deadlinks/delete', { version: version, items: identities }).then(function (j) {
      if (!j) { showTip(L.failed, true); return; }
      if (j.conflict) { showTip(L.versionConflict, true); return; }
      showTip(L.deleted.replace('%d', j.deleted || 0), false);
      setTimeout(function () { location.reload(); }, 600);
    });
  }

  function confirmDeleteRows(rowList) {
    var classes = {};
    rowList.forEach(function (r) { classes[r.getAttribute('data-class')] = true; });
    var msg = rowList.length === 1 ? L.confirmDeleteOne : L.confirmDeleteN.replace('%d', rowList.length);
    // 混合状态警示：失效/疑似/未知/内网混淆时提示用户复核（参考实现同款逻辑）
    if (Object.keys(classes).length > 1) msg += ' ' + L.mixedWarning;
    confirmDialog(L.confirmDeleteTitle, msg, function () {
      doDelete(rowList.map(rowIdentity));
    });
  }

  list.addEventListener('click', function (e) {
    var row = e.target.closest('.lp-row');
    if (!row) return;
    if (e.target.closest('.ui-check')) { toggleRow(row); return; }
    if (e.target.closest('.lp-open')) {
      var a = row.querySelector('.lp-sub a');
      if (a) window.open(a.href, '_blank', 'noopener');
      return;
    }
    if (e.target.closest('.lp-delete')) { confirmDeleteRows([row]); return; }
    var dismissBtn = e.target.closest('.lp-dismiss');
    if (dismissBtn) {
      var url = row.getAttribute('data-link');
      var toDismiss = !row.classList.contains('dismissed');
      post('/deadlinks/dismiss', { url: url, dismissed: toDismiss }).then(function (j) {
        if (!j) { showTip(L.failed, true); return; }
        row.classList.toggle('dismissed', toDismiss);
        dismissBtn.textContent = toDismiss ? L.redetect : L.dismiss;
      });
    }
  });

  list.addEventListener('keydown', function (e) {
    if ((e.key === ' ' || e.key === 'Enter') && e.target.classList && e.target.classList.contains('ui-check')) {
      e.preventDefault();
      var row = e.target.closest('.lp-row');
      if (row) toggleRow(row);
    }
  });

  var ca = document.getElementById('check-all');
  if (ca) ca.addEventListener('click', function () {
    var target = !ca._allOn;
    visibleRows().forEach(function (r) {
      checked[rowKey(r)] = target;
      r.classList.toggle('checked', target);
      var box = r.querySelector('.ui-check');
      box.classList.toggle('on', target);
      box.setAttribute('aria-checked', target ? 'true' : 'false');
    });
    refreshBatchbar();
  });

  var ds = document.getElementById('delete-selected');
  if (ds) ds.addEventListener('click', function () {
    confirmDeleteRows(checkedVisible());
  });

  // 扫描控制：开始/继续=增量跳过新鲜缓存，全部重检=force，取消停止派发新任务
  function scanPost(path, body) {
    return post(path, body || {}).then(function (j) {
      if (!j) { showTip(L.failed, true); return false; }
      return true;
    });
  }
  function startScan(force) {
    scanPost('/deadlinks/scan', { force: !!force }).then(function (ok) {
      if (ok) { showTip(L.scanStarted, false); setTimeout(function () { location.reload(); }, 500); }
    });
  }
  var btnStart = document.getElementById('scan-start');
  if (btnStart) btnStart.addEventListener('click', function () { startScan(false); });
  var btnRecheck = document.getElementById('scan-recheck');
  if (btnRecheck) btnRecheck.addEventListener('click', function () { startScan(true); });
  var btnCancel = document.getElementById('scan-cancel');
  if (btnCancel) btnCancel.addEventListener('click', function () {
    scanPost('/deadlinks/cancel').then(function (ok) {
      if (ok) { showTip(L.scanCancelled, false); setTimeout(function () { location.reload(); }, 800); }
    });
  });

  // 进行中：轮询进度推进进度条，结束后刷新出最新结果
  var bar = document.getElementById('scan-progress');
  if (bar) {
    var label = document.getElementById('scan-progress-label');
    var tick = function () {
      fetch('/deadlinks/status', { headers: { 'X-CSRF-Token': csrf } }).then(function (r) { return r.json(); }).then(function (st) {
        if (!st) return;
        if (st.total > 0) {
          var pct = Math.round(100 * st.done / st.total);
          bar.style.width = pct + '%';
          if (label) label.textContent = L.scanning + ' ' + st.done + '/' + st.total;
        }
        if (!st.running) {
          location.reload();
          return;
        }
        setTimeout(tick, 1200);
      }).catch(function () { setTimeout(tick, 3000); });
    };
    setTimeout(tick, 1200);
  }

  applyFilter();
})();
`

const duplicatesPageJS = `
(function () {
  'use strict';
  var L = {
    confirmTitle: '{{ T .Locale "duplicates_cleanup_confirm_title" }}',
    confirmMsg: '{{ T .Locale "duplicates_cleanup_confirm" }}',
    failed: '{{ T .Locale "lp_error" }}',
    deleted: '{{ T .Locale "lp_deleted" }}',
    versionConflict: '{{ T .Locale "lp_version_conflict" }}',
    emptyGroup: '{{ T .Locale "duplicates_empty_group" }}',
    cleanup: '{{ T .Locale "duplicates_cleanup_btn" }}',
    ignore: '{{ T .Locale "duplicates_ignore" }}',
    unignore: '{{ T .Locale "duplicates_unignore" }}'
  };
  var csrf = (document.querySelector('meta[name="csrf-token"]') || {}).content || '';
  var root = document.getElementById('dup-groups');
  if (!root) return;
  var version = root.getAttribute('data-version') || '';

  function showTip(text, isError) {
    var tip = document.getElementById('lp-tip');
    tip.textContent = text;
    tip.setAttribute('data-error', isError ? 'true' : 'false');
  }

  function groups() { return Array.prototype.slice.call(root.querySelectorAll('.dup-group')); }
  function groupRows(g) { return Array.prototype.slice.call(g.querySelectorAll('.lp-row')); }

  function keptRow(g) {
    var rows = groupRows(g);
    for (var i = 0; i < rows.length; i++) {
      if (rows[i].classList.contains('keep')) return rows[i];
    }
    return rows[0];
  }

  function cleanupItems() {
    var items = [];
    groups().forEach(function (g) {
      if (g.classList.contains('ignored')) return;
      var keep = keptRow(g);
      groupRows(g).forEach(function (r) {
        if (r === keep) return;
        items.push({
          collection: r.getAttribute('data-collection'),
          index: parseInt(r.getAttribute('data-index'), 10),
          url: r.getAttribute('data-link'),
          name: r.getAttribute('data-name')
        });
      });
    });
    return items;
  }

  function refreshCleanupBtn() {
    var btn = document.getElementById('cleanup-run');
    if (!btn) return;
    var n = cleanupItems().length;
    btn.textContent = L.cleanup.replace('%d', n);
    btn.disabled = n === 0;
  }

  // 每组一个保留项（单选语义）：点谁保留谁，其余进清理清单；
  // 忽略本组/恢复本组仅客户端状态，整组不参与清理。
  root.addEventListener('click', function (e) {
    var g = e.target.closest('.dup-group');
    if (!g) return;
    var ignoreBtn = e.target.closest('.dup-ignore');
    if (ignoreBtn) {
      g.classList.toggle('ignored');
      ignoreBtn.textContent = g.classList.contains('ignored') ? L.unignore : L.ignore;
      refreshCleanupBtn();
      return;
    }
    var row = e.target.closest('.lp-row');
    if (!row) return;
    if (e.target.closest('.lp-open')) {
      var a = row.querySelector('.lp-sub a');
      if (a) window.open(a.href, '_blank', 'noopener');
      return;
    }
    if (e.target.closest('.ui-check') || e.target.closest('.lp-main') || e.target.closest('.lp-favicon')) {
      groupRows(g).forEach(function (r) {
        r.classList.remove('keep');
        var box = r.querySelector('.ui-check');
        box.classList.remove('on');
        box.setAttribute('aria-checked', 'false');
      });
      row.classList.add('keep');
      var box2 = row.querySelector('.ui-check');
      box2.classList.add('on');
      box2.setAttribute('aria-checked', 'true');
      refreshCleanupBtn();
    }
  });

  var modal = document.getElementById('lp-modal');
  var modalTitle = document.getElementById('lp-modal-title');
  var modalMsg = document.getElementById('lp-modal-msg');
  var okBtn = document.getElementById('lp-modal-ok');
  var cancelBtn = document.getElementById('lp-modal-cancel');
  var pending = null;
  function confirmDialog(title, msg, onOk) {
    modalTitle.textContent = title;
    modalMsg.textContent = msg;
    pending = onOk;
    modal.classList.add('open');
    okBtn.focus();
  }
  function closeModal() { modal.classList.remove('open'); pending = null; }
  okBtn.addEventListener('click', function () {
    var fn = pending;
    closeModal();
    if (fn) fn();
  });
  cancelBtn.addEventListener('click', closeModal);
  modal.addEventListener('click', function (e) { if (e.target === modal) closeModal(); });
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape' && modal.classList.contains('open')) closeModal(); });

  function post(path, body) {
    return fetch(path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
      body: JSON.stringify(body)
    }).then(function (r) {
      if (r.status === 409) return r.text().then(function (t) { return { conflict: t }; });
      return r.ok ? r.json() : null;
    }).catch(function () { return null; });
  }

  var btn = document.getElementById('cleanup-run');
  if (btn) btn.addEventListener('click', function () {
    var items = cleanupItems();
    if (!items.length) return;
    confirmDialog(L.confirmTitle, L.confirmMsg.replace('%d', items.length), function () {
      post('/duplicates/cleanup', { version: version, items: items }).then(function (j) {
        if (!j) { showTip(L.failed, true); return; }
        if (j.conflict === 'version_conflict' || j.conflict === 'identity_mismatch') { showTip(L.versionConflict, true); return; }
        if (j.conflict === 'empty_group') { showTip(L.emptyGroup, true); return; }
        if (j.conflict) { showTip(L.failed, true); return; }
        showTip(L.deleted.replace('%d', j.deleted || 0), false);
        setTimeout(function () { location.reload(); }, 600);
      });
    });
  });

  refreshCleanupBtn();
})();
`

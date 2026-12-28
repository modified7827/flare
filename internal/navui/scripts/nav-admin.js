(function () {
    var script = document.currentScript;
    if (!script) { return; }
    var csrf = null;
    var L = {
        open: script.getAttribute('data-l-open') || 'Open',
        openNew: script.getAttribute('data-l-open-new') || 'Open in new tab',
        del: script.getAttribute('data-l-delete') || 'Delete',
        confirmDel: script.getAttribute('data-l-confirm') || 'Delete this item?',
        failed: script.getAttribute('data-l-failed') || 'Operation failed',
        add: script.getAttribute('data-l-add') || 'Add bookmark',
        edit: script.getAttribute('data-l-edit') || 'Edit',
        privOn: script.getAttribute('data-l-priv-on') || 'Make private',
        privOff: script.getAttribute('data-l-priv-off') || 'Make public',
        addTitle: script.getAttribute('data-l-add-title') || 'Add bookmarks',
        fieldName: script.getAttribute('data-l-field-name') || 'Name',
        fieldURL: script.getAttribute('data-l-field-link') || 'URL',
        addMore: script.getAttribute('data-l-add-more') || '+ Add another',
        cancel: script.getAttribute('data-l-cancel') || 'Cancel',
        addSubmit: script.getAttribute('data-l-add-submit') || 'Add',
        addEmpty: script.getAttribute('data-l-add-empty') || 'Fill in at least one row',
        addIncomplete: script.getAttribute('data-l-add-incomplete') || 'Each row needs both name and URL',
        delTitle: script.getAttribute('data-l-del-title') || 'Delete item',
        removeRow: script.getAttribute('data-l-remove-row') || 'Remove row'
    };

    // 惰性取 CSRF：主页是纯读视图，不预绑令牌；首次操作时才 GET 拿 token
    //（服务端按需种 preauth cookie），之后复用。
    function csrfToken() {
        if (csrf) { return Promise.resolve(csrf); }
        return fetch('/navigation/csrf', { headers: { 'Accept': 'application/json' } })
            .then(function (r) { return r.ok ? r.json() : null; })
            .then(function (j) { csrf = (j && j.token) || ''; return csrf; })
            .catch(function () { return ''; });
    }

    function post(path, body) {
        return csrfToken().then(function (tok) {
            if (!tok) { return false; }
            return fetch(path, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': tok },
                body: JSON.stringify(body)
            }).then(function (r) { return r.ok; }).catch(function () { return false; });
        });
    }

    // ---------- 页面内模态框与提示条（统一替代 prompt/confirm/alert） ----------
    function el(tag, cls, text) {
        var n = document.createElement(tag);
        if (cls) { n.className = cls; }
        if (text != null) { n.textContent = text; }
        return n;
    }

    var modalEl = null;

    function closeModal() {
        if (modalEl) { modalEl.remove(); modalEl = null; }
        document.removeEventListener('keydown', escClose);
    }

    function escClose(e) { if (e.key === 'Escape') { closeModal(); } }

    // openModal(title, buildBody, actions)：buildBody(modalEl, errEl) 填内容；
    // actions = [{label, cls, cb(errEl, btn)}]，cb 内可自行 closeModal()。
    function openModal(title, buildBody, actions) {
        closeModal();
        var bd = el('div', 'nav-modal-backdrop');
        var m = el('div', 'nav-modal');
        m.setAttribute('role', 'dialog');
        m.setAttribute('aria-modal', 'true');
        m.appendChild(el('h3', null, title));
        var err = el('p', 'nav-modal-error');
        buildBody(m, err);
        m.appendChild(err);
        var act = el('div', 'nav-modal-actions');
        actions.forEach(function (a) {
            var b = el('button', 'nav-btn' + (a.cls ? ' ' + a.cls : ''), a.label);
            b.type = 'button';
            b.addEventListener('click', function () { a.cb(err, b); });
            act.appendChild(b);
        });
        m.appendChild(act);
        bd.appendChild(m);
        bd.addEventListener('click', function (e) { if (e.target === bd) { closeModal(); } });
        document.addEventListener('keydown', escClose);
        document.body.appendChild(bd);
        modalEl = bd;
        var f = m.querySelector('input');
        if (f) { f.focus(); }
    }

    function toast(msg) {
        var t = el('div', 'nav-toast', msg);
        document.body.appendChild(t);
        setTimeout(function () { t.remove(); }, 3200);
    }

    function openAddModal(category) {
        openModal(L.addTitle, function (m) {
            var rows = el('div', 'nav-modal-rows');
            var addRow = function () {
                var r = el('div', 'nav-modal-row');
                var ni = el('input', 'nav-modal-name');
                ni.placeholder = L.fieldName;
                var ui = el('input', 'nav-modal-url');
                ui.placeholder = L.fieldURL;
                var rm = el('button', 'nav-btn', '×');
                rm.type = 'button';
                rm.title = L.removeRow;
                rm.addEventListener('click', function () { if (rows.children.length > 1) { r.remove(); } });
                r.appendChild(ni); r.appendChild(ui); r.appendChild(rm);
                rows.appendChild(r);
            };
            addRow();
            m.appendChild(rows);
            var more = el('button', 'nav-btn nav-modal-addmore', L.addMore);
            more.type = 'button';
            more.addEventListener('click', addRow);
            m.appendChild(more);
        }, [
            { label: L.cancel, cb: function () { closeModal(); } },
            {
                label: L.addSubmit, cls: 'nav-btn-primary', cb: function (errEl, btn) {
                    var rows = modalEl.querySelectorAll('.nav-modal-row');
                    var items = [];
                    for (var i = 0; i < rows.length; i++) {
                        var nm = rows[i].querySelector('.nav-modal-name').value.trim();
                        var ul = rows[i].querySelector('.nav-modal-url').value.trim();
                        if (!nm && !ul) { continue; }
                        if (!nm || !ul) { errEl.textContent = L.addIncomplete; return; }
                        items.push({ name: nm, url: ul });
                    }
                    if (!items.length) { errEl.textContent = L.addEmpty; return; }
                    btn.disabled = true;
                    (function next(i) {
                        if (i >= items.length) { location.reload(); return; }
                        post('/navigation/add', {
                            collection: 'bookmarks', category: category || '',
                            name: items[i].name, url: items[i].url
                        }).then(function (ok) {
                            if (ok) { next(i + 1); } else { errEl.textContent = L.failed; btn.disabled = false; }
                        });
                    })(0);
                }
            }
        ]);
    }

    function openDeleteModal(item, collection, url, name) {
        openModal(L.delTitle, function (m) {
            m.appendChild(el('p', 'nav-modal-msg', L.confirmDel));
            if (name) { m.appendChild(el('p', 'nav-modal-msg', name + '\n' + url)); }
        }, [
            { label: L.cancel, cb: function () { closeModal(); } },
            {
                label: L.del, cls: 'nav-btn-danger', cb: function (errEl, btn) {
                    btn.disabled = true;
                    post('/navigation/delete', { collection: collection, url: url }).then(function (ok) {
                        if (ok) {
                            closeModal();
                            var p = item.parentNode;
                            item.remove();
                            if (p && p.querySelectorAll('[data-nav-url]').length === 0 && p.classList.contains('bookmark-group-container')) {
                                p.remove();
                            }
                        } else { errEl.textContent = L.failed; btn.disabled = false; }
                    });
                }
            }
        ]);
    }

    // ---------- 拖拽排序 ----------
    var dragged = null;

    function itemsOf(group) {
        return Array.prototype.slice.call(group.querySelectorAll('[data-nav-url]'));
    }

    function sendOrder() {
        var payload = { collection: '', groups: [] };
        var apps = document.querySelector('.apps-container');
        if (apps) {
            var appUrls = [];
            itemsOf(apps).forEach(function (el) { appUrls.push(el.getAttribute('data-nav-url')); });
            if (appUrls.length) {
                post('/navigation/reorder', { collection: 'apps', groups: [{ category: '', urls: appUrls }] });
            }
        }
        var groups = document.querySelectorAll('.bookmark-groups [data-nav-category]');
        if (groups.length) {
            var gs = [];
            groups.forEach(function (g) {
                var urls = [];
                itemsOf(g).forEach(function (el) { urls.push(el.getAttribute('data-nav-url')); });
                gs.push({ category: g.getAttribute('data-nav-category'), urls: urls });
            });
            post('/navigation/reorder', { collection: 'bookmarks', groups: gs });
        }
    }

    function dropTargetOf(container, y) {
        var els = itemsOf(container);
        for (var i = 0; i < els.length; i++) {
            var r = els[i].getBoundingClientRect();
            if (y < r.top + r.height / 2) { return els[i]; }
        }
        return null;
    }

    function bindSortable(container) {
        itemsOf(container).forEach(function (el) { el.setAttribute('draggable', 'true'); });
        container.addEventListener('dragstart', function (e) {
            var t = e.target.closest('[data-nav-url]');
            if (!t) { return; }
            dragged = t;
            t.classList.add('nav-dragging');
            e.dataTransfer.effectAllowed = 'move';
        });
        container.addEventListener('dragend', function () {
            if (dragged) { dragged.classList.remove('nav-dragging'); }
            dragged = null;
        });
        container.addEventListener('dragover', function (e) {
            if (!dragged) { return; }
            e.preventDefault();
            e.dataTransfer.dropEffect = 'move';
            var before = dropTargetOf(container, e.clientY);
            if (before === dragged) { return; }
            if (before) {
                before.parentNode === container
                    ? container.insertBefore(dragged, before)
                    : container.appendChild(dragged);
            } else {
                container.appendChild(dragged);
            }
        });
        container.addEventListener('drop', function (e) {
            if (!dragged) { return; }
            e.preventDefault();
            sendOrder();
        });
    }

    // 书签可跨组拖（变更分类）；apps 只有单容器。
    document.querySelectorAll('.apps-container, .bookmark-groups [data-nav-category] ul.bookmark-list').forEach(function (zone) {
        bindSortable(zone);
    });

    // ---------- 条目操作菜单 ----------
    var menu = null;
    function closeMenu() {
        if (menu && menu.parentNode) { menu.parentNode.removeChild(menu); }
        menu = null;
        document.removeEventListener('click', closeMenu, true);
    }
    document.addEventListener('keydown', function (e) { if (e.key === 'Escape') { closeMenu(); } });

    function openMenu(item) {
        closeMenu();
        var url = item.getAttribute('data-nav-url');
        var name = item.getAttribute('data-nav-name') || '';
        var collection = item.closest('[data-nav-collection]');
        collection = collection ? collection.getAttribute('data-nav-collection') : 'bookmarks';
        var isPrivate = item.hasAttribute('data-nav-private');
        menu = document.createElement('div');
        menu.className = 'nav-item-menu';
        [['open', L.open], ['openNew', L.openNew], ['edit', L.edit], ['priv', isPrivate ? L.privOff : L.privOn], ['del', L.del]].forEach(function (pair) {
            var b = document.createElement('button');
            b.type = 'button';
            b.textContent = pair[1];
            b.setAttribute('data-act', pair[0]);
            menu.appendChild(b);
        });
        menu.addEventListener('click', function (e) {
            var act = e.target.getAttribute('data-act');
            if (!act) { return; }
            closeMenu();
            if (act === 'open') { location.href = item.querySelector('a') ? item.querySelector('a').href : url; }
            else if (act === 'openNew') { window.open(item.querySelector('a') ? item.querySelector('a').href : url, '_blank', 'noopener'); }
            else if (act === 'edit') { location.href = '/editor'; }
            else if (act === 'priv') {
                post('/navigation/private', { collection: collection, url: url, private: !isPrivate }).then(function (okRes) {
                    if (okRes) { location.reload(); } else { toast(L.failed); }
                });
            }
            else if (act === 'del') {
                openDeleteModal(item, collection, url, name);
            }
        });
        var r = item.getBoundingClientRect();
        menu.style.top = (window.scrollY + r.bottom + 4) + 'px';
        menu.style.left = Math.min(window.scrollX + r.left, window.scrollX + document.documentElement.clientWidth - 180) + 'px';
        document.body.appendChild(menu);
        setTimeout(function () { document.addEventListener('click', closeMenu, true); }, 0);
    }

    document.addEventListener('click', function (e) {
        var btn = e.target.closest('.nav-item-more');
        if (btn) {
            e.preventDefault();
            e.stopPropagation();
            openMenu(btn.closest('[data-nav-url]'));
        }
    });

    itemsOf(document).forEach(function (el) {
        var btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'nav-item-more';
        btn.setAttribute('aria-label', 'actions');
        btn.textContent = '⋯';
        el.appendChild(btn);
        el.classList.add('nav-admin-item');
    });

    // ---------- 分组标题拖拽排序 ----------
    // 拖动 .bookmark-group-title 重排整个分组容器；提交的是分类 ID 序列，
    // 伪分组 ""（未分类）由服务端跳过。
    var draggedGroup = null;

    function groupDropTarget(flow, x, y) {
        var els = Array.prototype.slice.call(flow.querySelectorAll('.bookmark-group-container'));
        for (var i = 0; i < els.length; i++) {
            if (els[i] === draggedGroup) { continue; }
            var r = els[i].getBoundingClientRect();
            // 光标在该组上半部，或同行左半部，插到它前面（float 多列布局）。
            if (y < r.top + r.height / 2) { return els[i]; }
            if (y < r.bottom && x < r.left + r.width / 2) { return els[i]; }
        }
        return null;
    }

    function sendCategoryOrder() {
        var order = [];
        document.querySelectorAll('.bookmark-group-container[data-nav-category]').forEach(function (g) {
            var id = g.getAttribute('data-nav-category');
            if (id) { order.push(id); }
        });
        if (order.length) {
            post('/navigation/categories/reorder', { collection: 'bookmarks', order: order });
        }
    }

    document.querySelectorAll('.bookmark-group-title').forEach(function (t) {
        t.setAttribute('draggable', 'true');
        t.classList.add('nav-group-title-draggable');
        // 组内快速创建按钮
        var add = document.createElement('button');
        add.type = 'button';
        add.className = 'nav-group-add';
        add.textContent = '+';
        add.title = L.add;
        // 防止在按钮上按下时误触发标题拖拽
        add.addEventListener('mousedown', function (e) { e.stopPropagation(); });
        add.addEventListener('dragstart', function (e) { e.preventDefault(); e.stopPropagation(); });
        t.appendChild(add);
    });

    document.addEventListener('dragstart', function (e) {
        var t = e.target.closest ? e.target.closest('.bookmark-group-title') : null;
        if (!t) { return; }
        draggedGroup = t.closest('.bookmark-group-container');
        if (!draggedGroup) { return; }
        draggedGroup.classList.add('nav-dragging');
        e.dataTransfer.effectAllowed = 'move';
    });
    document.addEventListener('dragend', function () {
        if (draggedGroup) { draggedGroup.classList.remove('nav-dragging'); }
        draggedGroup = null;
    });
    document.addEventListener('dragover', function (e) {
        if (!draggedGroup) { return; }
        var flow = e.target.closest ? e.target.closest('.bookmark-groups-flow') : null;
        if (!flow) { return; }
        e.preventDefault();
        e.dataTransfer.dropEffect = 'move';
        var before = groupDropTarget(flow, e.clientX, e.clientY);
        if (before && before !== draggedGroup) {
            flow.insertBefore(draggedGroup, before);
        } else if (!before) {
            flow.appendChild(draggedGroup);
        }
    });
    document.addEventListener('drop', function (e) {
        if (!draggedGroup) { return; }
        e.preventDefault();
        sendCategoryOrder();
    });

    // ---------- 组内快速创建 ----------
    document.addEventListener('click', function (e) {
        var btn = e.target.closest ? e.target.closest('.nav-group-add') : null;
        if (!btn) { return; }
        e.preventDefault();
        e.stopPropagation();
        var group = btn.closest('.bookmark-group-container');
        var category = group ? group.getAttribute('data-nav-category') : '';
        openAddModal(category);
    });
})();

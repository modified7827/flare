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
        removeRow: script.getAttribute('data-l-remove-row') || 'Remove row',
        autosortBlocked: script.getAttribute('data-l-autosort-blocked') || 'Automatic sorting is active; manual dragging is disabled',
        editTitle: script.getAttribute('data-l-edit-title') || 'Edit item',
        fieldDesc: script.getAttribute('data-l-field-desc') || 'Description',
        fieldIcon: script.getAttribute('data-l-field-icon') || 'Icon (mdi name or URL)',
        fieldCategory: script.getAttribute('data-l-field-category') || 'Group',
        ungrouped: script.getAttribute('data-l-ungrouped') || 'Ungrouped',
        save: script.getAttribute('data-l-save') || 'Save',
        openInEditor: script.getAttribute('data-l-open-in-editor') || 'Open in table editor',
        duplicate: script.getAttribute('data-l-duplicate') || 'An item with this URL already exists'
    };
    // 免登录模式：隐藏「设为私有」（保留「取消私有」），服务端同样中央拦截。
    var noLogin = script.getAttribute('data-no-login') === '1';
    // 自动排序（clicks/recent）：条目拖拽不持久化，客户端直接阻断。
    var sortMode = script.getAttribute('data-nav-sort') || '';
    var autoSort = sortMode === 'clicks' || sortMode === 'recent';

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

    // postStatus 与 post 同路但保留状态码：编辑保存需区分 409 重复与其他失败。
    function postStatus(path, body) {
        return csrfToken().then(function (tok) {
            if (!tok) { return 0; }
            return fetch(path, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': tok },
                body: JSON.stringify(body)
            }).then(function (r) { return r.status; }).catch(function () { return 0; });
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
            var b = el('button', 'ui-btn' + (a.cls ? ' ' + a.cls : ''), a.label);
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
                var ni = el('input', 'ui-input nav-modal-name');
                ni.placeholder = L.fieldName;
                var ui = el('input', 'ui-input nav-modal-url');
                ui.placeholder = L.fieldURL;
                var rm = el('button', 'ui-mini-btn danger', '×');
                rm.type = 'button';
                rm.title = L.removeRow;
                rm.addEventListener('click', function () { if (rows.children.length > 1) { r.remove(); } });
                r.appendChild(ni); r.appendChild(ui); r.appendChild(rm);
                rows.appendChild(r);
            };
            addRow();
            m.appendChild(rows);
            var more = el('button', 'ui-mini-btn nav-modal-addmore', L.addMore);
            more.type = 'button';
            more.addEventListener('click', addRow);
            m.appendChild(more);
        }, [
            { label: L.cancel, cb: function () { closeModal(); } },
            {
                label: L.addSubmit, cls: 'primary', cb: function (errEl, btn) {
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

    // 条目编辑模态框：字段预填自 GET /navigation/item（存储原文，模板地址不展开）。
    // 名称/链接/描述/图标全量可改；分组下拉仅书签（含未分组）。Enter 提交、Escape 取消。
    function openEditModal(item) {
        var collection = item.closest('[data-nav-collection]');
        collection = collection ? collection.getAttribute('data-nav-collection') : 'bookmarks';
        var url = item.getAttribute('data-nav-url');
        fetch('/navigation/item?collection=' + encodeURIComponent(collection) + '&url=' + encodeURIComponent(url), { headers: { 'Accept': 'application/json' } })
            .then(function (r) { return r.ok ? r.json() : null; })
            .then(function (data) {
                if (!data) { toast(L.failed); return; }
                openModal(L.editTitle, function (m) {
                    var form = el('div', 'nav-modal-rows nav-edit-rows');
                    function field(labelText, value, cls) {
                        var wrap = el('label', 'nav-edit-field');
                        wrap.appendChild(el('span', 'nav-edit-label', labelText));
                        var input = el('input', 'ui-input ' + cls);
                        input.value = value || '';
                        wrap.appendChild(input);
                        form.appendChild(wrap);
                        return input;
                    }
                    var nameI = field(L.fieldName, data.name, 'nav-edit-name');
                    var urlI = field(L.fieldURL, data.url, 'nav-edit-url');
                    var descI = field(L.fieldDesc, data.desc, 'nav-edit-desc');
                    var iconI = field(L.fieldIcon, data.icon, 'nav-edit-icon');
                    var catS = null;
                    if (collection === 'bookmarks' && data.categories) {
                        var wrap = el('label', 'nav-edit-field');
                        wrap.appendChild(el('span', 'nav-edit-label', L.fieldCategory));
                        catS = el('select', 'ui-input nav-edit-category');
                        var opt0 = document.createElement('option');
                        opt0.value = ''; opt0.textContent = L.ungrouped;
                        catS.appendChild(opt0);
                        data.categories.forEach(function (cat) {
                            var o = document.createElement('option');
                            o.value = cat.id; o.textContent = cat.name;
                            catS.appendChild(o);
                        });
                        catS.value = data.category || '';
                        wrap.appendChild(catS);
                        form.appendChild(wrap);
                    }
                    m.appendChild(form);
                    // 次级入口：复杂批量编辑仍走表格编辑器。
                    var link = el('a', 'nav-edit-in-editor', L.openInEditor);
                    link.href = '/editor';
                    m.appendChild(link);
                    // Enter 提交（输入法组合中不触发）；Escape 由模态框系统统一处理。
                    form.addEventListener('keydown', function (e) {
                        if (e.key === 'Enter' && !e.isComposing) {
                            e.preventDefault();
                            var btn = modalEl.querySelector('.nav-modal-actions .ui-btn.primary');
                            if (btn) { btn.click(); }
                        }
                    });
                }, [
                    { label: L.cancel, cb: function () { closeModal(); } },
                    {
                        label: L.save, cls: 'primary', cb: function (errEl, btn) {
                            var nm = modalEl.querySelector('.nav-edit-name').value.trim();
                            if (!nm) { errEl.textContent = L.addIncomplete; return; }
                            btn.disabled = true;
                            postStatus('/navigation/update', {
                                collection: collection,
                                url: url,
                                name: nm,
                                new_url: modalEl.querySelector('.nav-edit-url').value.trim(),
                                desc: modalEl.querySelector('.nav-edit-desc').value.trim(),
                                icon: modalEl.querySelector('.nav-edit-icon').value.trim(),
                                category: collection === 'bookmarks' && modalEl.querySelector('.nav-edit-category')
                                    ? modalEl.querySelector('.nav-edit-category').value : ''
                            }).then(function (status) {
                                if (status === 200) { location.reload(); return; }
                                btn.disabled = false;
                                errEl.textContent = status === 409 ? L.duplicate : L.failed;
                            });
                        }
                    }
                ]);
            })
            .catch(function () { toast(L.failed); });
    }

    function openDeleteModal(item, collection, url, name) {
        openModal(L.delTitle, function (m) {
            m.appendChild(el('p', 'nav-modal-msg', L.confirmDel));
            if (name) { m.appendChild(el('p', 'nav-modal-msg', name + '\n' + url)); }
        }, [
            { label: L.cancel, cb: function () { closeModal(); } },
            {
                label: L.del, cls: 'danger', cb: function (errEl, btn) {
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
    var itemOrderBeforeDrag = null;
    var orderSaving = false;

    function itemsOf(group) {
        return Array.prototype.slice.call(group.querySelectorAll('[data-nav-url]'));
    }

    function itemOrderSnapshot() {
        var snapshot = [];
        document.querySelectorAll('.apps-container, .bookmark-groups [data-nav-category] ul.bookmark-list').forEach(function (container) {
            snapshot.push({ container: container, items: itemsOf(container) });
        });
        return snapshot;
    }

    function restoreItemOrder(snapshot) {
        if (!snapshot) { return; }
        snapshot.forEach(function (entry) {
            entry.items.forEach(function (item) { entry.container.appendChild(item); });
        });
    }

    function sendOrder(snapshot) {
        if (orderSaving) { return; }
        var requests = [];
        var apps = document.querySelector('.apps-container');
        if (apps) {
            var appUrls = itemsOf(apps).map(function (item) { return item.getAttribute('data-nav-url'); });
            if (appUrls.length) {
                requests.push(post('/navigation/reorder', { collection: 'apps', groups: [{ category: '', urls: appUrls }] }));
            }
        }
        var groups = document.querySelectorAll('.bookmark-groups [data-nav-category]');
        if (groups.length) {
            var gs = [];
            groups.forEach(function (g) {
                gs.push({
                    category: g.getAttribute('data-nav-category'),
                    urls: itemsOf(g).map(function (item) { return item.getAttribute('data-nav-url'); })
                });
            });
            requests.push(post('/navigation/reorder', { collection: 'bookmarks', groups: gs }));
        }
        if (!requests.length) { return; }
        orderSaving = true;
        Promise.all(requests).then(function (results) {
            var allOk = results.every(function (ok) { return ok; });
            if (allOk) {
                toast('排序已保存');
                return;
            }
            restoreItemOrder(snapshot);
            var failed = results.filter(function (ok) { return !ok; }).length;
            toast(failed === results.length ? '排序保存失败，已恢复原顺序，请重试' : '部分排序保存失败，已恢复原顺序；请刷新页面核对后重试');
        }).catch(function () {
            restoreItemOrder(snapshot);
            toast('排序保存失败，已恢复原顺序，请重试');
        }).then(function () { orderSaving = false; });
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
            if (orderSaving) { e.preventDefault(); return; }
            var t = e.target.closest('[data-nav-url]');
            if (!t) { return; }
            if (autoSort) {
                // 自动排序下手动顺序无意义：服务端同样以 409 拒绝持久化。
                e.preventDefault();
                toast(L.autosortBlocked);
                return;
            }
            itemOrderBeforeDrag = itemOrderSnapshot();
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
            sendOrder(itemOrderBeforeDrag);
            itemOrderBeforeDrag = null;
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
    // 内容滚动会使 fixed 菜单与锚点错位：任何祖先滚动（含 .page-scroller）即关闭。
    document.addEventListener('scroll', function () { if (menu) { closeMenu(); } }, true);

    function openMenu(item) {
        closeMenu();
        var url = item.getAttribute('data-nav-url');
        var name = item.getAttribute('data-nav-name') || '';
        var collection = item.closest('[data-nav-collection]');
        collection = collection ? collection.getAttribute('data-nav-collection') : 'bookmarks';
        var isPrivate = item.hasAttribute('data-nav-private');
        menu = document.createElement('div');
        menu.className = 'nav-item-menu';
        var entries = [['open', L.open], ['openNew', L.openNew], ['edit', L.edit]];
        // 免登录模式只保留「取消私有」：新增私有会导致下次启动拒绝服务。
        if (!noLogin || isPrivate) { entries.push(['priv', isPrivate ? L.privOff : L.privOn]); }
        entries.push(['del', L.del]);
        entries.forEach(function (pair) {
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
            else if (act === 'edit') { openEditModal(item); }
            else if (act === 'priv') {
                post('/navigation/private', { collection: collection, url: url, private: !isPrivate }).then(function (okRes) {
                    if (okRes) { location.reload(); } else { toast(L.failed); }
                });
            }
            else if (act === 'del') {
                openDeleteModal(item, collection, url, name);
            }
        });
        // 锚定到 ⋯ 按钮正下方、右对齐（点击与悬停同一位置）；
        // 先渲染测量宽度再收拢进视口。
        var btn = item.querySelector('.nav-item-more');
        var r = (btn || item).getBoundingClientRect();
        menu.style.visibility = 'hidden';
        document.body.appendChild(menu);
        var mw = menu.offsetWidth;
        var vw = document.documentElement.clientWidth;
        // fixed 定位：坐标相对视口（页面滚动在内部 .page-scroller，window 不再滚动）。
        var left = r.right - mw;
        left = Math.max(4, Math.min(left, vw - mw - 4));
        menu.style.top = (r.bottom + 4) + 'px';
        menu.style.left = left + 'px';
        menu.style.visibility = '';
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

    // 悬停自动弹出（设置开启 + 桌面精细指针）：指针在 ⋯ 上停留 ~150ms 开菜单；
    // 离开按钮与菜单 ~250ms 后关闭——按钮到菜单的小缝隙由关闭延迟覆盖。
    // 拖拽排序进行中不开；点击行为不变（click 在捕捉阶段 close 后立即重开）。
    var hoverMenuOn = script.getAttribute('data-hover-menu') === '1' &&
        window.matchMedia && window.matchMedia('(hover: hover) and (pointer: fine)').matches;
    if (hoverMenuOn) {
        // pending 包装计时器与目标按钮（setTimeout 返回值是数字，不能挂属性）。
        var pending = null, closeTimer = null;
        function cancelPending() {
            if (pending) { clearTimeout(pending.timer); pending = null; }
        }
        function cancelClose() {
            if (closeTimer) { clearTimeout(closeTimer); closeTimer = null; }
        }
        function scheduleClose() {
            cancelClose();
            closeTimer = setTimeout(function () { closeTimer = null; closeMenu(); }, 250);
        }
        document.addEventListener('mouseover', function (e) {
            var btn = e.target.closest ? e.target.closest('.nav-item-more') : null;
            if (btn) {
                if (dragged || draggedGroup) { return; }
                cancelClose();
                // 同一按钮重复 mouseover（子元素间移动）不重置计时。
                if (pending && pending.btn === btn) { return; }
                cancelPending();
                var item = btn.closest('[data-nav-url]');
                var id = setTimeout(function () { pending = null; openMenu(item); }, 150);
                pending = { timer: id, btn: btn };
                return;
            }
            if (menu && menu.contains(e.target)) {
                cancelClose();
                cancelPending();
                return;
            }
            // 移到既非按钮也非菜单的区域：取消待开、计划关闭。
            cancelPending();
            if (menu && !closeTimer) { scheduleClose(); }
        });
        document.addEventListener('mouseout', function (e) {
            var btn = e.target.closest ? e.target.closest('.nav-item-more') : null;
            if (btn) {
                // 移出按钮：若进入菜单则不关（mouseover 已清），否则计划关闭。
                if (pending && pending.btn === btn) { cancelPending(); }
                if (menu && !(e.relatedTarget && menu.contains(e.relatedTarget)) && !closeTimer) { scheduleClose(); }
                return;
            }
            if (menu && menu.contains(e.target) && !(e.relatedTarget && menu.contains(e.relatedTarget))) {
                if (!closeTimer) { scheduleClose(); }
            }
        });
    }

    itemsOf(document).forEach(function (el) {
        var btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'nav-item-more';
        btn.setAttribute('aria-label', 'actions');
        el.appendChild(btn);
        el.classList.add('nav-admin-item');
    });

    // ---------- 分组标题拖拽排序 ----------
    // 拖动 .bookmark-group-title 重排整个分组容器；提交的是分类 ID 序列，
    // 伪分组 ""（未分类）由服务端跳过。
    var draggedGroup = null;
    var groupOrderBeforeDrag = null;

    function groupDropTarget(flow, x, y) {
        // 仅真实分组可作插入目标：统计卡片固定占据位置 1/2，分组不得插到它们前面。
        var els = Array.prototype.slice.call(flow.querySelectorAll('.bookmark-group-container[data-nav-category]'));
        for (var i = 0; i < els.length; i++) {
            if (els[i] === draggedGroup) { continue; }
            var r = els[i].getBoundingClientRect();
            // 光标在该组上半部，或同行左半部，插到它前面（float 多列布局）。
            if (y < r.top + r.height / 2) { return els[i]; }
            if (y < r.bottom && x < r.left + r.width / 2) { return els[i]; }
        }
        return null;
    }

    function sendCategoryOrder(flow, snapshot) {
        var order = [];
        flow.querySelectorAll('.bookmark-group-container[data-nav-category]').forEach(function (g) {
            var id = g.getAttribute('data-nav-category');
            if (id) { order.push(id); }
        });
        if (!order.length || orderSaving) { return; }
        orderSaving = true;
        post('/navigation/categories/reorder', { collection: 'bookmarks', order: order }).then(function (ok) {
            if (ok) {
                toast('分类排序已保存');
                return;
            }
            if (snapshot) { snapshot.forEach(function (group) { flow.appendChild(group); }); }
            toast('排序保存失败，已恢复原顺序，请重试');
        }).catch(function () {
            if (snapshot) { snapshot.forEach(function (group) { flow.appendChild(group); }); }
            toast('排序保存失败，已恢复原顺序，请重试');
        }).then(function () { orderSaving = false; });
    }

    document.querySelectorAll('.bookmark-group-title').forEach(function (t) {
        t.setAttribute('draggable', 'true');
        t.classList.add('nav-group-title-draggable');
        // 组内快速创建按钮
        var add = document.createElement('button');
        add.type = 'button';
        add.className = 'nav-group-add';
        add.title = L.add;
        add.setAttribute('aria-label', L.add);
        // 防止在按钮上按下时误触发标题拖拽
        add.addEventListener('mousedown', function (e) { e.stopPropagation(); });
        add.addEventListener('dragstart', function (e) { e.preventDefault(); e.stopPropagation(); });
        t.appendChild(add);
    });

    document.addEventListener('dragstart', function (e) {
        var t = e.target.closest ? e.target.closest('.bookmark-group-title') : null;
        if (!t) { return; }
        if (orderSaving) { e.preventDefault(); return; }
        draggedGroup = t.closest('.bookmark-group-container');
        if (!draggedGroup) { return; }
        var flow = draggedGroup.closest('.bookmark-groups-flow');
        groupOrderBeforeDrag = Array.prototype.slice.call(flow.querySelectorAll('.bookmark-group-container'));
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
        var flow = draggedGroup.closest('.bookmark-groups-flow');
        sendCategoryOrder(flow, groupOrderBeforeDrag);
        groupOrderBeforeDrag = null;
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

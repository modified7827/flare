(function () {
    // 鼠标中键行为干预：仅在设置为 new/current 时注入。
    // background（默认）不注入本脚本，中键完全是浏览器原生行为。
    // 点击计数由 nav-track 的 auxclick 监听完成——它注册在前，
    // 这里只 preventDefault 不 stopPropagation，计数恰好一次。
    var script = document.currentScript;
    var mode = script ? script.getAttribute('data-mode') : '';
    if (mode !== 'new' && mode !== 'current') { return; }
    function linkOf(target) {
        var a = target.closest ? target.closest('#container-apps a[href], #container-bookmarks a[href]') : null;
        return a;
    }
    // 修饰键（Ctrl/Cmd/Shift/Alt）+中键保持原生，不干预。
    function modified(e) {
        return e.ctrlKey || e.metaKey || e.shiftKey || e.altKey;
    }
    document.addEventListener('mousedown', function (e) {
        if (e.button !== 1 || modified(e)) { return; }
        if (linkOf(e.target)) { e.preventDefault(); } // 阻止自动滚动
    });
    document.addEventListener('auxclick', function (e) {
        if (e.button !== 1 || modified(e)) { return; }
        var a = linkOf(e.target);
        if (!a) { return; }
        e.preventDefault(); // 阻止原生后台标签
        if (mode === 'new') {
            // 手势内同步 window.open 会继承中键的后台标签处置（实证）；
            // 延迟到下个任务后打开则按默认前台新标签——Chromium 瞬时
            // 激活有数秒窗口，setTimeout 0 不会被弹窗拦截（已实证）。
            var href = a.href;
            setTimeout(function () { window.open(href, '_blank', 'noopener'); }, 0);
        } else {
            window.location.href = a.href;
        }
    });
})();

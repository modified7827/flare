// 内网地址浏览器侧探测：服务端在容器/跨网段下够不到的内网目标，
// 由当前浏览器发 no-cors 请求复核可达性——只看网络层通不通，
// 无法读响应内容（跨域不透明），也不发送任何凭据。
(function () {
    var script = document.currentScript;
    if (!script) { return; }
    var L = {
        checking: script.getAttribute('data-l-checking') || 'checking...',
        ok: script.getAttribute('data-l-ok') || 'reachable',
        fail: script.getAttribute('data-l-fail') || 'unreachable'
    };
    var TIMEOUT = 5000;

    function probe(url) {
        var ctrl = new AbortController();
        var timer = setTimeout(function () { ctrl.abort(); }, TIMEOUT);
        return fetch(url, { mode: 'no-cors', credentials: 'omit', signal: ctrl.signal, cache: 'no-store' })
            .then(function () { clearTimeout(timer); return true; })
            .catch(function () { clearTimeout(timer); return false; });
    }

    function runAll() {
        var spans = document.querySelectorAll('[data-probe-url]');
        spans.forEach(function (span) {
            var url = span.getAttribute('data-probe-url');
            span.textContent = L.checking;
            span.removeAttribute('data-probe-ok');
            probe(url).then(function (ok) {
                span.textContent = ok ? L.ok : L.fail;
                span.setAttribute('data-probe-ok', ok ? '1' : '0');
            });
        });
    }

    document.addEventListener('click', function (e) {
        var btn = e.target.closest ? e.target.closest('[data-probe-all]') : null;
        if (!btn) { return; }
        e.preventDefault();
        runAll();
    });
})();

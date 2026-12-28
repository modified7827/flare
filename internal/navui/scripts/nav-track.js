(function () {
    // 点击上报：GET /navigation/hit 由任意可见访客触发（服务端校验 URL
    // 是否属于集合）。用 Image 发请求——页面跳转中也能送达，且不依赖 fetch。
    function hit(el) {
        var zone = el.closest('[data-nav-collection]');
        var url = el.getAttribute('data-nav-url');
        if (!url) { return; }
        var collection = zone ? zone.getAttribute('data-nav-collection') : 'bookmarks';
        (new Image()).src = '/navigation/hit?c=' + encodeURIComponent(collection) + '&u=' + encodeURIComponent(url);
    }
    document.addEventListener('click', function (e) {
        var el = e.target.closest('[data-nav-url]');
        if (el) { hit(el); }
    });
    document.addEventListener('auxclick', function (e) {
        if (e.button !== 1) { return; }
        var el = e.target.closest('[data-nav-url]');
        if (el) { hit(el); }
    });
})();

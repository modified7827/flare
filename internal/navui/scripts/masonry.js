(function () {
  'use strict';
  // 瀑布流补齐：含统计卡片时流容器是行对齐网格，不等高卡片下方留空洞。
  // 1px 行轨 + 按内容高度跨行，稀疏自动放置按 DOM 序填充最矮空位——
  // 统计卡片是 DOM 最前两个子节点，自然占据第 1 行第 1、2 列。
  var flow = document.querySelector('.bookmark-groups-flow');
  if (!flow || !flow.querySelector(':scope > .bookmark-top-card')) return;
  var GAP = 16;
  flow.style.rowGap = '0';
  flow.style.gridAutoRows = '1px';
  flow.style.gridAutoFlow = 'row';
  function span(el) {
    if (el.offsetParent === null && el.offsetHeight === 0) return;
    var height = el.getBoundingClientRect().height;
    if (height <= 0) return;
    var want = 'span ' + (Math.ceil(height) + GAP);
    if (el.style.gridRowEnd !== want) el.style.gridRowEnd = want;
  }
  function place() {
    for (var i = 0; i < flow.children.length; i++) span(flow.children[i]);
  }
  place();
  if (typeof ResizeObserver === 'function') {
    var observer = new ResizeObserver(function () { place(); });
    for (var i = 0; i < flow.children.length; i++) observer.observe(flow.children[i]);
    observer.observe(flow);
  } else {
    window.addEventListener('resize', place);
  }
  // 搜索过滤/分类切换只显隐既有节点：display:none 的子项自动退出网格，
  // 稀疏放置会按新可见集重排，无需额外监听。
}());

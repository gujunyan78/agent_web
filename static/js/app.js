/**
 * app.js - 通用前端交互逻辑
 * 菜单折叠/展开、响应式抽屉菜单、当前菜单高亮
 */
(function () {
    'use strict';

    // ===== Mobile Drawer Menu =====
    var menuToggle = document.getElementById('menuToggle');
    var sidebar = document.getElementById('sidebar');
    var sidebarClose = document.getElementById('sidebarClose');
    var overlay = document.getElementById('sidebarOverlay');

    function openSidebar() {
        if (sidebar) sidebar.classList.add('open');
        if (overlay) overlay.classList.add('active');
    }

    function closeSidebar() {
        if (sidebar) sidebar.classList.remove('open');
        if (overlay) overlay.classList.remove('active');
    }

    if (menuToggle) menuToggle.addEventListener('click', openSidebar);
    if (sidebarClose) sidebarClose.addEventListener('click', closeSidebar);
    if (overlay) overlay.addEventListener('click', closeSidebar);

    // ===== Active Menu Item Highlighting =====
    var currentPath = window.location.pathname;
    var menuLinks = document.querySelectorAll('.sidebar-menu .menu-item a');
    for (var i = 0; i < menuLinks.length; i++) {
        var link = menuLinks[i];
        if (link.getAttribute('href') === currentPath) {
            link.classList.add('active');
        }
    }

    // ===== Captcha Refresh Helper =====
    window.refreshCaptcha = function (imgEl, hiddenInput) {
        if (hiddenInput && imgEl) {
            imgEl.src = '/captcha/' + hiddenInput.value + '.png?' + Date.now();
        }
    };
})();

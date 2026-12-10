(() => {
  const { ic, ib, esc } = U;
  const groups = {
    gode: ['Gode', 'mark', [['info', '关于 gode'], ['gear', '设置…'], null, ['x', '退出']]],
    file: ['文件', 'folder', [['file', '打开文件…', 'Ctrl+O'], ['folderOpen', '打开文件夹…'], ['plus', '新建窗口', 'Ctrl+Shift+N'], null, ['history', '打开最近的项目', '', 'recent'], null, ['x', '关闭', 'Ctrl+W']]],
    edit: ['编辑', 'edit', [['undo', '撤销', 'Ctrl+Z', '', true], ['refresh', '重做', 'Ctrl+Y', '', true], null, ['clip', '剪切', 'Ctrl+X', '', true], ['copy', '复制', 'Ctrl+C', '', true], ['fileText', '粘贴', 'Ctrl+V'], ['trash', '删除', '', '', true], null, ['check', '全选', 'Ctrl+A']]],
    view: ['视图', 'eye', [['cmd', '命令面板…', '', '', false, '', 'palette-open'], ['folder', '文件'], ['search', '搜索'], ['branch', '源代码管理'], ['panelR', '切换右侧面板', 'Ctrl+Alt+B', '', false, '', 'right-panel'], ['folder', '在右侧显示文件树', '', '', false, '', 'right-files'], ['terminal', '在右侧打开终端', '', '', false, '', 'right-open-term'], null, ['max', '切换全屏', 'F11']]],
    window: ['窗口', 'layout', [['minus', '最小化', 'Ctrl+M'], ['x', '关闭窗口']]],
    help: ['帮助', 'info', [['kbd', '快捷键'], ['refresh', '检查更新'], ['shield', '隐私与诊断']]],
  };
  const paletteLabel = '搜索文件、符号与命令';
  const paletteButton = shortcut => ib('search', '', `${paletteLabel} ${shortcut}`, `data-action="palette-open" aria-label="${paletteLabel}" aria-haspopup="dialog"`);
  const historyButtons = () => `<span class="title-history">${ib('arrowL', '', '', 'aria-label="后退" disabled')}${ib('arrow', '', '', 'aria-label="前进" disabled')}</span>`;
  const label = (text, detail) => `<span class="grow ell">${esc(text)}${detail ? `<small class="ell">${esc(detail)}</small>` : ''}</span>`;
  const row = ([icon, text, shortcut, sub, disabled, detail, action], recent) => {
    const rows = sub === 'recent' ? recent : groups[sub]?.[2];
    return `<div class="title-menu-entry"><button class="title-menu-command" role="menuitem" ${disabled ? 'disabled' : ''} ${action ? `data-action="${action}"` : ''} ${rows ? 'aria-haspopup="menu" aria-expanded="false"' : ''}>${ic(icon, 's12')}${label(text, detail)}${shortcut ? `<span class="shortcut">${shortcut}</span>` : ''}${rows ? ic('chevR', 's12') : ''}</button>${rows ? menu(rows, recent) : ''}</div>`;
  };
  const menu = (rows, recent) => `<div class="title-menu-card" role="menu" hidden>${rows.map(item => item ? row(item, recent) : '<div class="title-menu-rule" role="separator"></div>').join('')}</div>`;
  const anchor = (id, face, panel, classes = '') => `<div class="title-menu-anchor ${classes}"><button ${groups[id] ? '' : 'class="ib"'} data-title-menu="${id}" aria-label="${groups[id]?.[0] || { overflow: '应用菜单', layout: '布局', notice: '通知' }[id]}" aria-haspopup="${id === 'layout' || id === 'notice' ? 'dialog' : 'menu'}" aria-expanded="false">${face}</button>${panel}</div>`;
  const layout = () => `<div class="title-menu-card" role="dialog" aria-label="布局" hidden><div class="title-menu-heading">${ic('layout', 's12')}<strong>布局</strong><span class="t3">点一下立即切换布局</span></div>${U.SCHEMES.map((scheme, index) => `<button class="title-menu-command title-menu-layout" data-layout-choice="${scheme.id}"><span class="layout-preview"></span>${label(scheme.name, ['同一平面，细线分隔', '面板浮在底色上，圆润柔和', '图标轨常驻，导航栏只放内容'][index])}<span data-layout-check="${scheme.id}" ${scheme.id === document.body.dataset.scheme ? '' : 'hidden'}>${ic('check', 's12')}</span></button>`).join('')}<p class="d t3" style="padding:8px">也可在设置 → 外观里切换。</p></div>`;
  const emptyNotice = () => `<div class="title-menu-empty">${ic('bell', 's14')}<strong>没有通知</strong><span>新的提醒会显示在这里。</span></div>`;
  const notice = (state) => {
    const message = '<div class="title-menu-message"><strong>未安装 rust-analyzer</strong><small class="d t3">语言智能暂不可用。</small></div>';
    return `<div class="title-menu-card" role="dialog" aria-label="通知" hidden><div class="title-menu-heading">${ic('bell', 's12')}<strong class="grow">通知</strong><button class="btn sm ghost" data-clear-notice ${state === 'empty' ? 'disabled' : ''}>全部清除</button></div><div data-notice-body>${state === 'empty' ? emptyNotice() : message}</div></div>`;
  };

  function render(params, body, rightOpen) {
    const recent = params.get('recent') === 'empty' ? [['history', '尚无最近项目', '', '', true]] : [['folder', 'router-demo', '', '', false, 'D:\\项目\\router-demo']];
    const overflow = Object.entries(groups).map(([id, [title, icon]]) => [icon, title, '', id]);
    const nativeTitle = { empty: 'gode', workspace: '全栈工作区' }[params.get('title')] || 'router-demo';
    const close = params.get('close') === 'confirm' ? IDE.saveBefore('关闭窗口', '', 'class="close-window-confirm"') : '';
    return `<section class="title-menu-spec"><div class="f ai jb g2"><div><h2>顶栏菜单与弹层</h2><p class="t3">预览开合、快捷键与禁用样式，不执行编辑命令。</p></div><label><input type="checkbox" data-menu-narrow ${params.get('narrow') === '1' ? 'checked' : ''}> 窄窗口</label></div>
      <div class="ide-proto-stage ${params.get('narrow') === '1' ? 'compact' : ''}"><div class="ide-proto-window title-menu-demo" data-initial-menu="${esc(params.get('menu') || 'file')}"><div class="ide-proto-content">
        <div class="winbar-spec">${ib('panelL', '', '切换侧栏', 'data-action="side" aria-label="切换侧栏"')}${Object.entries(groups).map(([id, [title, , rows]]) => anchor(id, esc(title), menu(rows, recent), 'title-menu-label')).join('')}${anchor('overflow', ic('more', 's14'), menu(overflow, recent), 'title-menu-overflow')}${historyButtons()}<span class="win-drag" aria-hidden="true"></span>
          ${paletteButton('Ctrl+K')}${anchor('layout', ic('layout', 's14'), layout(), 'title-menu-wide')}${ib('panelB', '', '切换底部面板', 'data-action="panel" aria-label="切换底部面板"')}<button class="ib ${rightOpen ? 'on' : ''}" data-action="right-panel" aria-label="右侧面板" aria-expanded="${rightOpen}" title="右侧面板">${ic('panelR', 's14')}</button>${anchor('notice', ic('bell', 's14'), notice(params.get('notice')), 'title-menu-wide')}${ib('gear', '', '设置', 'data-action="appearance" aria-label="设置"')}
          <span class="win-caption" aria-hidden="true"><button tabindex="-1">${ic('minus', 's12')}</button><button tabindex="-1">${ic('max', 's12')}</button><button tabindex="-1">${ic('x', 's12')}</button></span></div>${body}
      </div></div></div><p class="t3">窗口内菜单与布局 / 通知面板跟随主题；系统菜单仍保留系统外观。用鼠标或方向键打开子菜单，按 Esc 返回。</p><p class="t3">系统窗口标题（任务栏和切换器）：<strong>${nativeTitle}</strong></p>${close}</section>`;
  }

  function bind(container) {
    const demo = container.querySelector('.title-menu-demo');
    const closing = container.querySelector('.close-window-confirm');
    if (closing) {
      closing.addEventListener('click', event => { if (event.target.closest('[data-leave]')) closing.close(); });
      closing.showModal();
    }
    const show = (button, open) => {
      button.setAttribute('aria-expanded', open);
      const panel = button.nextElementSibling;
      panel.hidden = !open;
      if (open && panel.parentElement.classList.contains('title-menu-entry')) {
        panel.classList.remove('flip');
        panel.style.transform = '';
        const frame = demo.getBoundingClientRect();
        let box = panel.getBoundingClientRect();
        if (box.right > frame.right - 6 && button.getBoundingClientRect().left - box.width >= frame.left + 6) panel.classList.add('flip');
        box = panel.getBoundingClientRect();
        if (box.right > frame.right - 6) panel.style.transform = `translateX(${frame.right - 6 - box.right}px)`;
      }
      if (!open) for (const child of panel.querySelectorAll('button[aria-expanded="true"]')) show(child, false);
    };
    const roots = () => [...demo.querySelectorAll('[data-title-menu][aria-expanded="true"]')];
    const close = () => roots().forEach(button => show(button, false));
    const initial = [...demo.querySelectorAll('[data-title-menu]')].find(button => button.dataset.titleMenu === demo.dataset.initialMenu);
    if (initial || demo.dataset.initialMenu === 'overflow') show(initial?.offsetParent ? initial : demo.querySelector('[data-title-menu="overflow"]'), true);
    container.querySelector('[data-menu-narrow]').onchange = event => {
      close();
      demo.parentElement.classList.toggle('compact', event.target.checked);
      const fileMenu = demo.querySelector('[data-title-menu="file"]');
      show(fileMenu.offsetParent ? fileMenu : demo.querySelector('[data-title-menu="overflow"]'), true);
    };
    demo.addEventListener('click', event => {
      const root = event.target.closest('[data-title-menu]');
      if (root) {
        const open = root.getAttribute('aria-expanded') !== 'true';
        close();
        show(root, open);
        return;
      }
      const item = event.target.closest('[role="menuitem"]');
      if (item?.hasAttribute('aria-expanded')) {
        const open = item.getAttribute('aria-expanded') !== 'true';
        for (const sibling of item.parentElement.parentElement.querySelectorAll(':scope > .title-menu-entry > button[aria-expanded="true"]')) show(sibling, false);
        show(item, open);
        return;
      }
      const layoutChoice = event.target.closest('[data-layout-choice]');
      if (layoutChoice) {
        document.body.dataset.scheme = layoutChoice.dataset.layoutChoice;
        for (const mark of demo.querySelectorAll('[data-layout-check]')) mark.hidden = mark.dataset.layoutCheck !== layoutChoice.dataset.layoutChoice;
      }
      const clearNotice = event.target.closest('[data-clear-notice]');
      if (clearNotice) {
        demo.querySelector('[data-notice-body]').innerHTML = emptyNotice();
        clearNotice.disabled = true;
      }
      if (item || layoutChoice || !event.target.closest('.title-menu-card')) close();
    });
    demo.addEventListener('keydown', event => {
      const target = event.target;
      const panel = target.closest('.title-menu-card');
      const siblings = menu => [...menu.querySelectorAll(':scope > .title-menu-entry > button:not(:disabled)')];
      if (event.key === 'Escape') {
        const trigger = panel?.previousElementSibling || roots()[0];
        if (trigger) { show(trigger, false); trigger.focus(); event.preventDefault(); }
      } else if (target.matches('[aria-haspopup="menu"]') && (event.key === 'ArrowRight' && panel || event.key === 'ArrowDown' && !panel)) {
        if (target.getAttribute('aria-expanded') !== 'true') target.click();
        siblings(target.nextElementSibling)[0]?.focus();
        event.preventDefault();
      } else if (panel && ['ArrowUp', 'ArrowDown'].includes(event.key)) {
        const items = siblings(panel);
        if (items.length) items[(items.indexOf(target) + (event.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length].focus();
        event.preventDefault();
      } else if (event.key === 'ArrowLeft' && panel?.parentElement.classList.contains('title-menu-entry')) {
        show(panel.previousElementSibling, false);
        panel.previousElementSibling.focus();
        event.preventDefault();
      }
    });
  }
  window.TITLE_MENUS = { render, bind, paletteButton, historyButtons };
})();

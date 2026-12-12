(() => {
  const { ic, btn, ib, tag, rust, esc } = U;
  const tabs = [['router.rs', 'code', 'src/router.rs'], ['router_test.rs', 'code', 'tests/router_test.rs'], ['Cargo.toml', 'gear', 'Cargo.toml']];
  const attr = value => esc(value).replace(/"/g, '&quot;');
  const tabPath = (path, roots = []) => {
    if (/^(?:\/|[A-Za-z]:[\\/]|\\\\)/.test(path)) return path;
    return roots.includes(path.split('/')[0]) ? `/demo/${path}` : `/demo/router-demo/${path}`;
  };
  const pathAttrs = (path, roots) => `tabindex="0" aria-description="${attr(tabPath(path, roots))}"`;
  const createdTab = (path, opts) => `<div class="etab on" ${pathAttrs(path, opts.roots)}>${ic('file', 's12')}<span class="nm">${esc(path.split(/[\\/]/).pop())}</span>${opts.readOnly ? tag('只读') : ''}<button class="x" type="button" data-action="tree-created-close" aria-label="关闭 ${attr(path)}">${ic('x', 's12')}</button></div>`;
  const createdView = path => {
    const sample = tabs.find(([, , file]) => file === path);
    return sample ? IDE.fileView({ file: sample[0] }) : `<div class="crumbs">${ic('file', 's12')}<b>${esc(path)}</b></div><div class="code"><div class="gut"><div>1</div></div><div class="src"></div></div>`;
  };
  const conflictLines = (kind, lines) => lines.map(line => `<div class="${kind}">${rust(line)}</div>`).join('');
  const conflict = () => `<div class="cf-head">${ic('merge', 's16 c-err')}<b class="grow ell">router.rs</b>${tag('2 处冲突 · 已解决 0', 'err')}${btn('标记为已解决', 'sm', 'check')}</div>
    <div class="cf-wrap"><div class="cf-act">${ib('chevL', 'sm', '上一处')}${ib('chevR', 'sm', '下一处')}<span class="grow t2">冲突 1 / 2 · 第 17–20 行</span>${btn('接受当前', 'ghost')}${btn('接受传入', 'ghost')}${btn('接受双方', 'ghost')}${btn('比较', 'ghost', 'diff')}</div>
      <div class="cf-two"><div class="cf-pane"><div class="cf-ph"><span class="dot ok"></span><b class="t2">当前更改</b><span>main</span></div><div class="cf-code">${conflictLines('cur', ['    pub fn match_path(&self, path: &str) -> Option<&Handler> {', '        let key = normalize(path);', '        self.routes.get(&key).or(self.fallback.as_ref())', '    }'])}</div></div>
        <div class="cf-pane"><div class="cf-ph"><span class="dot info"></span><b class="t2">传入更改</b><span>feat/auth</span></div><div class="cf-code">${conflictLines('inc', ['    pub fn match_path(&self, path: &str, auth: &Auth) -> Option<&Handler> {', '        let h = self.routes.get(path)?;', '        auth.check(h).then_some(h)', '    }'])}</div></div></div>
      <div class="cf-ph">${ic('merge', 's12')}<b class="t2">结果</b><span class="grow"></span><span class="t4">可编辑 · 接受操作后会自动重算</span></div>
      <div class="cf-res scroll"><textarea class="inp mono" aria-label="合并结果">    // 选一边,或接受双方后手动编辑</textarea></div></div>`;
  const tabStrip = (opts = {}) => `<div class="etabs">${(opts.empty ? [] : opts.treeClosePreview ? tabs.slice(0, 1) : tabs).map(([name, icon, path], index) => {
    if (path === opts.createdFile) return '';
    const state = index === 0 ? opts.previewTab : '';
    const close = opts.treeClosePreview ? `<button type="button" class="x" aria-label="关闭 ${name}" data-action="tree-file-close">${ic('x', 's12')}</button>` : `<span class="x">${state === 'edited' ? '<span class="mod" title="未保存修改"></span>' : ic('x', 's12')}</span>`;
    return `<div class="etab${index === 0 && !opts.untitled && !opts.createdFile ? ' on' : ''}${state === 'clean' ? ' pv' : ''}" data-action="untitled-back" ${pathAttrs(path)}>${U.fi(name, '', false, false, icon)}<span class="nm">${name}</span>${close}</div>`;
  }).join('')}${opts.createdFile ? createdTab(opts.createdFile, opts) : ''}${(opts.untitledTabs || []).map(tab => `<div class="etab${tab === opts.untitled ? ' on' : ''}" data-untitled-tab="${tab.number}">${ic('file', 's12')}<span class="nm">Untitled-${tab.number}</span><span class="x">${tab.text ? '<span class="mod" title="未保存修改"></span>' : ic('x', 's12')}</span></div>`).join('')}<div class="etab-blank" title="双击新建未命名文件"></div><div class="etab-tools">${ib('cols', 'sm', '向右拆分')}${ib('more', 'sm', '更多')}</div></div>`;
  const untitledNotice = tab => tab.mode === 'saving' ? '<div class="untitled-status" role="status">正在保存…</div>' : tab.mode === 'error' ? '<div class="untitled-status" role="alert"><span class="c-err grow">保存失败：没有写入权限</span><button class="btn sm ghost" data-action="untitled-retry">重试</button></div>' : tab.mode === 'restored' ? '<div class="draft-note" role="status">已恢复未命名草稿。首次保存时请选择文件位置。</div>' : '';
  const untitledView = tab => `<div class="crumbs">${ic('file', 's12')}<b>Untitled-${tab.number}</b></div>${untitledNotice(tab)}<div class="code"><div class="gut"><div>1</div></div><textarea class="src untitled-text" aria-label="未命名文件正文" spellcheck="false">${esc(tab.text)}</textarea></div>`;
  const html = (opts = {}) => `<div class="ws-in">${tabStrip(opts)}<div class="ws-body">${opts.untitled ? untitledView(opts.untitled) : opts.createdFile ? createdView(opts.createdFile) : IDE.fileView(Object.assign({ file: tabs[0][0] }, opts))}</div>${opts.panel ? IDE.bpanel(opts.panel) : ''}</div>`;
  const renameExample = name => {
    const go = name.endsWith('.go');
    const word = (token, text) => go ? `<span style="color:var(--syn-${token})">${text}</span>` : text;
    const lines = [`${word('kw', 'package')} main`, '', `${word('kw', 'func')} ${word('fn', 'main')}() {`, `    ${word('fn', 'println')}(${word('str', '"你好"')})`, '}'];
    const pane = `<div class="ws-in">${tabStrip({ empty: true, createdFile: name })}<div class="ws-body"><div class="crumbs">${ic('file', 's12')}<b>${esc(name)}</b><span class="grow"></span>${go ? 'Go' : '纯文本'}</div><div class="code"><div class="gut">${lines.map((_, index) => `<div>${index + 1}</div>`).join('')}</div><div class="src">${lines.map(line => `<div>${line}</div>`).join('')}</div></div></div></div>`;
    return `<div class="rename-example">${pane}${pane}</div>`;
  };
  const pathTip = document.createElement('div');
  pathTip.className = 'etab-path-tip';
  pathTip.setAttribute('role', 'tooltip');
  let tipTimer;
  const hidePathTip = () => { clearTimeout(tipTimer); pathTip.remove(); };
  const pathTab = node => node?.closest?.('.etab [title], .etab .tag, .etab button') ? null : node?.closest?.('.etab[aria-description]');
  function showPathTip(tab) {
    const frame = tab.closest('.ide-proto-window');
    if (!frame?.isConnected) return;
    pathTip.textContent = tab.getAttribute('aria-description');
    frame.append(pathTip);
    const bounds = frame.getBoundingClientRect(), anchor = tab.getBoundingClientRect();
    const left = anchor.left - bounds.left + (anchor.width - pathTip.offsetWidth) / 2;
    const below = anchor.bottom - bounds.top + 6;
    pathTip.style.left = `${Math.max(8, Math.min(left, bounds.width - pathTip.offsetWidth - 8))}px`;
    pathTip.style.top = `${below + pathTip.offsetHeight <= bounds.height - 8 ? below : Math.max(8, anchor.top - bounds.top - pathTip.offsetHeight - 6)}px`;
  }
  document.addEventListener('pointerover', event => {
    const tab = pathTab(event.target);
    if (event.pointerType !== 'touch' && tab && tab !== pathTab(event.relatedTarget)) {
      hidePathTip();
      tipTimer = setTimeout(() => showPathTip(tab), 600);
    }
  });
  document.addEventListener('pointerout', event => { if (pathTab(event.target) !== pathTab(event.relatedTarget)) hidePathTip(); });
  document.addEventListener('focusin', event => { if (event.target.matches('.etab[aria-description]:focus-visible')) { hidePathTip(); showPathTip(event.target); } });
  document.addEventListener('focusout', hidePathTip);
  document.addEventListener('pointerdown', hidePathTip);
  document.addEventListener('keydown', event => { if (event.key === 'Escape') hidePathTip(); });
  document.addEventListener('scroll', hidePathTip, true);
  window.addEventListener('resize', hidePathTip);
  window.WS = { html, conflict, tabStrip, renameExample };
})();

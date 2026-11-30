(() => {
  const { ic, btn, ib, tag, rust } = U;
  const tabs = [['router.rs', 'code'], ['router_test.rs', 'code'], ['Cargo.toml', 'gear']];
  const conflictLines = (kind, lines) => lines.map(line => `<div class="${kind}">${rust(line)}</div>`).join('');
  const conflict = () => `<div class="cf-head">${ic('merge', 's16 c-err')}<b class="grow ell">router.rs</b>${tag('2 处冲突 · 已解决 0', 'err')}${btn('标记为已解决', 'sm', 'check')}</div>
    <div class="cf-wrap"><div class="cf-act">${ib('chevL', 'sm', '上一处')}${ib('chevR', 'sm', '下一处')}<span class="grow t2">冲突 1 / 2 · 第 17–20 行</span>${btn('接受当前', 'ghost')}${btn('接受传入', 'ghost')}${btn('接受双方', 'ghost')}${btn('比较', 'ghost', 'diff')}</div>
      <div class="cf-two"><div class="cf-pane"><div class="cf-ph"><span class="dot ok"></span><b class="t2">当前更改</b><span>main</span></div><div class="cf-code">${conflictLines('cur', ['    pub fn match_path(&self, path: &str) -> Option<&Handler> {', '        let key = normalize(path);', '        self.routes.get(&key).or(self.fallback.as_ref())', '    }'])}</div></div>
        <div class="cf-pane"><div class="cf-ph"><span class="dot info"></span><b class="t2">传入更改</b><span>feat/auth</span></div><div class="cf-code">${conflictLines('inc', ['    pub fn match_path(&self, path: &str, auth: &Auth) -> Option<&Handler> {', '        let h = self.routes.get(path)?;', '        auth.check(h).then_some(h)', '    }'])}</div></div></div>
      <div class="cf-ph">${ic('merge', 's12')}<b class="t2">结果</b><span class="grow"></span><span class="t4">可编辑 · 接受操作后会自动重算</span></div>
      <div class="cf-res scroll"><textarea class="inp mono" aria-label="合并结果">    // 选一边,或接受双方后手动编辑</textarea></div></div>`;
  const html = (opts = {}) => `<div class="ws-in"><div class="etabs">${tabs.map(([name, icon], index) => {
    const state = index === 0 ? opts.previewTab : '';
    return `<div class="etab${index === 0 ? ' on' : ''}${state === 'clean' ? ' pv' : ''}">${ic(icon, 's12')}<span class="nm">${name}</span><span class="x">${state === 'edited' ? '<span class="mod" title="未保存修改"></span>' : ic('x', 's12')}</span></div>`;
  }).join('')}<div class="etab-tools">${ib('cols', 'sm', '向右拆分')}${ib('more', 'sm', '更多')}</div></div><div class="ws-body">${IDE.fileView(Object.assign({ file: tabs[0][0] }, opts))}</div>${opts.panel ? IDE.bpanel(opts.panel) : ''}</div>`;
  window.WS = { html, conflict };
})();

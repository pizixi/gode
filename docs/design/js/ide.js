/* 设计稿 v3 · IDE 部件:编辑器、底部面板、文件树、搜索、源代码管理(导航栏与工作区底部面板复用这里的树与终端)
   @author ixxxxoooo */
(function () {
  const { ic, btn, ib, chip, tag, cnt, kbd, rust } = U;
  const IDE = {};

  const mdLines = '# 交接记录\n\n负责人：文档组\n状态：**待复核**\n下一步：检查示例。\n\n> 保留段内换行。\n> 空行仍然分段。\n\n- 核对配置\n  在本地确认结果。\n- 提交变更';
  const mdMarkers = '发布检查\n========\n\n* __核对版本__\n* _确认平台_\n\n阅读**[项目手册](markdown-guide.md)**。';
  IDE.markdownView = (state, path, dark) => {
    const mode = state.markdown, mixed = mode.startsWith('mixed');
    const name = path?.split('/').pop() || (mixed ? '交接手册.md' : mode === 'lines' ? '交接记录.md' : mode === 'markers' ? 'markdown-markers.md' : '文档预览.md');
    const bar = `<div class="etabs"><span class="etab on">${U.fi(name)}${U.esc(name)}</span></div><div class="crumbs"><b class="ell">${U.esc(name)}</b><span class="r">${ib('cols', '', '并排编辑 Markdown', 'data-action="md-split"')}${U.seg(['所见即所得', '源码'], Number(state.mdSource), '', 'md-view')}Markdown　UTF-8</span></div>`;
    if (state.mdSource) {
      const source = state.mdSourceExample ?? (mode === 'empty' ? '' : mode === 'large' ? IDE.longMarkdownCode : mode === 'lines' ? mdLines : mixed ? '<div align="center">\n\n<h1>交接手册</h1>\n\n适用于 **所有维护者** · [操作步骤](#操作步骤)\n\n</div>' : '# 项目手册\n\n这是含有 **粗体**、*斜体*、~~废弃说明~~、`行内代码` 和[检查清单](#检查清单)的文档。\n\n## 快速开始\n\n~~~go\nfunc main() {\n\tfmt.Println("文档预览")\n}\n~~~\n\n### 检查清单\n\n1. 准备环境\n   - 安装工具\n2. 启动项目');
      const lines = (mode === 'markers' ? mdMarkers : source).split('\n');
      return bar + `<div class="code"><div class="gut">${lines.map((_, index) => `<div class="ln">${index + 1}</div>`).join('')}</div><div class="src-wrap"><div class="src">${lines.map(line => `<div class="ln">${U.esc(line) || '&nbsp;'}</div>`).join('')}</div></div></div>`;
    }
    if (mode === 'lines') return bar + '<article class="md-page md-guide" contenteditable="true" aria-label="Markdown 文档"><h1>交接记录</h1><p>负责人：文档组<br>状态：<strong>待复核</strong><br>下一步：检查示例。</p><blockquote>保留段内换行。<br>空行仍然分段。</blockquote><ul><li>核对配置<br>在本地确认结果。</li><li>提交变更</li></ul></article>';
    if (mode === 'markers') {
      const note = state.mdNoteOff ? '' : `<div class="draft-note" role="status" style="background:var(--fill-1)">${ic('info', 's12')}<span class="grow">在所见即所得模式下编辑时，1 个段落的 Markdown 写法可能改变。</span><button class="btn sm" data-act="md-view" data-i="1">用源码编辑</button><button class="btn ghost sm" data-action="md-dismiss">知道了</button></div>`;
      return bar + note + '<article class="md-page md-guide" contenteditable="true" aria-label="Markdown 文档"><h1>发布检查</h1><ul><li><strong>核对版本</strong></li><li><em>确认平台</em></li></ul><p>阅读<strong><a>项目手册</a></strong>。</p></article>';
    }
    return bar + (mixed ? IDE.mixedMarkdown(mode, dark) : IDE.markdownGuide(mode, state.mdPart, state.mdCodeEdit));
  };

  IDE.mixedMarkdown = (mode, dark) => {
    const diagram = mode === 'mixed-missing' ? '<span class="md-image-note">示意图 · 图片不可用 <button class="btn sm" data-action="md-image-retry">重试</button></span>' : mode === 'mixed-loading' ? '<span class="md-image-note" role="status">示意图 · 正在载入图片…</span>' : `<svg viewBox="0 0 240 160" width="160" class="md-figure" role="img" aria-label="示意图"><rect width="240" height="160" rx="24" fill="${dark ? '#293653' : '#e8eeff'}"/><circle cx="84" cy="80" r="40" fill="#4f6bed"/><rect x="132" y="48" width="64" height="64" rx="12" fill="#f5a524"/></svg>`;
    return `<article class="md-guide md-page md-mixed"><header><h1>交接手册</h1><p>适用于 <strong>所有维护者</strong> · <a href="#md-steps">操作步骤</a></p>${diagram}<div class="md-image-row"><a class="md-image-note" href="https://example.org/status" title="外部图片未加载 · 打开链接">服务状态</a><span class="md-image-note" title="外部图片未加载">文档版本</span></div></header><p class="md-align-end">维护组 · 交接记录</p><h2 id="md-steps">操作步骤</h2><ol><li>检查工作区。</li><li>核对变更记录。</li></ol><details ${mode === 'mixed-open' ? 'open' : ''}><summary>展开操作示例</summary>${mdCodeCard('Shell', 'git status --short', true)}<details><summary>更多说明</summary><p>命令只读取当前状态。</p></details></details></article>`;
  };

  IDE.longMarkdownCode = '保留缩进：\t这条记录包含完整的内容。\n'.repeat(210) + '最后一行\n';
  function mdCodeCard(lang, text, codeEdit, pages = '') {
    const body = codeEdit
      ? `<div class="md-code-edit"><pre><code contenteditable="plaintext-only" spellcheck="false" aria-label="编辑代码块">${text}</code></pre></div>`
      : `${pages}<pre><code>${text}</code></pre>`;
    const label = codeEdit ? `<button class="btn ghost sm" data-action="md-language" title="修改代码块语言"><strong>${lang}</strong>${ic('chevD', 's12')}</button>` : `<strong>${lang}</strong>`;
    return `<section class="md-code-card" ${pages && !codeEdit ? 'data-large="1"' : ''}><header>${ic('code', 's12')}${label}<span class="grow"></span><button class="btn ghost sm" data-action="md-copy-code" title="复制完整代码">复制</button></header>${body}</section>`;
  }

  IDE.pickCodeLanguage = (button, query = '') => {
    const languages = ['纯文本', 'Go', 'JavaScript', 'TypeScript', 'JSON', 'Python', 'Rust', 'C', 'C++', 'Java', 'Kotlin', 'C#', 'Shell', 'YAML', 'TOML', 'SQL', 'HTML', 'CSS', 'Markdown', 'Mermaid'];
    const aliases = {js: 'JavaScript', ts: 'TypeScript', py: 'Python', rs: 'Rust', sh: 'Shell', bash: 'Shell', cpp: 'C++', text: '纯文本'};
    const title = button.querySelector('strong'), header = button.parentElement;
    const field = document.createElement('div');
    field.className = 'md-lang-field';
    field.innerHTML = '<input role="combobox" aria-expanded="true" aria-label="代码块语言" placeholder="搜索或输入语言"><div class="pop fc" role="listbox"></div>';
    button.hidden = true;
    button.after(field);
    const input = field.firstChild, list = field.lastChild;
    const close = () => { field.remove(); button.hidden = false; };
    const choose = lang => {
      close();
      if (title.textContent === lang) return;
      const before = title.textContent;
      title.textContent = lang;
      header.querySelector('.md-undo')?.remove();
      const undo = document.createElement('button');
      undo.className = 'btn ghost sm md-undo';
      undo.textContent = '撤销';
      undo.onclick = () => { title.textContent = before; undo.remove(); };
      header.lastElementChild.before(undo);
    };
    let current;
    const highlight = i => {
      current?.classList.remove('active');
      current = list.children[i];
      current?.classList.add('active');
      current?.scrollIntoView({block: 'nearest'});
    };
    input.oninput = () => {
      const text = input.value.trim(), q = text.toLowerCase();
      const matches = languages.filter(lang => lang.toLowerCase().includes(q) || aliases[q] === lang);
      if (/^\w[\w+#.-]{0,47}$/.test(text) && !aliases[q] && !matches.some(lang => lang.toLowerCase() === q)) matches.push(text);
      list.replaceChildren();
      for (const lang of matches) {
        const option = document.createElement('button');
        option.className = 'row';
        option.textContent = (languages.includes(lang) ? lang : '使用 ' + lang) + (lang === title.textContent ? '　✓' : '');
        option.onmousedown = e => e.preventDefault();
        option.onclick = () => choose(lang);
        list.append(option);
      }
      if (!matches.length) list.textContent = '请输入单个语言标记，最多 48 个字符';
      highlight(0);
    };
    input.onblur = close;
    input.onkeydown = e => {
      if (e.isComposing) return;
      if (e.key === 'Escape') { close(); button.focus(); }
      else if (e.key === 'Enter') current?.click();
      else if (['ArrowDown', 'ArrowUp'].includes(e.key)) {
        const i = [...list.children].indexOf(current);
        highlight(Math.max(0, Math.min(list.childElementCount - 1, i + (e.key === 'ArrowUp' ? -1 : 1))));
      } else return;
      e.preventDefault();
      e.stopPropagation();
    };
    input.value = query;
    input.focus();
    input.oninput();
  };

  IDE.markdownGuide = (mode, part, codeEdit = false) => {
    if (mode === 'loading') return '<div class="draft-note" role="status">正在排版 Markdown…</div>';
    if (mode === 'error') return '<div class="draft-note" role="alert"><span class="grow">未能排版 Markdown，原文未修改。</span><button class="btn sm" data-action="md-retry">重试</button></div>';
    if (mode === 'notes' || mode === 'notes-edit') {
      const body = mode === 'notes-edit'
        ? '<textarea class="md-fragment" aria-label="编辑 Markdown 区块">见[项目手册][guide]和脚注[^1]。</textarea>'
        : `<button class="btn ghost sm" style="float:right" data-action="md-edit-fragment" title="编辑此段">${ic('edit', 's12')}</button><p>见<a>项目手册</a>和脚注<sup>1</sup>。</p>`;
      return `<article class="md-page md-guide"><h1 contenteditable="true">引用与脚注</h1>${body}<hr><p>1. 引用在整篇文档中解析。</p></article>`;
    }
    const code = (lang, text, pages) => mdCodeCard(lang, text, codeEdit, pages);
    if (mode === 'large') {
      const source = IDE.longMarkdownCode, half = source.indexOf('\n', source.length / 2) + 1;
      const pages = `<div class="dv-bar"><span>大代码块 · ${part + 1} / 2</span><button class="btn sm" data-action="md-page-prev" ${part ? '' : 'disabled'}>上一段</button><button class="btn sm" data-action="md-page-next" ${part ? 'disabled' : ''}>下一段</button></div>`;
      return `<article class="md-page md-guide"><h1>长代码示例</h1>${code('纯文本', U.esc(codeEdit ? source : part ? source.slice(half) : source.slice(0, half)), pages)}</article>`;
    }
    const example = code('Go', '<b>func</b> <span class="md-fn">main</span>() {\n\tfmt.<span class="md-fn">Println</span>(<em>"文档预览"</em>)\n}');
    return `<article class="md-page md-guide">${mode === 'empty' ? '<p class="t3">开始写点什么……</p>' : `<h1 contenteditable="true">项目手册</h1><p contenteditable="true">这是含有 <strong>粗体</strong>、<em>斜体</em>、<del>废弃说明</del>、<code>行内代码</code> 和<a href="#md-checklist">检查清单</a>的文档。</p><h2 contenteditable="true">快速开始</h2>${example}<h3 id="md-checklist" contenteditable="true">检查清单</h3><ol contenteditable="true"><li>准备环境<ul><li>安装工具</li></ul></li><li>启动项目</li></ol><p>☑ 完成配置　☐ 检查输出</p><blockquote>配置与示例可以一起阅读。</blockquote><aside><strong>提示</strong><p>窄分栏也可以横向查看完整代码行。</p></aside><hr><h2>其他格式</h2>${code('纯文本', '列一\t列二\n保留缩进、空行和标点。')}<p>公式保留 TeX 表达式；图片不可用时保留替代文字。</p>`}</article>`;
  };

  IDE.tablePreview = ({ tablePreview: kind, tablePart: part, tableCell: cell }) => {
    const large = kind === 'large', md = large || kind === 'md', empty = kind === 'empty';
    const rows = [['接口', '说明'], ['GET /users', '列出全部用户，保留完整的筛选条件、排序说明与分页地址。窄窗内这段话自然换行，不用拖动列边界。'], ['POST /users', '保留引号、逗号，以及\n字段内部的换行。']];
    if (large || kind === 'long') rows[1][1] = rows[1][1].repeat(32) + '字段末尾仍然可以阅读。';
    const attr = value => U.esc(value).replaceAll('"', '&quot;');
    const table = `<table class="preview-cell-grid">${rows.map((cells, ri) => `<tr>${cells.map((value, ci) => `<td data-table-cell="${ri}:${ci}" title="${attr(value.length > 300 ? value.slice(0, 300) + '… 右键查看单元格全文' : value)}"><span class="ell">${U.esc(value)}</span></td>`).join('')}</tr>`).join('')}</table>`;
    const paged = (first, last) => `<div class="f ai g1"><button class="btn sm" data-action="table-part-prev" ${part ? '' : 'disabled'}>上一段</button>${part + 1} / 2<button class="btn sm" data-action="table-part-next" ${part ? 'disabled' : ''}>下一段</button><button class="btn sm" data-action="table-copy" data-full="${U.esc(first + last)}">复制全文</button></div><pre>${U.esc(part ? last : first)}</pre>`;
    const value = cell ? rows[cell[0]]?.[cell[1]] : undefined;
    const detail = value !== undefined ? `<dialog id="table-cell-detail" aria-label="单元格全文"><div class="dlg"><strong>单元格全文</strong>${value.length > 1400 ? paged(value.slice(0, 1400), value.slice(1400)) : `<p>${U.esc(value)}</p>`}<button class="btn" data-action="table-cell-close">关闭</button></div></dialog>` : '';
    const grid = kind === 'md' ? '<div id="md-grid"></div>' : table;
    return `<div class="etabs"><span class="etab on">${md ? '接口.md' : '接口.csv'}</span></div><div class="table-reading${md ? ' md-page' : ''}">${empty ? '这张表是空的' : md ? `<h2>接口</h2>${grid}<p>以上接口都返回 JSON。</p>` : table}${detail}</div>`;
  };

  IDE.mdGrid = (box, mode) => {
    let rows = [['方法', '路径', '说明'], ['GET', '/users', '用户列表'], ['POST', '/users', '新建用户']];
    if (mode === 'empty') rows.length = 1;
    if (mode === 'wide') rows.forEach(row => row.push('状态', '负责人', '更新时间', '返回格式', '备注', '示例'));
    let align = rows[0].map(() => ''), undo;
    const cell = (r, c) => box.querySelector(`[data-pos="${r}:${c}"]`);
    const change = (fn, r, c) => {
      undo = structuredClone({rows, align});
      fn();
      draw();
      cell(r, c)?.focus();
    };
    const paste = (r, c, text) => {
      const data = text.replace(/\r\n?/g, '\n').replace(/\n$/, '').split('\n').map(line => line.split('\t'));
      const width = Math.max(align.length, c + data[0].length), height = Math.max(rows.length, r + data.length);
      if (width * height > 2048 || data.some(row => row.length !== data[0].length)) {
        box.querySelector('.md-grid-tools span').textContent = '未粘贴，请检查列数或减小数据范围';
        return;
      }
      change(() => {
        while (align.length < width) { align.push(''); rows.forEach(row => row.push('')); }
        while (rows.length < height) rows.push(align.map(() => ''));
        data.forEach((row, i) => row.forEach((v, j) => { rows[r+i][c+j] = v; }));
      }, r+data.length-1, c+data[0].length-1);
    };
    function draw() {
      box.innerHTML = `<div class="md-grid-scroll"><table class="preview-cell-grid">${rows.map((row, r) => `<tr>${row.map((value,c) => `<td><div><span data-pos="${r}:${c}" style="text-align:${align[c] || 'start'}" contenteditable="plaintext-only">${U.esc(value)}</span>${r ? '' : ib('chevD', '', '列操作', 'data-col="'+c+'"')}</div></td>`).join('')}<td>${r ? ib('more', '', '行操作', 'data-row="'+r+'"') : ib('copy', '', '复制为 Markdown', 'data-copy-md')}</td></tr>`).join('')}</table></div>
        <div class="md-grid-tools"><button class="btn sm ghost" data-add-row>＋ 添加行</button><button class="btn sm ghost" data-add-col>＋ 添加列</button>${undo ? '<button class="btn sm ghost" data-undo>撤销</button>' : ''}<span class="t3 fs-cap">Tab 换格 · Enter 换行 · Esc 取消</span></div>`;
      box.querySelector('[data-add-row]').onclick = () => change(() => rows.push(align.map(() => '')), rows.length, 0);
      box.querySelector('[data-add-col]').onclick = () => change(() => { rows.forEach(row => row.push('')); align.push(''); }, 0, align.length);
      box.querySelector('[data-copy-md]').onclick = () => {
        const data = rows.slice();
        data.splice(1, 0, align.map(a => ({start:':---', center:':---:', end:'---:'})[a] || '---'));
        navigator.clipboard?.writeText(data.map(row => '| ' + row.join(' | ') + ' |').join('\n'));
      };
      if (undo) box.querySelector('[data-undo]').onclick = () => { ({rows, align} = undo); undo = null; draw(); };
      for (const field of box.querySelectorAll('[data-pos]')) {
        const [r, c] = field.dataset.pos.split(':').map(Number);
        field.onfocus = () => { field.dataset.original = field.textContent; };
        field.oninput = () => { rows[r][c] = field.textContent; undo = null; box.querySelector('[data-undo]')?.remove(); };
        field.onpaste = e => {
          const text = e.clipboardData.getData('text/plain');
          if (!text.includes('\t')) return;
          e.preventDefault();
          paste(r, c, text);
        };
        field.onkeydown = e => {
          if (e.isComposing || !['Escape','Tab','Enter'].includes(e.key)) return;
          e.preventDefault();
          if (e.key === 'Escape') { field.textContent = rows[r][c] = field.dataset.original; field.blur(); return; }
          const i = r * align.length + c + (e.shiftKey ? -1 : 1) * (e.key === 'Tab' ? 1 : align.length);
          const nr = Math.floor(i / align.length), nc = i % align.length;
          if (nr === rows.length) change(() => rows.push(align.map(() => '')), nr, nc);
          else cell(nr, nc)?.focus();
        };
        field.oncontextmenu = e => { e.preventDefault(); menu(field, r, c, 'cell'); };
      }
      for (const btn of box.querySelectorAll('[data-col]')) btn.onclick = e => { e.stopPropagation(); menu(btn, 0, +btn.dataset.col, 'col'); };
      for (const btn of box.querySelectorAll('[data-row]')) btn.onclick = e => { e.stopPropagation(); menu(btn, +btn.dataset.row, 0, 'row'); };
    }
    function menu(anchor, r, c, kind) {
      document.querySelector('#preview-cell-menu')?.remove();
      const pop = document.createElement('div'), b = anchor.getBoundingClientRect();
      pop.className = 'pop tree-menu tree-context';
      pop.id = 'preview-cell-menu';
      pop.style.left = Math.min(b.left, innerWidth - 200) + 'px';
      const item = (title, fn, disabled = false) => {
        const btn = document.createElement('button');
        btn.className = 'mi'; btn.textContent = title; btn.disabled = disabled;
        btn.onclick = () => { pop.remove(); fn(); };
        pop.append(btn);
      };
      if (kind === 'cell') {
        item('查看单元格全文', () => {
          const dlg = document.createElement('dialog');
          dlg.id = 'table-cell-detail';
          dlg.innerHTML = '<div class="dlg"><strong>单元格全文</strong><p></p><button class="btn sm">关闭</button></div>';
          dlg.querySelector('p').textContent = rows[r][c];
          dlg.querySelector('button').onclick = () => dlg.remove();
          document.body.append(dlg); dlg.showModal();
        });
        item('复制单元格', () => navigator.clipboard?.writeText(rows[r][c]));
      }
      if (kind !== 'col') {
        const insert = i => change(() => rows.splice(i, 0, align.map(() => '')), i, c);
        const move = i => change(() => rows.splice(i, 0, ...rows.splice(r, 1)), i, c);
        item('在上方插入行', () => insert(r), !r);
        item('在下方插入行', () => insert(r+1));
        item('上移一行', () => move(r-1), r < 2);
        item('下移一行', () => move(r+1), !r || r === rows.length-1);
        item('删除行', () => change(() => rows.splice(r, 1)), !r);
      }
      if (kind !== 'row') {
        const insert = i => change(() => [...rows, align].forEach(row => row.splice(i, 0, '')), r, i);
        const move = i => change(() => [...rows, align].forEach(row => row.splice(i, 0, ...row.splice(c, 1))), r, i);
        item('在左侧插入列', () => insert(c));
        item('在右侧插入列', () => insert(c+1));
        item('左移一列', () => move(c-1), !c);
        item('右移一列', () => move(c+1), c === align.length-1);
        item('删除列', () => change(() => [...rows, align].forEach(row => row.splice(c, 1))), align.length === 1);
        for (const [a, label] of [['start','本列靠左'],['center','本列居中'],['end','本列靠右']]) {
          item((align[c] === a ? '✓ ' : '') + label, () => change(() => { align[c] = align[c] === a ? '' : a; }));
        }
      }
      document.body.append(pop);
      pop.style.top = Math.max(4, Math.min(b.bottom, innerHeight - pop.offsetHeight - 8)) + 'px';
      pop.firstElementChild.focus();
    }
    draw();
    if (mode === 'edit') cell(1, 1).focus();
    if (mode === 'row') box.querySelector('[data-row]').click();
    if (mode === 'col') box.querySelector('[data-col]').click();
    if (mode === 'pasted') paste(2, 0, 'POST\t/users\t新建用户\t201\nPATCH\t/users/1\t更新用户\t200');
    if (mode === 'paste-error') paste(1, 0, 'GET\t/users\nPOST');
    if (mode === 'pasting') {
      const hint = box.querySelector('.md-grid-tools span');
      hint.innerHTML = '正在粘贴表格… <button class="btn sm ghost">取消</button>';
      hint.querySelector('button').onclick = draw;
    }
  };

  IDE.saveBefore = (action, state, attrs = '') => {
    const saving = state === 'saving';
    const save = action === '切换项目' ? '保存并切换' : '保存并关闭';
    const discard = action === '切换项目' ? '不保存并切换' : '不保存并关闭';
    return `<dialog ${attrs} aria-label="${action}前保存修改"><div class="dlg save-before"><strong>${action}前保存修改？</strong><p class="t2">以下 2 个文件有未保存的修改。</p><ul class="save-before-files" aria-label="未保存文件"><li>src/router.rs</li><li>tests/router_test.rs</li></ul>${saving ? '<p class="t3" role="status">正在保存 1 / 2…</p>' : state === 'error' ? '<p class="c-err" role="alert">tests/router_test.rs 保存失败，请检查写入权限后重试。</p>' : ''}<div class="f ai g2"><span class="grow"></span><button class="btn ghost" data-leave="cancel" ${saving ? 'disabled' : 'autofocus'}>取消</button><button class="btn danger" data-leave="discard" ${saving ? 'disabled' : ''}>${discard}</button><button class="btn pri" data-leave="save" ${saving ? 'disabled' : ''}>${save}</button></div></div></dialog>`;
  };

  IDE.untitledExit = failed => `<dialog id="untitled-exit" aria-label="保留未命名草稿"><div class="dlg"><strong>保留未命名草稿</strong>${failed ? '<p class="c-err" role="alert">未能保留草稿。请检查应用数据目录是否可写。</p>' : '<p class="t2" role="status">正在保存到本机，下次打开可继续编辑…</p>'}<div class="f ai g2"><span class="grow"></span><button class="btn ghost" data-action="untitled-exit-cancel" autofocus>取消退出</button>${failed ? '<button class="btn pri" data-action="untitled-exit-retry">重试保存</button>' : ''}</div></div></dialog>`;

  IDE.externalChange = mode => {
    if (mode === 'deleted') return '<div class="draft-note" role="status"><span class="grow">router.rs 已在磁盘上被删除</span><button class="btn sm" data-action="external-keep">保留在编辑器</button><button class="btn sm ghost" data-action="external-close">关闭标签</button></div>';
    if (mode === 'changed') return '<div class="draft-note" role="status"><span class="grow">磁盘上的 router.rs 已有新版本</span><button class="btn sm" data-action="external-reload">重新载入</button><button class="btn sm ghost" data-action="external-keep">保留我的</button><button class="btn sm ghost" data-action="external-diff">查看差异</button></div>';
    return '';
  };

  IDE.externalSave = mode => {
    const recreate = mode === 'recreate';
    const title = recreate ? '保存 router.rs？' : '用编辑器里的内容覆盖磁盘上的 router.rs？';
    const detail = recreate ? '文件已在磁盘上被删除，保存将按当前路径重新创建该文件。' : '保存会替换磁盘上的版本。';
    return `<dialog id="external-save" aria-label="${title}"><div class="dlg save-before"><strong>${title}</strong><p class="t2">${detail}</p><div class="f ai g2"><span class="grow"></span><button class="btn ghost" data-action="external-cancel" autofocus>取消</button><button class="btn pri" data-action="external-saved">${recreate ? '保存' : '覆盖保存'}</button></div></div></dialog>`;
  };

  IDE.largeText = (mode, path = 'large-demo.log') => {
    const lines = ['[10:33:20] 启动工作区', '[10:33:21] 开始读取日志', '[10:33:22] 读取完成'];
    const content = mode === 'entry'
      ? `<div class="crumbs"><b>${esc(path)}</b><span class="r">纯文本　UTF-8</span></div><div class="code"><div class="gut">${lines.map((_, i) => `<div class="ln">${i + 1}</div>`).join('')}</div><textarea class="src untitled-text" aria-label="日志正文" spellcheck="false">${lines.join('\n')}</textarea></div>`
      : `<div class="dv-bar"><b>只读</b><span class="grow t3">第 1–512 行</span><button class="btn sm" disabled>上一页</button><button class="btn sm" data-action="large-read">下一页</button></div>
        <div class="dv-bar"><input class="inp grow" aria-label="查找文本" placeholder="在文件中查找"><button class="btn sm" data-action="large-read">查找下一处</button><input class="inp" type="number" aria-label="行号" placeholder="跳到行" style="width:72px"></div>
        ${mode === 'loading' || mode === 'error' ? `<div class="draft-note" role="status"><span class="grow">${mode === 'loading' ? '正在读取…' : '无法读取这一页，请重试。'}</span><button class="btn sm" data-action="large-read">${mode === 'loading' ? '停止' : '重试'}</button></div>` : ''}
        <div class="src mono">${lines.map(line => `<div class="ln">${line}</div>`).join('')}</div>`;
    return `<div class="ws-in">${WS.tabStrip({ empty: true, createdFile: path })}<div class="ws-body">${content}</div></div>`;
  };
  IDE.encodings = new Map([['utf8', 'UTF-8'], ['utf16le', 'UTF-16 LE'], ['utf16be', 'UTF-16 BE'], ['gb18030', 'GB18030'], ['gbk', 'GBK'], ['big5', 'Big5'], ['sjis', 'Shift JIS'], ['eucjp', 'EUC-JP'], ['euckr', 'EUC-KR'], ['cp1252', 'Windows-1252']]);
  IDE.encodingView = mode => {
    const name = 'legacy-encoding.txt', label = IDE.encodings.get(mode), loading = mode === 'loading';
    const lines = mode === 'cp1252' ? ['é'] : ['中文示例', '第二行', ''];
    const content = label
      ? `<div class="crumbs"><b>${name}</b><span class="r">纯文本　${label}</span></div><div class="code"><div class="gut">${lines.map((_, index) => `<div class="ln">${index + 1}</div>`).join('')}</div><div class="src-wrap"><div class="src">${lines.map(line => `<div class="ln">${line}</div>`).join('')}</div></div></div>`
      : `<div class="ide-proto-empty" role="status">${ic('file', 's20')}<p class="t3">${loading ? '正在按所选编码读取…' : '无法自动识别文件编码，请选择编码重新打开。'}</p><div class="f g2"><button class="btn sm pri" data-action="encoding-menu" aria-haspopup="menu" ${loading ? 'disabled' : ''}>以其他编码重新打开</button>${btn('在资源管理器中显示', 'sm', 'folder', 'data-action="tree-created-close"')}${btn('用默认应用打开', 'sm', 'ext', 'data-action="tree-created-close"')}</div></div>`;
    return `<div class="ws-in">${WS.tabStrip({ empty: true, createdFile: name })}<div class="ws-body">${content}</div></div>`;
  };
  IDE.encodingMenu = mode => `<div id="encoding-menu" class="pop fc g1" role="menu" aria-label="以其他编码重新打开" style="position:absolute;right:50px;bottom:28px;padding:6px"><button class="row" role="menuitem" data-action="encoding-auto">自动检测</button><div class="sep"></div>${[...IDE.encodings].map(([key, label]) => `<button class="row" role="menuitemradio" aria-checked="${mode === key}" data-action="encoding-open" data-encoding="${key}">${mode === key ? '✓ ' : ''}${label}</button>`).join('')}</div>`;
  IDE.commandNavigation = () => '<div class="pop fc g1" role="menu" aria-label="终端命令导航" style="position:absolute;right:40px;bottom:82px;padding:6px"><button class="row" role="menuitem" data-action="terminal-command"><span class="grow">上一条命令</span><kbd>Ctrl+↑</kbd></button><button class="row" role="menuitem" data-action="terminal-command"><span class="grow">下一条命令</span><kbd>Ctrl+↓</kbd></button><button class="row" role="menuitem" data-action="terminal-command">最近一次失败</button></div>';
  IDE.indentOptions = [['auto', '自动检测'], ['2', '2 空格'], ['4', '4 空格'], ['8', '8 空格'], ['tab', 'Tab']];
  IDE.editorRulesMenu = (state, indent) => `<div class="pop fc g1" role="menu" aria-label="文件编辑规则" style="position:absolute;right:86px;bottom:28px;padding:6px"><div class="row t3">${state === 'loading' ? '正在读取项目规则…' : state === 'error' ? '规则读取失败，使用全局偏好或文件检测' : state === 'global' ? '来源 · 全局偏好' : state === 'auto' ? '来源 · 文件与语言检测' : '来源 · 项目 .editorconfig'}</div>${state === 'project' ? '<div class="row">空格 2 · LF · 保留末尾换行</div>' : ''}<button class="row" role="menuitem" data-action="read-editor-rules">重新读取项目规则</button>${IDE.indentOptions.map(([value, label]) => `<button class="row" role="menuitemradio" aria-checked="${value === indent}" data-action="set-indent" data-indent="${value}">${value === indent ? '✓ ' : ''}${label}</button>`).join('')}</div>`;

  const SRC = `use std::collections::HashMap;

/// 路由表:路径 → 处理器
pub struct Router {
    routes: HashMap<String, Handler>,
    fallback: Option<Handler>,
}

impl Router {
    /// 注册一条路由,路径先归一化
    pub fn add(&mut self, path: &str, h: Handler) {
        let key = normalize(path);
        self.routes.insert(key, h);
    }

    /// 匹配路径:忽略大小写与末尾斜杠
    pub fn match_path(&self, path: &str) -> Option<&Handler> {
        let key = normalize(path);
        self.routes.get(&key).or(self.fallback.as_ref())
    }
}

fn normalize(path: &str) -> String {
    path.trim_end_matches('/').to_ascii_lowercase()
}`.split('\n');
  const GIT = { 12: 'gm', 13: 'ga', 18: 'gm', 19: 'ga', 23: 'ga', 24: 'ga', 25: 'ga' };
  const CUR = 17, LENS = { 11: '4 个引用', 17: '3 个引用 · 2 个测试' };
  /** 只在文本节点里高亮某个词(不碰标签属性) */
  const mark = (html, word, cls) => html.split(/(<[^>]+>)/).map(s => s[0] === '<' ? s : s.replace(new RegExp('\\b' + word + '\\b', 'g'), `<span class="${cls}">${word}</span>`)).join('');
  const hl = (s) => s.replace(/match_path/g, '<mark class="hit">match_path</mark>');
  /** 第 n 行(1 起)顶边的像素:CodeLens 占 16px,出现在它所属行的上方 */
  const ytop = (n) => (n - 1) * IDE.lineHeight + (IDE.lens ? Object.keys(LENS).filter(k => +k <= n).length * 16 : 0);
  const tgl = (t, on, tip) => `<span class="tgl ${on ? 'on' : ''}" ${tip ? `data-tip="${tip}"` : ''}>${t}</span>`;

  /* ───────── 差异数据:两个改动块,行内词级高亮 ───────── */
  /** 带词级高亮的一行:sub 是行内真正变化的那一段 */
  const rustWd = (src, sub) => { const i = sub ? src.indexOf(sub) : -1; return i < 0 ? rust(src) : `${rust(src.slice(0, i))}<mark class="wd">${rust(sub)}</mark>${rust(src.slice(i + sub.length))}`; };
  /** 行:k = '' / add / del / chg(同一行改了几个词);o / n = [行号, 文本, 变化词] */
  const DV = [
    { fold: 10 },
    { hunk: '@@ 第 11 行 · 注册前先归一化路径', id: 1 },
    { k: '', o: [11, '    pub fn add(&mut self, path: &str, h: Handler) {'], n: [11, '    pub fn add(&mut self, path: &str, h: Handler) {'] },
    { k: 'add', n: [12, '        let key = normalize(path);'] },
    { k: 'chg', o: [12, '        self.routes.insert(path.to_string(), h);', 'path.to_string()'], n: [13, '        self.routes.insert(key, h);', 'key'] },
    { k: '', o: [13, '    }'], n: [14, '    }'] },
    { fold: 2 },
    { hunk: '@@ 第 17 行 · 匹配前先归一化路径', id: 2 },
    { k: '', o: [17, '    pub fn match_path(&self, path: &str) -> Option<&Handler> {'], n: [17, '    pub fn match_path(&self, path: &str) -> Option<&Handler> {'] },
    { k: 'add', n: [18, '        let key = normalize(path);'] },
    { k: 'chg', o: [18, '        self.routes.get(path)', 'path'], n: [19, '        self.routes.get(&key).or(self.fallback.as_ref())', '&key).or(self.fallback.as_ref()'] },
    { k: '', o: [19, '    }'], n: [20, '    }'] },
    { fold: 6 },
  ];
  const dvCell = (side, r) => {
    const v = r[side], bad = r.k === 'chg' ? (side === 'o' ? 'del' : 'add') : r.k === 'add' && side === 'n' ? 'add' : r.k === 'del' && side === 'o' ? 'del' : '';
    return v ? `<div class="dvc ${bad}"><span class="no">${v[0]}</span><span class="tx">${bad ? rustWd(v[1], v[2]) : rust(v[1])}</span></div>` : '<div class="dvc e"></div>';
  };
  /** 块头:暂存区视图里把「暂存」换成「取消暂存」 */
  const dvHunk = (r, o) => `<div class="dv-hunk"><span class="mono grow ell">${r.hunk}</span>${o.staged ? btn('取消暂存此块', 'ghost', 'minus') : `${btn('暂存此块', 'ghost', 'plus')}${btn('还原此块', 'ghost', 'undo')}`}${ib('copy', 'sm', '复制补丁')}</div>`;
  /** 统一视图的一行 */
  const uniRows = () => DV.map(r => {
    if (r.fold) return `<div class="dv-fold">${ic('more', 's12')}已折叠 ${r.fold} 行未更改 · 点击展开</div>`;
    if (r.hunk) return '';
    if (r.k === 'chg') return `<div class="ur del"><span class="no">${r.o[0]}</span><span class="no no2"></span><span class="sg">−</span><span class="tx">${rustWd(r.o[1], r.o[2])}</span></div><div class="ur add"><span class="no"></span><span class="no no2">${r.n[0]}</span><span class="sg">+</span><span class="tx">${rustWd(r.n[1], r.n[2])}</span></div>`;
    const a = r.k === 'add';
    return `<div class="ur ${a ? 'add' : ''}"><span class="no">${a ? '' : r.o[0]}</span><span class="no no2">${r.n[0]}</span><span class="sg">${a ? '+' : ''}</span><span class="tx">${rust((a ? r.n : r.o)[1])}</span></div>`;
  }).join('');
  /** 差异标签。o.unified 统一视图 / o.staged 暂存区 ↔ HEAD / o.sel 选中行后的行级操作条 */
  IDE.diffView = (o = {}) => ['loading', 'large', 'load-error'].includes(o.operation)
    ? `<div class="ide-proto-empty" role="status"><strong>router.rs</strong><p class="t2">${o.operation === 'loading' ? '正在加载差异…' : o.operation === 'large' ? '文件超过设置中的差异大小上限。' : '无法加载差异。'}</p>${o.operation === 'loading' ? '' : `<button class="btn" data-action="diff-refresh">${o.operation === 'large' ? '仍然显示' : '重试'}</button>`}</div>`
    : `<div class="dv-bar">${ic('diff', 's12')}<b>router.rs</b><span class="t3">${o.staged ? 'HEAD ↔ 暂存区' : '暂存区 ↔ 工作区'}</span>${tag('+4 −2', 'ok')}<span class="grow"></span><span class="t3 fs-cap num">1 / 2</span>
      ${ib('chevU', 'sm', '上一处差异 ⌥F5')}${ib('chevD', 'sm', '下一处差异 F5')}${U.seg(['左右', '统一'], o.unified ? 1 : 0)}${ib('wand', 'sm', '忽略空白')}${ib('edit', 'sm', '在差异里直接编辑(右侧)')}${btn('打开文件', 'sm ghost', 'ext', 'data-action="work"')}</div>
    ${o.operation ? `<div class="draft-note" role="status"><span class="grow">${o.operation === 'busy' ? '正在核对版本并写入…' : o.operation === 'stale' ? '暂存区或工作区已变化。差异已刷新，请重新选择。' : o.operation === 'save-stale' ? '工作区文件已变化。已保留差异中的修改，请打开文件对照。' : '写入失败。请检查文件权限后重试。'}</span>${o.operation === 'busy' ? '' : '<button class="btn sm ghost" data-action="diff-refresh">刷新差异</button>'}</div>` : ''}
    ${o.sel ? `<div class="dv-sel card">${ic('check', 's12 c-ac')}<span class="grow">已选中 2 行</span>${btn('暂存所选行', 'sm soft', 'plus')}${btn('还原所选行', 'sm ghost', 'undo')}</div>` : ''}
    <div class="dv-wrap"><div class="dv ${o.unified ? 'uni' : ''}">${o.unified ? uniRows() : `<div class="dv-head"><span>${o.staged ? 'HEAD' : '暂存区'}</span><span>${o.staged ? '暂存区' : '工作区'}</span></div>${DV.map(r => r.fold ? `<div class="dv-fold">${ic('more', 's12')}已折叠 ${r.fold} 行未更改 · 点击展开</div>` : r.hunk ? dvHunk(r, o) : `<div class="dvr">${dvCell('o', r)}${dvCell('n', r)}</div>`).join('')}`}</div>
      <div class="mm dvm"><div class="vp" style="height:90px"></div>${DV.concat(DV, DV).filter(r => !r.hunk).map(r => `<i style="width:${r.fold ? 100 : 55}%;${r.k === 'add' || r.k === 'chg' ? 'background:var(--ok);opacity:.7' : r.fold ? 'opacity:.12' : ''}"></i>`).join('')}</div></div>`;

  /* ───────── 文件内容:代码区 + 迷你地图 + 浮层 ───────── */
  const hitLines = () => SRC.map((l, k) => /match_path/.test(l) ? k + 1 : 0).filter(Boolean);
  const mmRow = (l, n, o) => { const c = /^\s*\/\//.test(l) ? 'c' : /\b(pub|fn|impl|struct|use)\b/.test(l) ? 'm' : l.trim() ? '' : 'z';
    const cls = [c, o.hits && o.hits.includes(n) ? 'hl' : '', o.occ && o.occ.includes(n) ? 'oc' : '', o.edit && o.edit.includes(n) ? 'ed' : ''].filter(Boolean).join(' ');
    return `<i class="${cls}" style="width:${Math.min(100, l.length * 2.4)}%;${l.trim() ? '' : 'opacity:0'}"></i>`; };
  // 视口和缩略代码共用地图宽度，末行可以滚到顶部。
  IDE.bindEditorScroll = (root, preview) => {
    const map = root.querySelector('.code > .mm');
    if (!map) return;
    const code = map.parentElement, viewport = map.querySelector('.vp');
    const src = code.querySelector('.src'), gutter = code.querySelector('.gut > div');
    if (preview === 'compact') map.hidden = true;
    const lineHeight = IDE.lineHeight;
    const maxY = Math.max(0, src.offsetHeight - lineHeight);
    let y = -parseFloat(src.style.marginTop || 0), timer;
    const reveal = () => {
      map.classList.add('scrolling');
      clearTimeout(timer);
      timer = setTimeout(() => map.classList.remove('scrolling'), 3000);
    };
    const position = offset => {
      y = Math.max(0, Math.min(maxY, offset));
      src.style.transform = gutter.style.transform = 'translateY(' + -y + 'px)';
      viewport.style.top = 4 + y / lineHeight * 3.5 + 'px';
      viewport.style.height = code.clientHeight / lineHeight * 3.5 + 'px';
    };
    const active = preview === 'active' || preview === 'compact';
    src.style.marginTop = gutter.style.marginTop = '0';
    position(active ? 120 : y);
    if (active) reveal();
    code.addEventListener('wheel', event => {
      if (event.ctrlKey || event.shiftKey || !event.deltaY) return;
      const next = y + event.deltaY * (event.deltaMode === 1 ? lineHeight : 1);
      if (next < 0 && !y || next > maxY && y === maxY) return;
      event.preventDefault();
      position(next);
      reveal();
    }, { passive: false });
    map.onpointerdown = event => {
      if (event.button !== 0) return;
      map.setPointerCapture(event.pointerId);
      const target = (event.clientY - map.getBoundingClientRect().top - 4) / 3.5 * lineHeight;
      if (target < y || target > y + code.clientHeight) {
        position(target < src.offsetHeight ? target - code.clientHeight / 2 : maxY);
      }
      const start = y;
      map.onpointermove = ev => {
        position(start + (ev.clientY - event.clientY) / 3.5 * lineHeight);
        reveal();
      };
      map.onlostpointercapture = () => { map.onpointermove = null; reveal(); };
    };
  };
  /** 浮层:位置全部相对代码区,字符宽 7.2px、行高 20px */
  const OVS = {
    find: (o) => `<div class="ov find pop a-pop-up" style="top:calc(var(--crop, 0) * 1px + 4px)"><div class="rowi">${ic(o.rep ? 'chevD' : 'chevR', 's12 t3')}<div class="inp focus"><span class="v grow">match_path</span>${tgl('Aa', 0, '区分大小写 ⌥⌘C')}${tgl('ab', 1, '全词匹配 ⌥⌘W')}${tgl('.*', 0, '正则 ⌥⌘R')}</div><span class="cntl num">2 / 4</span>${ib('chevU', 'sm', '上一个 ⇧⌘G')}${ib('chevD', 'sm', '下一个 ⌘G')}${ib('list', 'sm', '在选区中查找')}${ib('x', 'sm', '关闭 Esc')}</div>
      ${o.rep ? `<div class="rowi"><span style="width:12px"></span><div class="inp"><span class="v grow">find_route</span>${tgl('AB', 0, '保留大小写')}</div>${ib('check', 'sm', '替换 ⏎')}${ib('layers', 'sm', '全部替换 ⌥⌘⏎')}</div>` : ''}</div>`,
    hover: () => `<div class="ov hover-card pop a-pop-up" style="top:${ytop(18) + 22}px;left:190px"><div class="sig">${rust('fn normalize(path: &str) -> String')}</div><div class="doc">去掉末尾斜杠并转成小写。注册与匹配共用,保证 <code>/Users/</code> 与 <code>/users</code> 命中同一条路由。</div>
      <div class="t3 fs-cap">router.rs · 第 23 行 · 4 个引用</div><div class="act"><span>转到定义 ⌘点击</span><span>查看引用 ⇧F12</span></div></div>`,
    complete: () => `<div class="ov comp pop a-pop-up" style="top:${ytop(19) + 22}px;left:194px"><div class="it on"><span class="ik f">f</span><span class="grow">get</span><span class="k">Option&lt;&amp;V&gt;</span></div><div class="it"><span class="ik f">f</span><span class="grow">get_mut</span><span class="k">Option&lt;&amp;mut V&gt;</span></div><div class="it"><span class="ik f">f</span><span class="grow">get_key_value</span></div><div class="it"><span class="ik f">f</span><span class="grow">contains_key</span><span class="k">bool</span></div><div class="it"><span class="ik v">v</span><span class="grow">routes</span><span class="k">HashMap</span></div>
      <div class="det"><span class="mono">pub fn get&lt;Q&gt;(&amp;self, k: &amp;Q) -&gt; Option&lt;&amp;V&gt;</span><br><span class="t3">返回键对应值的引用。</span></div><div class="f ai g3 t3 fs-micro" style="padding:3px 7px 2px">${kbd('⏎')}接受 ${kbd('⇥')}替换 ${kbd('esc')}关闭</div></div>`,
    peek: () => `<div class="ov peek a-pop-up" style="top:${ytop(18) + 22}px;height:176px"><div class="hd">${ic('code', 's12')}<b class="t2">normalize</b><span>router.rs · 第 23 行</span><span class="grow"></span><span>2 个定义 · 4 个引用</span>${ib('ext', 'sm', '在编辑器中打开 ⌥⏎')}${ib('x', 'sm')}</div>
      <div class="bd"><div class="lst"><div class="row on">${ic('code', 's12')}<span class="ell">router.rs</span><span class="aux">23</span></div><div class="grp-h" style="height:20px;padding:0 6px">引用 4</div><div class="row">${ic('code', 's12')}<span class="ell">router.rs</span><span class="aux">12</span></div><div class="row">${ic('code', 's12')}<span class="ell">router_test.rs</span><span class="aux">8</span></div></div>
        <div class="cd"><div>${rust('fn normalize(path: &str) -> String {')}</div><div class="hl">${rust("    path.trim_end_matches('/').to_ascii_lowercase()")}</div><div>${rust('}')}</div></div></div></div>`,
    action: () => `<div class="ov menu-pop pop a-pop-up" style="top:${ytop(13) + 22}px;left:60px"><div class="cap">快速修复</div><div class="mi on">${ic('wand', 's12')}<span class="grow">给返回值加 <span class="mono">let _ =</span></span></div><div class="mi">${ic('eyeOff', 's12')}<span class="grow">为这一行忽略此警告</span></div>
      <div class="sep"></div><div class="cap">重构</div><div class="mi">${ic('layers', 's12')}<span class="grow">提取为函数</span></div><div class="mi">${ic('edit', 's12')}<span class="grow">重命名符号</span>${kbd('F2')}</div><div class="mi">${ic('more', 's12')}<span class="grow">源代码操作…</span></div></div>`,
    rename: () => '<div class="ov rename pop a-pop-up" style="top:170px;left:60px"><strong>重命名符号</strong><div class="inp"><span class="v">normalize_path</span><span class="cursor"></span></div><div class="t3 fs-cap">Enter 应用 · Ctrl/⌘+Enter 预览 · Esc 取消</div></div>',
  };
  /** 文件内容(router.rs)。o.ov 选一个浮层;o.scroll 已滚走的行数(配合 o.sticky 粘性滚动);o.word 同词高亮 */
  IDE.fileView = (o = {}) => {
    if (o.file && o.file !== 'router.rs') return IDE.otherFile(o.file);
    const current = o.definitionJump ? 23 : CUR, edit = o.edit || [];
    const word = o.word === undefined ? 'Handler' : o.word, ov = o.ov, hits = (o.hl || ov === 'find') ? hitLines() : [];
    const occ = word ? SRC.map((l, k) => new RegExp('\\b' + word + '\\b').test(l) ? k + 1 : 0).filter(Boolean) : [];
    const scrollPx = o.scroll ? ytop(o.scroll + 1) : 0;
    const gut = SRC.map((_, k) => { const n = k + 1; return `${IDE.lens && LENS[n] ? '<div class="lens-sp"></div>' : ''}<div class="ln ${n === current ? 'cur' : ''} ${GIT[n] || ''}">${[4, 9, 11, 17].includes(n) ? ic('chevD', 'fold') : ''}${ov === 'action' && n === 13 ? ic('bulb', 'bulb') : ''}${n}</div>`; }).join('');
    const src = SRC.map((l, k) => { const n = k + 1; let h = rust(l);
      if (o.definitionJump && n === current) h = mark(h, 'normalize', 'definition-target');
      else if (o.searchHit && n === current) h = mark(h, 'match_path', 'hit cur-hit');
      else if (hits.length) h = hl(h.split(/(<[^>]+>)/).map(s => s[0] === '<' ? s : s).join(''));
      else if (word) h = mark(h, word, 'occ');
      if (o.link && n === o.linkLine) h = mark(h, o.link, 'lnk');
      if (!hits.length && n === 13 && ov !== 'action') h = h.replace('insert', '<span class="sqw">insert</span>'); else if (n === 13) h = h.replace('insert', '<span class="sqw">insert</span>');
      if (hits.length && n === 17) h = h.replace('<mark class="hit">', '<mark class="hit cur-hit">');
      const caret = n === current && !o.definitionJump && !ov && !o.hl ? '<span class="cursor"></span><span class="blame">你 · 2 分钟前 · 未提交</span>' : '';
      return `${IDE.lens && LENS[n] ? `<div class="lens"><span>${LENS[n]}</span></div>` : ''}<div class="ln ${n === current && !ov ? 'cur' : ''}">${h}${caret}</div>`; }).join('');
    const mm = SRC.map((l, k) => mmRow(l, k + 1, { hits, occ: o.hl || ov === 'find' ? [] : occ, edit })).join('');
    const gm = Object.keys(GIT).map(n => `<b class="gm ${GIT[n] === 'ga' ? 'a' : 'm'}" style="top:${4 + (n - 1) * 3.5}px;height:3.5px"></b>`).join('');
    const marks = `<b class="cl" style="top:${4 + (current - 1) * 3.5}px"></b><b class="warning" style="top:${4 + 12 * 3.5}px"></b>`;
    const sticky = o.sticky ? `<div class="sticky"><div>${rust('impl Router {')}</div><div>${rust('    pub fn match_path(&self, path: &str) -> Option<&Handler> {')}</div></div>` : '';
    const symbol = o.definitionJump ? '<b>normalize</b>' : `<span class="sym">${ic('cube', 's12')}impl Router</span>${ic('chevR', 's12')}<b>match_path</b>`;
    return `<div class="crumbs">src${ic('chevR', 's12')}<b>router.rs</b>${ic('chevR', 's12')}${symbol}<span class="r"><span>Rust</span><span>UTF-8</span></span></div>
    <div class="code"><div class="gut"><div style="margin-top:-${scrollPx}px">${gut}</div></div>
      <div class="src-wrap">${sticky}<div class="src" style="margin-top:-${scrollPx}px">${src}</div>${ov && OVS[ov] ? OVS[ov](o) : ''}</div>
      <div class="mm"><div class="vp"></div>${gm}${mm}${marks}${o.mmTip ? `<div class="tip pop mono">${SRC.slice(15, 21).map(l => esc(l)).join('\n')}</div>` : ''}</div></div>`;
  };
  const esc = U.esc;
  /** 其它文件:同一套外壳,内容简单一点 */
  const OTHER = {
    'router_test.rs': ['use super::*;', '', '#[test]', 'fn matches_ignoring_case() {', '    let mut r = Router::default();', '    r.add("/users", handler());', '    assert!(r.match_path("/Users").is_some());', '}', '', '#[test]', 'fn matches_trailing_slash() {', '    let mut r = Router::default();', '    r.add("/users", handler());', '    assert!(r.match_path("/users/").is_some());', '}'],
    'Cargo.toml': ['[package]', 'name = "router-demo"', 'version = "0.3.1"', 'edition = "2021"', '', '[dependencies]', 'axum = "0.8"', 'tokio = { version = "1", features = ["full"] }'],
  };
  IDE.otherFile = (f) => { const L = OTHER[f] || [''];
    return `<div class="crumbs">${f.includes('_test') ? 'tests' : '.'}${ic('chevR', 's12')}<b>${f}</b></div><div class="code"><div class="gut"><div>${L.map((_, k) => `<div class="ln">${k + 1}</div>`).join('')}</div></div><div class="src-wrap"><div class="src">${L.map(l => `<div class="ln">${rust(l)}</div>`).join('')}</div></div><div class="mm"><div class="vp"></div>${L.map(l => `<i style="width:${Math.min(100, l.length * 2.4)}%;${l.trim() ? '' : 'opacity:0'}"></i>`).join('')}</div></div>`; };
  /** 兼容旧调用:整个编辑区 = 工作区 */
  IDE.editor = (o = {}) => WS.html(o);

  IDE.completionExample = (mode, choice) => {
    const labels = ['Println', 'Printf'], accepted = mode === 'accepted';
    const lines = ['package main', '', ...(accepted ? ['import "fmt"', ''] : []), 'func main() {', `    fmt.${accepted ? labels[choice] : 'Prin'}`, '}'];
    const message = { loading: '正在获取补全…', resolving: '正在准备补全…', empty: '没有匹配的补全项', error: '未能应用补全，文本未修改。' }[mode];
    const menu = mode === 'import' ? `${labels.map((name, index) => `<button class="it${index === choice ? ' on' : ''}" role="option" aria-selected="${index === choice}" data-action="completion-pick" data-index="${index}"><span class="ik f">ƒ</span><span class="grow">${name}</span><span class="k">附加编辑 · fmt</span></button>`).join('')}<div class="det">↑ ↓ 选择 · 回车 / Tab 接受 · Esc 取消</div>` : message ? `<div class="det" role="status">${message} ${mode === 'error' ? '<button class="btn sm" data-action="completion-retry">重新补全</button>' : ''}</div>` : '';
    return `<div class="ws-in">${WS.tabStrip({ empty: true, createdFile: 'completion.go' })}<div class="ws-body"><div class="crumbs">docs / examples / completion.go</div><div class="code"><div class="gut">${lines.map((_, index) => `<div class="ln">${index + 1}</div>`).join('')}</div><div class="src-wrap"><div class="src">${lines.map(line => `<div class="ln">${esc(line)}</div>`).join('')}</div>${menu ? `<div class="ov comp pop" role="listbox" aria-label="代码补全" style="top:80px;left:55px">${menu}</div>` : ''}</div></div></div></div>`;
  };

  IDE.termLines = () => `<span class="p">➜</span> <b>router-demo</b> <span class="d">git:(</span><span class="e">main</span><span class="d">)</span> cargo test router
<span class="d">    Finished</span> test profile in 1.92s
test matches_ignoring_case ... <span class="p">ok</span>
test matches_trailing_slash ... <span class="p">ok</span>
test result: <span class="p">ok</span>. 12 passed; 0 failed
<span class="p">➜</span> <b>router-demo</b> <span class="d">git:(</span><span class="e">main</span><span class="d">)</span> <span class="caret"></span>`;
  const termGridSample = () => `┌──────────────┐
│<span class="term-ansi"><mark class="term-current">中文</mark></span> 👩‍💻 <mark class="term-match">ABC</mark> é │
└──────────────┘  <mark class="term-selection">选区</mark>
<u>带下划线 中 👩‍💻 </u>  <s>删除线 ABC</s>  <span class="term-reverse">反色状态</span>
╭────╮  ╒══╕  ▁▂▃▄▅▆▇█
╰────╯  ╘══╛  <span class="term-power-cap left"></span><span class="term-ansi term-power-seg"> main </span><span class="term-power-cap right"></span>
<span class="term-power-cap left term-model-seg"></span><span class="term-ansi term-power-seg term-model-seg">◇ 模型 Alpha</span><span class="term-power-cap term-power-join"></span><span class="term-ansi term-power-seg"> main </span><span class="term-power-cap right"></span>
<span class="term-power-cap left"></span><span class="term-ansi term-power-seg">◴ --  ◷ 11-30 15:15 </span><span class="term-power-cap right"></span>
╭─ 全屏 TUI（示意）────────────╮
│ 同步期间保留完整画面         │
│ <span class="p">↑/↓</span> 滚动列表 · Shift 拖选    │
╰─────────────────────────────╯`;
  const termReflowSample = () => `<div class="term term-history term-reflow grow" tabindex="0" aria-label="终端历史重排示例"><span class="p">›</span> router-demo · 构建输出
${Array.from({ length: 24 }, (_, index) => `${String(index + 1).padStart(2, '0')}  <span class="p">[完成]</span> 读取路由规则 · 中文 👩‍💻 é · src/handlers/router/normalize_and_validate_path.rs · <u>已保留行尾</u>`).join('\n')}
<span class="p">›</span> 所有规则已校验 <span class="caret"></span></div>`;
  const prob = (lv, msg, src, ln) => `<div class="row">${ic(lv === 'err' ? 'errc' : 'alert', 's12 ' + (lv === 'err' ? 'c-err' : 'c-warn'))}<span class="ell">${msg}</span><span class="t4 fs-cap nw">${src}</span><span class="aux">${ln}</span></div>`;
  const refr = (pre, mid, post, line, col, on, def) => `<motion class="car-fx"><button type="button" class="row ref-hit ${on ? 'on' : ''}" style="padding-left:22px"><span class="ref-ln">${line}</span><span class="ell mono grow">${pre}<mark class="hit">${mid}</mark>${post}</span>${def ? '<span class="tag ac">定义</span>' : ''}<span class="aux nw">${col}</span></button></motion>`;
  const refGrp = (file, dir, n, fold, on) => `<motion class="car-fx"><button type="button" class="row ref-grp ${fold ? 'fold' : ''} ${on ? 'on' : ''}"><span class="w12">${ic(fold ? 'chevR' : 'chevD', 's12 car')}</span>${ic('code', 's12')}<b class="nw">${file}</b><span class="t4 fs-micro ell grow">${dir}</span>${fold ? cnt(n, 'ac') : cnt(n)}</button></motion>`;
  IDE.termChips = ({ history } = {}) => {
    const title = history ? '✳ Claude Code · router-demo · 校对窄窗口的终端标题与操作按钮' : 'zsh';
    return `${chip(`<span class="ell">${esc(title)}</span>`, 'terminal', 'on term-title', `title="${esc(title)}"`)}${ib('plus', 'sm', '新建终端')}`;
  };
  /** 底部面板:终端 / 问题 / 输出 / 引用。which:term(默认)/ problems / refs */
  IDE.bpanel = (which = 'term', o = {}) => `<div class="bpanel ${which === 'problems' || which === 'refs' ? 'tall' : ''}">
    <div class="tabs"><span class="tab ${which === 'term' ? 'on' : ''}" data-act="ptab">${ic('terminal', 's12')}终端</span><span class="tab ${which === 'problems' ? 'on' : ''}" data-act="ptab">问题${cnt(3, which === 'problems' ? 'ac' : '')}</span><span class="tab" data-act="ptab">输出</span>${which === 'refs' ? `<span class="tab on" data-act="ptab">引用${cnt(4, 'ac')}</span>` : ''}<span class="grow"></span>
      <span class="f ai g1${which === 'term' ? ' term-tab-tools' : ''}">${which === 'problems' ? `${chip('全部', 'filter', 'on')}${ib('refresh', 'sm', '重新检查')}` : which === 'refs' ? `<span class="chip line mono" title="「normalize」的所有引用(语言服务器)">normalize</span><span class="t3 fs-cap nw">4 处引用 · 2 个文件</span>${ib('collapseAll', 'sm', '全部折叠')}${ib('tree', 'sm', '全部展开')}${ib('refresh', 'sm', '重新查找')}${ib('x', 'sm', '清除结果')}` : IDE.termChips(o) + ib('gear', 'sm', '终端设置', 'data-act="settab" data-tab="terminal" data-goto="settings"')}${ib('max', 'sm', '最大化面板')}${ib('x', 'sm', '收起 ⌘J', 'data-act="panel"')}</span></div>
    ${which === 'problems' ? `<div class="grow scroll" style="padding:2px 6px"><div class="grp-h">${ic('chevD', 's12')}${ic('code', 's12')}<span class="grow">router.rs</span>${cnt(2)}</div>${prob('warn', '`fallback` 字段从未被读取', 'rust-analyzer', '行 5')}${prob('warn', '未使用的变量:`h`', 'rust-analyzer', '行 11')}
      <div class="grp-h">${ic('chevD', 's12')}${ic('code', 's12')}<span class="grow">router_test.rs</span>${cnt(1)}</div>${prob('err', '找不到函数 `normalize`,需要 `use crate::router::normalize`', 'rust-analyzer', '行 8')}</div>`
      : which === 'refs' ? `<div class="grow scroll" style="padding:2px 6px">${refGrp('router.rs', 'src', 3, 0, 0)}${refr('let key = ', 'normalize', '(path);', 12, 17, 1, 0)}${refr('let key = ', 'normalize', '(path);', 18, 17, 0, 0)}${refr('fn ', 'normalize', '(path: &str) → String {', 23, 4, 0, 1)}${refGrp('router_test.rs', 'tests', 1, 1, 0)}<span class="tag info" style="margin:2px 8px">测试</span></div>`
      : o.reflow ? termReflowSample()
      : o.history ? `<div class="term term-history grow" tabindex="0" aria-label="终端历史示例，可滚动和跨页选字；开发版选中后右键复制">${termGridSample()}\n${Array.from({ length: 30 }, (_, index) => `${String(index + 1).padStart(2, '0')}  构建输出 · router-demo`).join('\n')}\n${IDE.termLines()}</div>`
      : `<div class="term grow">${IDE.termLines()}</div>`}</div>`;

  const rightControl = (icon, tip, action, attr = '') => ib(icon, 'sm', tip, `aria-label="${tip}" data-action="${action}" ${attr}`);
  IDE.rightPanel = ({ rightEmpty, rightTerms, rightActive, rightMenu, rightRename, rightFiles }, treeBody) => {
    const current = !rightFiles && rightTerms[rightActive];
    const mode = rightFiles ? 'files' : current?.mode || rightEmpty;
    const states = {
      panel: ['还没有打开视图'],
      'no-project': ['打开项目文件夹后可启动终端', '打开文件夹…', 'right-folder'],
      empty: ['右侧没有运行的终端'],
      loading: ['正在启动终端…', '取消', 'right-cancel'],
      error: ['终端启动失败: 找不到 Shell，请在终端设置里指定可执行文件（演示）', '重试', 'right-retry'],
    };
    const info = states[mode];
    const tabs = rightFiles ? '' : rightTerms.map((term, index) => {
      const active = index === rightActive;
      const title = esc(term.label || term.title);
      const tab = active && rightRename
        ? `<form class="chip right-term-rename">${ic('terminal', 's12')}<input class="inp" name="title" aria-label="终端名称" value="${esc(term.label || '')}" placeholder="${title}"></form>`
        : `<button type="button" class="chip ${active ? 'on' : ''}" title="${title}" aria-pressed="${active}" data-action="right-select" data-index="${index}">${ic('terminal', 's12')}<span class="ell">${title}</span></button>`;
      return `<span class="right-term-slot">${tab}${active ? rightControl('x', '关闭这个终端', 'right-end') : ''}</span>`;
    }).join('');
    const menu = !rightMenu || !current ? '' : `<div class="pop right-term-menu" aria-label="更多操作">${rightTerms.length > 1 ? `<div class="cap">切换终端</div>${rightTerms.map((term, index) => `<button type="button" class="mi ${index === rightActive ? 'on' : ''}" data-action="right-select" data-index="${index}" title="${esc(term.label || term.title)}">${ic('terminal', 's12')}<span class="ell grow">${esc(term.label || term.title)}</span>${index === rightActive ? '✓' : ''}</button>`).join('')}<div class="sep"></div>` : ''}<button type="button" class="mi" data-action="right-rename">${ic('edit', 's12')}重命名…</button><button type="button" class="mi" data-action="right-end">${ic('x', 's12')}关闭终端</button></div>`;
    const add = rightControl('plus', mode === 'no-project' ? '请先打开项目文件夹' : current ? '新建终端' : '打开终端', 'right-new-term', mode === 'no-project' ? 'disabled' : '');
    const find = `<div class="right-term-find"><div class="f ai g1"><input class="inp grow" aria-label="在终端中查找" value="ABC"><span class="t3 fs-cap">1/2</span></div><div class="f ai g1"><span class="tgl">Aa</span><span class="tgl">ab</span><span class="tgl">.*</span>${ib('chevD', 'sm', '下一个')}${ib('chevU', 'sm', '上一个')}${rightControl('x', '关闭查找', 'right-find-close')}</div></div>`;
    const output = mode === 'reflow' ? termReflowSample() : `<div class="term term-history grow" tabindex="0" aria-label="右侧终端输出示例">${termGridSample()}</div>`;
    const content = info ? `<div class="right-term-state" role="status"><span class="grow ${mode === 'error' ? 'c-err' : 't2'}">${info[0]}</span>${info[1] ? btn(info[1], 'sm ghost', '', `data-action="${info[2]}"`) : ''}</div>` : `${output}${mode === 'find' ? find : ''}${btn('退出预览', 'sm ghost', '', 'data-action="right-preview-exit"')}`;
    const switcher = rightFiles ? rightControl('terminal', '在右侧打开终端', 'right-open-term') : rightControl('folder', '在右侧显示文件树', 'right-files');
    return `<aside class="right-panel" aria-label="右侧面板"><div class="right-sash" role="separator" aria-label="调整右侧面板宽度" aria-orientation="vertical"></div><div class="right-panel-body">
      <div class="tabs right-panel-head"><span class="tab ${mode === 'panel' ? '' : 'on'}">${ic(rightFiles ? 'folder' : mode === 'panel' ? 'panelR' : 'terminal', 's12')}${rightFiles ? '文件树' : mode === 'panel' ? '右侧面板' : '终端'}</span><div class="right-term-tabs">${tabs}</div>${switcher}${rightFiles ? '' : add}${current ? rightControl('more', '更多操作', 'right-more', `aria-expanded="${rightMenu}"`) : ''}${rightControl('x', '隐藏右侧面板', 'right-hide')}</div>
      ${rightFiles ? `<div class="right-files">${treeBody}</div>` : content + menu}
    </div></aside>`;
  };
  IDE.rightTermConfirm = () => `<dialog id="right-term-confirm" aria-labelledby="right-end-title"><div class="dlg"><strong id="right-end-title">结束正在运行的命令?</strong><p class="t2">这个终端里还有前台命令在跑,结束 shell 会一并终止。</p><div class="f ai g2"><span class="grow"></span>${btn('取消', 'ghost', '', 'data-action="right-end-cancel" autofocus')}${btn('结束 shell', 'danger', '', 'data-action="right-end-confirm"')}</div></div></dialog>`;

  const treeName = (name, dir, find, root) => {
    const dot = name.lastIndexOf('.'), stem = !dir && dot > 0 ? name.slice(0, dot) : name;
    let capitals = 0;
    for (const char of stem) {
      if (/\p{Lu}/u.test(char)) capitals++;
      else if (/\p{L}/u.test(char)) { capitals = 0; break; }
    }
    const hit = find?.exec(name);
    const run = value => esc(value).replace(/[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}\u3000-\u303f\uff01-\uff60]+/gu, '<span class="tree-cjk">$&</span>');
    const text = hit ? run(name.slice(0, hit.index)) + `<mark>${run(hit[0])}</mark>` + run(name.slice(hit.index + hit[0].length)) : run(name);
    return `<span class="ell tree-name${capitals >= 2 ? ' tree-caps' : ''}${root ? ' tree-root-name' : ''}">${text}</span>`;
  };
  const tr = (d, name, o = {}) => {
    const tag = o.action ? 'button' : 'div';
    const icon = U.fi(name, 's16 tree-icon', o.dir, o.open, o.icon);
    return `<${tag} class="row tr ${o.dir ? 'dir' : ''} ${o.fileParent ? 'file-parent' : ''} ${o.on ? 'on' : ''} ${o.g ? 'g' + o.g.toLowerCase() : ''}" style="--d:${d}" ${o.dir ? `aria-expanded="${o.open}"` : ''} ${o.fileParent ? 'aria-description="当前文件所在文件夹"' : ''} ${o.action ? `type="button" data-action="${o.action}" data-path="${encodeURIComponent(o.path)}"` : ''}>${icon}${treeName(name, o.dir, o.find, o.root)}${o.g ? `<span class="g">${o.g}</span>` : ''}</${tag}>`;
  };
  const treeInput = (depth, draft) => `<form class="tree-create" style="--d:${depth}"><div class="tr f ai">${U.fi(draft.value, 's16 tree-icon', draft.folder)}${draft.pending ? `${treeName(draft.value, draft.folder)}<span class="t3 fs-cap" role="status">正在创建…</span>` : `<input class="inp grow" id="tree-name" aria-label="${draft.folder ? '文件夹名' : '文件名'}" placeholder="${draft.folder ? '文件夹名' : '文件名'}" autocomplete="off" spellcheck="false" ${draft.error ? 'aria-invalid="true" aria-describedby="tree-error"' : ''}>`}</div>${draft.location ? `<div class="t3 fs-cap tree-location" role="status">${esc(draft.location)}</div>` : ''}${draft.error ? `<div class="c-err fs-cap" role="alert" id="tree-error">${esc(draft.error)}</div>` : ''}</form>`;
  const treeRows = (tree, selected, closePreview, visible, fileDir) => {
    const children = new Map();
    const find = visible ? new RegExp(tree.query.trim().replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'iu') : null;
    for (const path of tree.items.keys()) {
      if (visible && !visible.has(path) || !tree.showHidden && path.split('/').some(part => part.startsWith('.'))) continue;
      const parent = path.slice(0, Math.max(0, path.lastIndexOf('/')));
      if (!children.has(parent)) children.set(parent, []);
      children.get(parent).push(path);
    }
    function walk(parent, depth) {
      let rows = tree.draft?.parent === parent ? treeInput(depth, tree.draft) : '';
      for (const start of children.get(parent) || []) {
        let path = start;
        if (!visible && tree.nesting && path === 'src/main_test.go') continue;
        const item = tree.items.get(start), dir = item.icon === 'folder';
        while (dir && !visible && !tree.roots.includes(start) && path !== tree.draft?.parent) {
          const next = children.get(path);
          if (next?.length !== 1 || tree.items.get(next[0]).icon !== 'folder') break;
          path = next[0];
        }
        const represents = target => target === start || target === path || target.startsWith(start + '/') && path.startsWith(target + '/');
        const open = !!visible || tree.open.has(path);
        rows += tr(depth, path.slice(start.lastIndexOf('/') + 1), { ...item, path, dir, open, find, root: tree.roots.includes(start), on: represents(selected), fileParent: dir && represents(fileDir), action: closePreview && path === 'src/router.rs' ? 'tree-file-open' : 'tree-select' });
        if (dir && open) rows += walk(path, depth + 1);
        if (!visible && tree.nesting && path === 'src/main.go') {
          const end = rows.lastIndexOf('</button>');
          rows = rows.slice(0, end) + '<span data-action="tree-nested-toggle" title="展开或收起关联文件">' + ic(tree.nestedOpen ? 'chevD' : 'chevR', 's12') + '</span>' + rows.slice(end);
          if (tree.nestedOpen) rows += tr(depth + 1, 'main_test.go', { path: 'src/main_test.go', icon: 'code', action: 'tree-select' });
        }
      }
      return rows;
    }
    return walk('', 0);
  };
  IDE.treeResults = (tree, selected, closePreview, fileDir = '') => {
    const query = tree.filterOpen && tree.query.trim().toLowerCase();
    if (tree.scanning && query) return { count: 0, rows: '<div class="t3 fs-cap" role="status">正在查找文件…</div>' };
    const visible = query ? new Set() : null;
    let count = 0;
    if (query) for (const [path, item] of tree.items) {
      if (item.icon === 'folder' || !tree.showHidden && path.split('/').some(part => part.startsWith('.')) || !path.toLowerCase().includes(query)) continue;
      count++;
      for (let dir = path; dir; dir = dir.slice(0, Math.max(0, dir.lastIndexOf('/')))) visible.add(dir);
    }
    const empty = `<div class="t3 fs-cap">没有名称含「${esc(query || '')}」的文件</div>${btn('清空过滤', 'sm', '', 'data-action="tree-filter-clear"')}`;
    return { count, rows: tree.shut ? '' : query && !count ? empty : treeRows(tree, selected, closePreview, visible, fileDir) };
  };
  const treeMenuItem = (id, icon, title, extra = 'role="menuitem"', tail = '') => `<button type="button" class="mi" data-action="${id}" ${extra}>${ic(icon, 's12')}<span class="grow ell">${title}</span>${tail}</button>`;
  const treeCreateWhy = tree => tree.readOnly ? '这个项目是只读的' : tree.draft?.pending ? '正在创建，请稍候' : '';
  const treeNewItems = (tree, chooseRoot = false) => {
    const reason = treeCreateWhy(tree);
    return [['file', 'filePlus', '新建文件…'], ['folder', 'folderPlus', '新建文件夹…']].map(([kind, icon, title]) => treeMenuItem(`tree-new-${kind}`, icon, title, `role="menuitem" ${reason ? `disabled title="${reason}"` : ''} ${chooseRoot ? `data-choose-root="${kind}" aria-haspopup="menu"` : ''}`, chooseRoot ? ic('chevR', 's12') : '')).join('');
  };
  const fileToolsMenu = (tree, platform, chooseRoot = false) => {
    const item = (id, ...args) => treeMenuItem(id, ...args) + (id === 'tree-hidden' ? treeMenuItem('tree-nesting', 'layers', '嵌套关联文件', check(tree.nesting), tree.nesting ? ic('check', 's12') : '') : '');
    const check = on => `role="menuitemcheckbox" aria-checked="${on}"`;
    return `<div class="pop tree-menu" role="menu" aria-label="文件树更多操作">${treeNewItems(tree, chooseRoot)}<div class="sep"></div>${item('tree-refresh', 'refresh', '刷新')}${item('tree-collapse', 'collapseAll', '全部折叠', tree.open.size ? 'role="menuitem"' : 'disabled')}${item('tree-filter', 'filter', '过滤文件', check(tree.filterOpen), `<span class="t3 fs-cap">${platform === 'mac' ? '⌘F' : 'Ctrl+F'}</span>${tree.filterOpen ? ic('check', 's12') : ''}`)}${item('tree-hidden', 'eye', '显示隐藏文件', check(tree.showHidden), tree.showHidden ? ic('check', 's12') : '')}<div class="sep"></div>${item('tree-show-project', 'folderOpen', platform === 'mac' ? '在访达中显示项目' : '在文件管理器中显示项目', 'disabled title="演示项目没有真实目录"')}</div>`;
  };
  IDE.treeContextMenu = (tree, path, platform, kind) => {
    if (kind) return `<div class="pop tree-menu" role="menu" aria-label="选择目标文件夹">${tree.roots.map(root => treeMenuItem(`tree-new-${kind}`, 'folder', esc(root), `role="menuitem" data-root="${esc(root)}"`)).join('')}</div>`;
    if (!path) return fileToolsMenu(tree, platform, tree.roots.length > 1);
    const paged = tree.items.get(path)?.icon !== 'folder' && path !== tree.opened && !['src/router.rs', 'tests/router_test.rs', 'Cargo.toml'].includes(path);
    return `<div class="pop tree-menu" role="menu" aria-label="${esc(path)} 的操作">${treeNewItems(tree)}${paged ? treeMenuItem('tree-paged', 'fileText', '分页只读查看') : ''}</div>`;
  };
  IDE.tree = (tree, selected, treeClosePreview = false, platform = 'mac', fileDir = '') => {
    const { count, rows } = IDE.treeResults(tree, selected, treeClosePreview, fileDir);
    const reason = treeCreateWhy(tree);
    const create = (kind, icon, title) => ib(icon, 'sm', reason || title, `type="button" data-action="tree-new-${kind}" aria-label="${title}" ${reason ? 'disabled' : ''}`);
    return `<div class="grp-h tree-h"><button type="button" class="f ai g1 grow" data-action="tree-root" aria-expanded="${!tree.shut}">${ic(tree.shut ? 'chevR' : 'chevD', 's12')}${tree.roots.length ? '全栈工作区' : 'ROUTER-DEMO'}</button><span class="tree-tools">${create('file', 'filePlus', '新建文件')}${tree.roots.length ? '' : create('folder', 'folderPlus', '新建文件夹')}${ib('collapseAll', 'sm', '全部收起', 'data-action="tree-collapse"')}${ib('refresh', 'sm', '刷新', 'data-action="tree-refresh"')}${ib('more', 'sm', '更多操作', `data-action="tree-more" aria-label="更多操作" aria-haspopup="menu" aria-expanded="${tree.menu}"`)}</span>${tree.menu ? fileToolsMenu(tree, platform) : ''}</div>
    ${tree.filterOpen ? `<div class="inp search-field tree-filter">${ic('filter', 's12')}<input id="tree-filter-input" class="grow" aria-label="过滤文件名" placeholder="过滤文件名…" autocomplete="off" spellcheck="false"><span class="t3 fs-cap" id="tree-filter-count">${tree.query.trim() ? `${count} 项` : ''}</span>${ib('x', 'sm', '清空', `data-action="tree-filter-clear" aria-label="清空" ${tree.query.trim() ? '' : 'hidden'}`)}</div>` : ''}
    <div id="tree-results" class="stagger side-scroll" tabindex="-1">${rows}</div>`;
  };
  IDE.treeSections = () => `<div class="sep" style="margin:8px 2px"></div><div class="grp-h">${ic('chevD', 's12')}大纲<span class="grow"></span></div><div style="height:72px;margin:0 4px;border:1px solid var(--bd-1);border-radius:6px;overflow:hidden"><div class="sash" style="height:3px;background:var(--ac-line);opacity:.6"></div><div style="padding:4px 8px;font-size:11px" class="t2">fn match_path …</div></div><div class="grp-h" style="border-top:1px solid var(--bd-soft)">${ic('chevD', 's12')}时间线<span class="grow"></span>${ib('refresh', 'sm', '刷新')}</div><div style="height:64px;margin:0 4px 4px;border:1px solid var(--bd-1);border-radius:6px;overflow:hidden">${[['fix(router)…', 1], ['test: …', 0]].map(([m, on]) => `<div class="row ${on ? 'on' : ''}" style="height:26px;padding:0 6px">${ic('commit', 's12')}<span class="ell grow">${m}</span></div>`).join('')}</div>`;

  /** 搜索命中行。rep:替换预览(红色删除线旧文 + 绿色新文) */
  const hit = (pre, m, post, ln, rep, selected, ignored) => `<div class="row hitrow${selected ? ' on' : ''}" ${selected !== undefined ? 'data-action="search-hit"' : ''} style="padding-left:26px"><span class="ell mono">${pre}${ignored ? `<s>${m}</s>` : rep ? `<del>${m}</del><ins>${rep}</ins>` : `<mark class="hit">${m}</mark>`}${post}</span><span class="acts">${ib(ignored ? 'refresh' : 'x', 'sm', ignored ? '恢复此处' : '忽略此处', `data-action="replace-ignore" data-line="${ln}"`)}</span><span class="aux swap">${ln}</span></div>`;
  /** 项目内搜索。o.rep:展开替换行(并在命中行显示替换预览) */
  const searchExamples = [['src/router.rs', [[17, 'pub fn ', '(&self']]], ['tests/router_test.rs', [[6, 'r.', '("/Users")'], [7, 'r.', '("/users")'], [12, 'router().', '("/users/")']]]];
  IDE.searchSelection = (hidden, written) => searchExamples.map(([path, hits]) => {
    const remaining = hits.filter(([line]) => !written.has(line));
    return { path, remaining, selected: remaining.filter(([line]) => !hidden.has(line)) };
  }).filter(group => group.remaining.length);
  IDE.replacePreview = groups => {
    const files = groups.filter(group => group.selected.length);
    const count = files.reduce((sum, group) => sum + group.selected.length, 0);
    const ignored = groups.reduce((sum, group) => sum + group.remaining.length - group.selected.length, 0);
    return `<dialog id="replace-preview" aria-label="替换预览"><div class="dlg save-before"><strong>替换已列出的 ${count} 处？</strong><p class="t2">涉及 ${files.length} 个文件。${ignored ? `已忽略 ${ignored} 处，不会写入。` : ''}文件已变化或有未保存修改时将跳过。</p><div class="save-before-files">${files.map(group => `<div class="t3">${group.path}:${group.selected[0][0]}</div><div class="mono"><del>match_path</del> → <ins>find_route</ins></div>`).join('')}</div><div class="f ai g2"><span class="grow"></span><button class="btn ghost" data-action="replace-cancel" autofocus>取消</button><button class="btn pri" data-action="replace-start">执行替换</button></div></div></dialog>`;
  };
  IDE.ignoreRulesToggle = (includeIgnored, action) => {
    const tip = includeIgnored ? '当前包含忽略文件，点击恢复忽略规则' : '当前遵循忽略规则，点击包含忽略文件';
    return ib('filter', `sm search-filter${includeIgnored ? '' : ' on'}`, tip, `type="button" data-action="${action}" aria-label="遵循忽略规则" aria-pressed="${!includeIgnored}"`);
  };
  IDE.search = (o = {}) => { const r = o.rep ? 'find_route' : '';
    const groups = o.rangeError ? [] : o.groups, total = groups.reduce((sum, group) => sum + group.remaining.length, 0);
    const candidates = groups.filter(group => group.selected.length);
    const detailsStyle = o.includeIgnored ? 'sm search-filter on' : o.details ? 'sm on' : 'sm';
    const detailsTip = o.includeIgnored ? '搜索详细信息（已包含忽略文件）' : '搜索详细信息';
    return `<div class="fc g2" style="padding:0 2px 6px"><div class="f g1 ai"><span class="t3" style="width:14px">${ic(o.rep ? 'chevD' : 'chevR', 's12')}</span><div class="inp focus grow">${ic('search', 's12')}<span class="v grow">match_path</span>${tgl('Aa', 0, '区分大小写 ⌥⌘C')}${tgl('ab', 1, '全词匹配 ⌥⌘W')}${tgl('.*', 0, '正则 ⌥⌘R')}</div></div>
      ${o.rep ? `<div class="f g1 ai"><span style="width:14px"></span><div class="inp grow">${ic('swap', 's12')}<span class="v grow">find_route</span>${tgl('AB', 0, '保留大小写 ⌥⌘P')}${ib('check', 'sm', '预览替换', `data-action="replace-preview" ${!candidates.length || o.replacement === 'writing' ? 'disabled' : ''}`)}</div></div>` : ''}
      <div class="f ai g2 t3 fs-cap search-fields"><span class="grow ell">${o.rep ? '仅替换列出的匹配' : ''}</span>${ib('more', detailsStyle, detailsTip, `type="button" data-action="search-details" aria-label="${detailsTip}" aria-expanded="${!!o.details}"`)}</div>
      ${o.details ? `<div class="fc g2 search-fields">
        <div class="fc g1"><label class="t3 fs-cap" for="search-include">要包含的文件</label><div class="inp search-field"><input id="search-include" class="grow" data-search-value="searchInclude" placeholder="如 src/**, *.rs" spellcheck="false"></div></div>
        <div class="fc g1"><label class="t3 fs-cap" for="search-exclude">要排除的文件</label><div class="inp search-field"><input id="search-exclude" class="grow" data-search-value="searchExclude" placeholder="如 vendor/**" spellcheck="false">${IDE.ignoreRulesToggle(o.includeIgnored, 'search-ignored')}</div></div>
      </div>` : ''}</div>
    ${o.replacement === 'writing' ? `<div class="row" role="status"><span class="grow">已处理 0 / ${candidates.length} 个文件…</span><button class="btn sm" data-action="replace-cancel">停止</button></div>` : o.report ? `<div role="status"><div class="row t3"><span class="grow">${o.report[0]}</span>${ib('x', 'sm', '收起替换结果', 'data-action="replace-dismiss"')}</div>${o.report.slice(1).map(line => `<div class="row t3">${line}</div>`).join('')}</div>` : ''}
    <div class="t3 fs-cap f ai" style="padding:0 8px 4px"><span class="grow">${o.rangeError ? '查询有误' : `${groups.length} 个文件中 ${total} 处结果`}</span>${ib('refresh', 'sm', '重新搜索')}${ib('x', 'sm', '清除结果')}</div>
    ${o.rangeError ? `<div class="fs-cap c-err" role="alert">${esc(o.rangeError)}</div>` : ''}
    <div class="stagger side-scroll">${groups.map(group => `<div class="row proj">${ic('chevD', 's12')}${ic('code', 's12')}<span class="grow ell">${group.path.split('/').pop()}</span>${cnt(group.selected.length)}</div>${group.remaining.map(([line, pre, post]) => hit(pre, 'match_path', post, line, r, line === 17 ? !!o.selected : undefined, o.ignoredHits.has(line))).join('')}`).join('')}</div>`; };

  /** 变更行。acts:悬停时出现的行内操作;g:状态字母(M 修改 / A 新增 / D 删除 / C 冲突) */
  const GC = { A: 'c-ok', M: 'c-warn', D: 'c-err', C: 'c-err' };
  const ch = (name, dir, g, plus, minus, on, acts = '', open = '') => `<div class="row ${on ? 'on' : ''}" ${open ? `data-act="open" data-id="${open}"` : ''}>${ic('code', 's12')}<span class="ell">${name}</span><span class="t4 fs-micro ell grow">${dir}</span><span class="acts">${acts}</span>${plus ? `<span class="c-ok mono fs-micro swap">+${plus}</span>` : ''}${minus ? `<span class="c-err mono fs-micro swap">−${minus}</span>` : ''}<span class="m fs-micro ${GC[g] || 'c-warn'}" style="width:10px;text-align:center">${g}</span></div>`;
  /** Git 图谱:每行 28px 的泳道画布 + 提交说明 + 引用标签。lanes:该行经过的泳道 / 节点所在泳道 / 分叉与合并 */
  const COMMITS = [
    { m: 'fix(router): 路径匹配忽略大小写与末尾斜杠', a: '你', t: '刚刚', refs: ['HEAD', 'main'], n: 0, ln: [0] },
    { m: 'test: 补充 router 的大小写用例', a: '你', t: '2 小时', n: 0, ln: [0, 1], fork: 1 },
    { m: 'feat(auth): 支持 Bearer 令牌', a: 'Lin', t: '昨天', refs: ['feat/auth'], n: 1, ln: [0, 1] },
    { m: 'refactor: 抽出 handlers 模块', a: 'Lin', t: '昨天', n: 1, ln: [0, 1], join: 1 },
    { m: 'chore: 升级 axum 到 0.8', a: '你', t: '周一', refs: ['origin/main'], n: 0, ln: [0] },
    { m: 'docs: 补充路由匹配说明', a: 'Wen', t: '11月8日', n: 0, ln: [0] },
  ];
  const lane = (c) => { const x = (i) => 9 + i * 12; return `<svg class="gl" width="30" height="28" viewBox="0 0 30 28">${c.ln.map(i => `<path d="M${x(i)} 0V28" class="l${i}"/>`).join('')}${c.fork ? `<path d="M${x(0)} 14C${x(0)} 22 ${x(1)} 18 ${x(1)} 28" class="l1"/>` : ''}${c.join ? `<path d="M${x(1)} 14C${x(1)} 22 ${x(0)} 18 ${x(0)} 28" class="l1"/>` : ''}<circle cx="${x(c.n)}" cy="14" r="4" class="n l${c.n}"/></svg>`; };
  IDE.graph = () => `<div class="grp-h">${ic('chevD', 's12')}<span class="grow">图形</span>${ib('filter', 'sm', '仅当前分支')}${ib('refresh', 'sm')}</div>
    <div class="graph side-scroll">${COMMITS.map((c, k) => `<div class="row gr ${k === 0 ? 'on' : ''}">${lane(c)}<span class="ell grow">${c.m}</span>${(c.refs || []).map(r => `<span class="tag ${r === 'HEAD' ? 'ac' : r.startsWith('origin') ? 'info' : ''}">${r}</span>`).join('')}<span class="aux">${c.t}</span></div>`).join('')}
      <div class="gr-detail"><div class="t3 fs-cap">a3f9c21 · 你 · 刚刚</div>${ch('router.rs', 'src', 'M', 4, 1)}${ch('router_test.rs', 'tests', 'A', 12, 0)}</div></div>`;
  /** 源代码管理:提交框 + 暂存 / 更改。o.graph:展开图形分区 */
  const gh = (open, t, n, acts = '', cls = '') => `<div class="grp-h ${cls}">${ic(open ? 'chevD' : 'chevR', 's12')}<span class="grow">${t}</span><span class="acts f g1">${acts}</span>${cnt(n)}</div>`;
  /** 源代码管理(对标 VS Code):合并冲突 / 暂存 / 更改 / 储藏 / 图形;文件行悬停才出现暂存、放弃、打开文件 */
  IDE.scm = (o = {}) => `<div class="f ai g2 t3 fs-cap" style="padding:0 6px 6px">${chip('main', 'branch', 'line', 'data-act="noop"')}<span class="grow"></span>${ib('list', 'sm', '切换列表 / 树')}<span class="rel">${ib('refresh', 'sm', '同步更改 ↑1 ↓0')}</span>${ib('download', 'sm', '拉取')}${ib('more', 'sm', '更多:推送、储藏、拉取(变基)…')}</div>
    <div class="commit-box">fix(router): 路径匹配忽略大小写与末尾斜杠<span class="wand">${ib('spark', 'sm tip-u', '生成提交说明')}</span></div>
    <div class="f g1" style="padding:0 2px 8px;position:relative">${btn('提交', 'pri grow', 'check', 'style="justify-content:center;flex:1;border-radius:var(--r-sm) 0 0 var(--r-sm)"')}${ib('chevD', '', '提交并推送 / 同步 · 修改上次提交', 'data-act="cmenu" style="background:var(--ac);color:var(--on-ac);border-radius:0 var(--r-sm) var(--r-sm) 0;width:24px"')}
      ${o.cmenu ? `<div class="pop a-pop-up" style="position:absolute;right:2px;top:28px;z-index:10;width:210px"><div class="mi on">${ic('check', 's12')}<span class="grow">提交</span></div><div class="mi">${ic('upload', 's12')}<span class="grow">提交并推送</span></div><div class="mi">${ic('refresh', 's12')}<span class="grow">提交并同步</span></div><div class="sep"></div><div class="mi">${ic('edit', 's12')}<span class="grow">修改上次提交</span></div><div class="mi">${ic('undo', 's12')}<span class="grow">撤销上次提交</span></div></div>` : ''}</div>
    <div class="stagger side-scroll">${gh(1, '合并冲突', 2, ib('check', 'sm', '全部标记为已解决'), 'c-err')}${ch('router.rs', 'src', 'C', 0, 0, 0, ib('merge', 'sm', '解决冲突'), 'conflict')}${ch('mod.rs', 'src/handlers', 'C')}
      ${gh(1, '暂存的更改', 1, ib('minus', 'sm', '全部取消暂存'))}${ch('router.rs', 'src', 'M', 4, 2, 1, ib('ext', 'sm', '打开文件') + ib('minus', 'sm', '取消暂存'), 'diff:router.rs')}
      ${gh(1, '更改', 2, ib('undo', 'sm', '全部放弃') + ib('plus', 'sm', '全部暂存'))}${ch('router_test.rs', 'tests', 'M', 12, 0, 0, ib('ext', 'sm', '打开文件') + ib('undo', 'sm', '放弃更改') + ib('plus', 'sm', '暂存'))}${ch('case_test.rs', 'tests', 'A', 2, 0, 0, ib('ext', 'sm', '打开文件') + ib('undo', 'sm', '放弃更改') + ib('plus', 'sm', '暂存'))}
      ${gh(0, '储藏', 1, ib('plus', 'sm', '储藏当前更改'))}
      ${o.graph ? '' : `<div class="grp-h" style="margin-top:6px">${ic('chevR', 's12')}图形</div>`}</div>${o.graph ? IDE.graph() : ''}`;
  IDE.changeRow = ch;

  window.IDE = IDE;
})();

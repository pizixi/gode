(() => {
  const { ic, ib, esc, THEMES, SCHEMES } = U;
  const PAGES = [
    ['工作台', [['work', 'code', '编辑器'], ['empty', 'folder', '项目内编辑器空态'], ['welcome', 'file', '未打开项目'], ['search', 'search', '搜索与替换'], ['scm', 'branch', '源代码管理'], ['diff', 'diff', '差异'], ['merge', 'swap', '合并冲突'], ['terminal', 'terminal', '终端'], ['right-panel', 'panelR', '右侧面板'], ['problems', 'alert', '问题面板']]],
    ['设置', [['general', 'sliders', '通用 · 项目恢复'], ['appearance', 'palette', '外观 · 壁纸与窗口'], ['editor-settings', 'code', '编辑器 · 文件树'], ['lsp-settings', 'brain', '语言服务 · 扫描上限'], ['terminal-settings', 'terminal', '终端 · 回看'], ['shortcuts', 'kbd', '快捷键']]],
    ['规范', [['title-menus', 'layout', '顶栏菜单与弹层'], ['brand', 'palette', '应用图标']]],
  ];
  const pages = PAGES.flatMap(([, items]) => items);
  const params = new URLSearchParams(location.hash.slice(1));
  const previewPlatforms = [['mac', 'macOS'], ['win', 'Windows 11 22H2+'], ['legacy', '旧版 Windows'], ['linux', 'Linux · GTK 3'], ['opaque', '系统降低透明度']];
  const state = { page: params.get('page') || 'work', nav: 'files', panel: true, side: true, theme: params.get('theme') || 'paper', scheme: params.get('scheme') || 'a', wallpaper: '', path: '', blur: 0, opacity: 100, frost: false, platform: params.get('platform') || 'mac', frostAtLaunch: false };
  const isEmptyPage = page => page === 'empty' || page === 'welcome';
  if (isEmptyPage(state.page)) state.panel = false;
  state.zen = params.has('zen');
  if (state.zen) state.side = state.panel = false;
  const treeClosePreview = params.has('tree-close');
  state.treeFileOpen = params.get('tree-close') !== 'closed';
  const tree = { items: new Map([
    ['src', 'folder'], ['src/handlers', 'folder'], ['src/main.rs', 'code'], ['src/router.rs', 'code', 'M'], ['src/server.rs', 'code'],
    ['tests', 'folder'], ['tests/router_test.rs', 'code', 'M'], ['tests/case_test.rs', 'code', 'A'], ['docs', 'folder'], ['Cargo.toml', 'gear'], ['README.md', 'fileText'],
  ].map(([path, icon, g]) => [path, { icon, g }])), open: new Set(['src', 'tests']), shut: false, selected: null, draft: null, opened: '' };
  Object.assign(tree, { menu: params.get('tree-menu') === '1', filterOpen: params.has('tree-filter'), query: params.get('tree-filter') || '', showHidden: true });
  tree.readOnly = params.get('tree-readonly') === '1';
  tree.nesting = params.has('tree-nesting');
  tree.nestedOpen = params.get('tree-nesting') === 'open';
  if (tree.nesting) {
    tree.items.set('src/main.go', { icon: 'code' });
    tree.items.set('src/main_test.go', { icon: 'code' });
  }
  if (params.get('tree-type') === '1') {
    const names = ['README.md', 'apiClient.ts', 'HTTP2_API.go', '路由API_说明.md', 'archive-2026.12.json', '工具箱.test.ts', 'package.json', '.gitignore', 'Dockerfile', 'VeryLongConfigurationFileNameForPreview.ts'];
    tree.items = new Map([['samples', { icon: 'folder' }], ['samples/names', { icon: 'folder' }], ...names.map(name => [`samples/names/${name}`, { icon: 'fileText' }]), ...tree.items]);
    tree.open.add('samples'); tree.open.add('samples/names');
    tree.selected = 'samples/names/apiClient.ts';
  }
  const treeSync = params.get('tree-sync');
  if (treeSync === 'scanning') Object.assign(tree, { filterOpen: true, query: 'draft', scanning: true });
  if (treeSync === 'created' || treeSync === 'renamed') {
    tree.items.set(treeSync === 'created' ? 'src/draft.rs' : 'src/published.rs', { icon: 'code' });
  }
  tree.roots = params.get('tree-context') === 'workspace' ? ['router-demo', 'web-dashboard', 'docs-site'] : [];
  if (tree.roots.length) {
    tree.items = new Map(tree.roots.map(root => [root, { icon: 'folder' }]));
    tree.open.clear();
    tree.selected = tree.roots[0];
  }
  const treeParent = path => path.slice(0, Math.max(0, path.lastIndexOf('/')));
  const parentPreview = state.page === 'work' && ['nested', 'compact'].includes(params.get('tree-parent'));
  if (parentPreview) {
    const file = params.get('tree-parent') === 'compact' ? 'compact/only/a/b/chain.rs' : 'src/handlers/users.rs';
    for (let dir = treeParent(file); dir; dir = treeParent(dir)) {
      tree.items.set(dir, { icon: 'folder' });
      tree.open.add(dir);
    }
    tree.items.set(file, { icon: 'code' });
    tree.opened = tree.selected = file;
    state.treeFileOpen = false;
  }
  const treeSelection = page => tree.selected ?? (page !== 'empty' && state.treeFileOpen ? 'src/router.rs' : '');
  const externalTab = state.page === 'work' && params.get('tab-path') === 'external'
    ? ['win', 'legacy'].includes(state.platform) ? 'C:\\示例依赖\\router\\src\\router.rs' : '/示例依赖/router/src/router.rs' : '';
  if (externalTab) tree.opened = tree.selected = externalTab;
  function beginTreeCreate(folder, selected = treeSelection(state.page)) {
    if (tree.readOnly || tree.draft?.pending) return;
    const requested = tree.items.get(selected)?.icon === 'folder' ? selected : treeParent(selected);
    let parent = requested;
    while (parent && tree.items.get(parent)?.icon !== 'folder') parent = treeParent(parent);
    parent ||= tree.roots[0] || '';
    for (let dir = parent; dir; dir = treeParent(dir)) tree.open.add(dir);
    tree.shut = false;
    tree.menu = tree.filterOpen = false;
    tree.query = '';
    tree.draft = { parent, folder, value: '', error: '', pending: false, location: parent !== requested ? `创建位置：${parent || '项目根目录'}` : '' };
  }
  const createPreview = params.get('tree-create');
  if (!tree.readOnly && ['work', 'right-panel'].includes(state.page) && ['file', 'folder', 'extensionless', 'pending', 'error', 'fallback'].includes(createPreview)) {
    if (createPreview === 'fallback') tree.selected = 'src/removed/old.rs';
    beginTreeCreate(createPreview === 'folder', createPreview === 'extensionless' ? '' : treeSelection(state.page));
    if (createPreview === 'extensionless') tree.draft.value = '11';
    if (createPreview === 'pending') tree.draft.value = 'routes.rs';
    if (createPreview === 'error') Object.assign(tree.draft, { value: 'main.rs', error: '已存在同名文件「main.rs」' });
  }
  const untitledTabs = [];
  let untitled = null;
  function newUntitled(mode = 'empty') {
    untitled = { number: untitledTabs.length + 1, text: mode === 'empty' ? '' : '这是一份尚未保存的文本。', mode };
    untitledTabs.push(untitled);
  }
  const untitledPreview = params.get('untitled');
  state.untitledExit = ['exit-saving', 'exit-error'].includes(untitledPreview) ? untitledPreview : '';
  if (untitledPreview === 'restored') newUntitled();
  if (['empty', 'edited', 'saving', 'error', 'restored'].includes(untitledPreview) || state.untitledExit) newUntitled(state.untitledExit ? 'edited' : untitledPreview);
  if (state.page === 'search') state.nav = 'search';
  const rightPreview = params.get('right');
  const sampleRightTerms = ['tabs', 'menu', 'rename'].includes(rightPreview)
    ? [{ title: '✳ Claude Code', mode: 'grid' }, { title: '构建 · router-demo', mode: 'reflow' }, { title: '日志 · router-demo', mode: 'grid' }]
    : ['grid', 'loading', 'error', 'find', 'reflow', 'confirm'].includes(rightPreview)
      ? [{ title: rightPreview === 'reflow' ? '构建 · router-demo' : '✳ Claude Code', mode: rightPreview === 'confirm' ? 'grid' : rightPreview, busy: rightPreview === 'confirm' }]
      : [];
  Object.assign(state, { rightOpen: rightPreview === 'files', rightFiles: rightPreview === 'files', rightEmpty: sampleRightTerms.length || rightPreview === 'empty' ? 'empty' : rightPreview === 'no-project' || state.page === 'welcome' ? 'no-project' : 'panel', rightTerms: sampleRightTerms, rightActive: 0, rightWidth: 360, rightConfirm: rightPreview === 'confirm', rightMenu: rightPreview === 'menu', rightRename: rightPreview === 'rename' });
  let rightTermNumber = sampleRightTerms.length;
  const rightCurrent = () => state.rightTerms[state.rightActive];
  function newRightTerm() {
    if (state.rightEmpty === 'no-project') return;
    state.rightTerms.push({ title: `zsh${++rightTermNumber === 1 ? '' : ` ${rightTermNumber}`}`, mode: 'grid' });
    state.rightActive = state.rightTerms.length - 1;
    state.rightEmpty = 'empty';
  }
  function closeRightTerm() {
    state.rightTerms.splice(state.rightActive, 1);
    state.rightActive = Math.max(0, Math.min(state.rightActive, state.rightTerms.length - 1));
  }
  document.body.classList.toggle('bare', params.get('bare') === '1');
  const navs = [['files', 'folder', '文件'], ['search', 'search', '搜索'], ['scm', 'branch', '源代码管理']];
  const $ = (selector) => document.querySelector(selector);
  const action = (id) => `data-action="${id}"`;
  const buttons = () => navs.map(([id, icon, title]) => ib(icon, state.nav === id ? 'on' : '', title, action(id))).join('');
  const toolbar = () => `<div class="ide-proto-toolbar">${state.platform === 'mac' ? '<span class="lights" aria-hidden="true"><i></i><i></i><i></i></span>' : ''}${ib('panelL', '', '切换侧栏', action('side'))}${TITLE_MENUS.historyButtons()}<span class="grow" aria-hidden="true"></span>${TITLE_MENUS.paletteButton(state.platform === 'mac' ? '⌘K' : 'Ctrl+K')}${ib('panelB', '', '切换底部面板', action('panel'))}${ib('panelR', state.rightOpen && !inSettings() ? 'on' : '', '右侧面板', `${action('right-panel')} aria-label="右侧面板" aria-expanded="${state.rightOpen && !inSettings()}"`)}${ib('gear', '', '设置', action('appearance'))}</div>`;
  const startGroup = (title, rows) => `<section><div class="t3 fs-cap">${title}</div><div class="card">${rows.map(([icon, label, detail, id]) => `<button class="row" ${action(id)}>${ic(icon, 's16')}<span>${label}</span><span class="t3 fs-cap ell">${detail}</span></button>`).join('')}</div></section>`;
  const welcome = () => `<div class="ws-start"><strong>开始编辑</strong><div class="t3 fs-cap">打开文件或文件夹开始编辑。</div>${startGroup('打开', [
    ['folder', '打开文件夹…', '选择项目目录', 'empty'], ['file', '打开文件…', '编辑磁盘上的文件', 'work'],
    ['folder', '文件', '在导航栏浏览项目文件', 'welcome-files'], ['branch', '源代码管理', '暂存、提交、图谱', 'welcome-scm'],
    ['search', '在项目中搜索', '', 'welcome-search'], ['cmd', '命令面板', '快速打开文件与命令', 'palette-open'],
  ])}${startGroup('终端', [['terminal', '打开终端', '打开项目文件夹后可启动终端', 'welcome-terminal']])}</div>`;
  const empty = page => untitled ? IDE.editor({ empty: true, untitled, untitledTabs }) : `<div class="ws-in">${WS.tabStrip({ empty: true, untitledTabs })}<div class="ws-body ws-double-new">${page === 'welcome' ? welcome() : ''}</div></div>`;
  state.replacement = params.get('replace');
  const ignoredHits = new Set(state.replacement === 'protected' ? [17] : []);
  const writtenHits = new Set(['report', 'editing'].includes(state.replacement) ? [17] : []);
  const searchGroups = () => IDE.searchSelection(ignoredHits, writtenHits);
  let replaceTimer, replaceReport;
  if (['report', 'protected', 'editing'].includes(state.replacement)) replaceReport = [`已替换 ${writtenHits.size} 处${ignoredHits.size ? ' · 已忽略 1 处' : ''} · 跳过 1 个文件（3 处）`, 'tests/router_test.rs：有未保存的修改'];
  if (state.replacement === 'editing') replaceReport.push('src/router.rs：写入期间出现新的编辑，已保留草稿，请比较差异');
  state.searchIgnored = params.get('ignored') === '1';
  state.searchOpened = params.has('opened');
  state.localHistory = params.get('history');
  state.searchDetails = params.get('details') === '1' || (state.searchIgnored && params.get('details') !== '0');
  if (params.get('range') === 'invalid') {
    state.searchDetails = true;
    state.searchInclude = '{src,tests';
  }
  function searchRangeError() {
    for (const [value, label] of [[state.searchInclude, '要包含的文件'], [state.searchExclude, '要排除的文件']]) {
      if (!value?.trim()) continue;
      const invalid = `「${label}」模式无效，请检查花括号和逗号。`;
      let depth = 0, branch = 0;
      for (let offset = 0; offset < value.length; offset++) {
        const char = value[offset];
        if (char === '{') { depth++; branch = offset + 1; }
        if (char === '}' || char === ',' && depth > 0) {
          if (!depth || !value.slice(branch, offset).trim()) return invalid;
          if (char === '}') depth--;
          else branch = offset + 1;
        }
      }
      if (depth || !value.replace(/[\s,]/g, '')) return invalid;
    }
    return '';
  }
  const activeTreeDir = page => {
    if (isEmptyPage(page) || untitled || page === 'diff' || page === 'merge') return '';
    if (tree.opened) return treeParent(tree.opened);
    if (state.completion || state.largeText || state.encoding || state.external === 'diff' || state.session === 'draft-compare') return '';
    return state.treeFileOpen ? treeParent('src/router.rs') : '';
  };
  const projectTree = page => IDE.tree(tree, treeSelection(page), page === 'work' && treeClosePreview, state.platform, activeTreeDir(page));
  const treeOnRight = () => state.rightOpen && state.rightFiles;
  const sidebarBody = page => page === 'welcome' ? '' : state.nav === 'scm' ? IDE.scm({ graph: true }) : state.nav === 'search' ? IDE.search({ rep: true, selected: editorPreview.searchHit, replacement: state.replacement, report: replaceReport, groups: searchGroups(), ignoredHits, details: state.searchDetails, includeIgnored: state.searchIgnored, rangeError: searchRangeError() }) : (treeOnRight() ? '<div class="grow t3 fs-cap">文件树已在右侧显示</div>' : projectTree(page)) + IDE.treeSections();
  const rightPanel = page => IDE.rightPanel(state, !state.rightFiles ? '' : page === 'welcome' || state.rightEmpty === 'no-project' ? `<div class="right-term-state">打开项目文件夹后可浏览文件${U.btn('打开文件夹…', 'sm ghost', '', action('right-folder'))}</div>` : projectTree(page));
  const sidebar = page => `<aside class="ide-proto-side${params.get('side-scroll') === '1' ? ' side-scroll-preview' : ''}">${state.scheme !== 'c' ? `<div class="ide-proto-tools">${buttons()}</div>` : ''}<div class="side-title">${navs.find(([id]) => id === state.nav)[2]}</div><div class="side-body">${sidebarBody(page)}</div></aside>`;
  const editorPreview = params.get('find-sticky') === '1' ? { ov: 'find', sticky: true, scroll: 17 } : {};
  const symbolRename = params.get('symbol-rename');
  if (params.has('inline-diff')) editorPreview.scroll = 12;
  if (symbolRename === 'input') Object.assign(editorPreview, { ov: 'rename', scroll: 16 });
  if (params.get('definition-hover') === '1') Object.assign(editorPreview, { link: 'normalize', linkLine: 18 });
  if (params.get('definition-jump') === '1') Object.assign(editorPreview, { definitionJump: true, word: 'normalize', scroll: 12 });
  editorPreview.previewTab = params.get('preview-tab');
  editorPreview.searchHit = params.get('match') === '1';
  state.session = params.get('project-session');
  state.external = params.get('external') || (state.replacement === 'editing' ? 'changed' : '');
  state.largeText = params.get('large-text');
  state.openText = params.get('file-open');
  state.saveIssue = params.get('file-save');
  state.tablePreview = params.get('table-preview');
  state.markdown = params.get('markdown');
  state.mdCodeEdit = params.get('md-code-edit') !== '0';
  state.mdDefault = params.get('md-default') === 'source' ? 1 : 0;
  state.mdSource = state.markdown === 'source';
  if (state.mdSource) state.markdown = 'lines';
  state.mdPart = 0;
  state.tableCell = params.has('table-cell') ? [1, 1] : null;
  state.tablePart = 0;
  const initialEncoding = params.get('encoding');
  state.encoding = IDE.encodings.has(initialEncoding) || ['invalid', 'loading'].includes(initialEncoding) ? initialEncoding : '';
  state.editorRules = params.get('editorconfig');
  state.indent = IDE.indentOptions.find(([value]) => value === params.get('indent'))?.[0] || (state.editorRules === 'global' ? '4' : 'auto');
  state.indentMenuOpen = !!state.editorRules;
  const indentLabel = () => state.editorRules === 'project' ? '空格:2' : state.indent === 'auto' ? '自动缩进' : state.indent === 'tab' ? 'Tab' : `空格:${state.indent}`;
  state.completion = params.get('completion');
  state.completionChoice = 0;
  state.commandNavigation = params.get('term') === 'commands' || params.get('right') === 'commands';
  state.diffOperation = params.get('operation');
  const requestedSize = Number(params.get('editor-size'));
  const editorSize = Number.isInteger(requestedSize) && requestedSize >= 9 && requestedSize <= 24 ? requestedSize : 13;
  IDE.lineHeight = editorSize * 20 / 12;
  state.paletteLoad = params.get('palette');
  state.paletteQuery = params.get('palette-query') || '';
  state.paletteIgnored = params.get('palette-ignored') === '1';
  state.restore = params.get('restore') !== '0';
  state.backupIssue = params.get('backup');
  state.settingSaveError = params.get('settings-save') === 'error';
  const splitExample = params.get('split-tabs') === 'close';
  const splitFiles = ['api', 'web'];
  const sessionEditor = () => {
    if (state.largeText && !untitled) return IDE.largeText(state.largeText, tree.opened || undefined);
    if (state.page === 'work' && state.markdown === 'split') {
      return '<div class="rename-example">' + [true, false].map(mdSource => '<div class="ws-in">' + IDE.markdownView({markdown: 'lines', mdSource}, '交接记录.md', false) + '</div>').join('') + '</div>';
    }
    if (state.page === 'work' && ['loading', 'error'].includes(state.openText)) {
      const loading = state.openText === 'loading';
      return `<div class="ws-in">${WS.tabStrip({ empty: true, createdFile: 'src/router.rs' })}<div class="ide-proto-empty" role="status"><p>${loading ? '正在打开文件…' : '无法打开:找不到文件'}</p><div class="f g2">${loading ? U.btn('取消打开', 'sm ghost', '', action('file-open-cancel')) : U.btn('重试', 'sm', '', action('file-open-retry')) + U.btn('在资源管理器中显示', 'sm ghost', '', action('file-open-cancel')) + U.btn('用默认应用打开', 'sm ghost', '', action('file-open-cancel'))}</div></div></div>`;
    }
    if (state.page === 'work' && state.markdown && !untitled) return IDE.markdownView(state, tree.opened, THEMES.find(theme => theme.id === state.theme)?.dark);
    if (state.page === 'work' && state.tablePreview) return IDE.tablePreview(state);
    if (state.page === 'work' && state.completion) return IDE.completionExample(state.completion, state.completionChoice);
    if (params.has('split-tabs')) return '<div class="rename-example split-tabs">' + splitFiles.map((dir, i) => {
      const tabs = WS.tabStrip({treeClosePreview: splitExample}).replace('router.rs</span>', 'router.rs <small class="t3">' + dir + '</small></span>');
      return '<div class="ws-in" data-pane="' + i + '" data-active="' + (i === 0) + '">' + tabs + '<div class="ws-body">' + IDE.fileView({ file: 'router.rs' }) + '</div></div>';
    }).join('') + '</div>';
    if (tree.items.get(tree.opened)?.renameExample && !untitled) return WS.renameExample(tree.opened);
    if (tree.opened && !untitled) return IDE.editor({ empty: !state.treeFileOpen, createdFile: tree.opened, readOnly: tree.opened === externalTab, roots: tree.roots, untitledTabs });
    if (state.page === 'work' && treeClosePreview) {
      if (!state.treeFileOpen) return empty('empty');
      return IDE.editor({ ...editorPreview, untitled, untitledTabs, treeClosePreview });
    }
    if (untitled) return IDE.editor({ ...editorPreview, untitled, untitledTabs });
    if (state.encoding) return IDE.encodingView(state.encoding);
    if (state.session === 'loading') return '<div class="ide-proto-empty" role="status">正在恢复文件…</div>';
    if (state.session === 'missing') return `<div class="ide-proto-empty">${ic('file', 's20')}<p class="t3">无法打开:找不到文件</p><div class="f g2"><button class="btn" ${action('session-dismiss')}>在资源管理器中显示</button><button class="btn" ${action('session-dismiss')}>用默认应用打开</button></div></div>`;
    const banner = state.session === 'draft-conflict'
      ? `<div class="draft-note" role="status"><span class="grow">已恢复草稿。磁盘上的文件已被修改。</span><button class="btn sm" ${action('draft-compare')}>比较差异</button><button class="btn sm ghost" ${action('session-dismiss')}>重新载入</button></div>`
      : state.session === 'draft' ? '<div class="draft-note" role="status">已恢复未保存草稿。保存后写入磁盘。</div>' : '';
    return banner + IDE.externalChange(state.external) + (state.session === 'draft-compare' || state.external === 'diff' ? IDE.diffView() : IDE.editor({ ...editorPreview, untitledTabs }));
  };
  const work = (page) => `<div class="ide-proto-body">${state.scheme === 'c' ? `<aside class="ide-proto-rail">${buttons()}</aside>` : ''}${state.side ? sidebar(page) : ''}<section class="ide-proto-main"><div class="ide-proto-editor-row" style="--right-width:${state.rightWidth}px"><div class="ide-proto-editor">${isEmptyPage(page) ? empty(page) : page === 'merge' ? WS.conflict() : page === 'diff' ? IDE.diffView({ operation: state.diffOperation, sel: !!state.diffOperation, unified: params.get('diff-layout') === 'unified' }) : ['work', 'search'].includes(page) ? sessionEditor() : IDE.editor({})}</div>${state.rightOpen ? rightPanel(page) : ''}</div>${state.panel || page === 'problems' ? (page === 'welcome' ? `<div class="bpanel"><div class="tabs"><span class="tab on">终端</span>${ib('x', 'sm', '关闭面板', action('panel'))}</div><div class="row t3">打开项目文件夹后可启动终端 ${U.btn('打开文件夹…', 'sm ghost', '', action('empty'))}</div></div>` : IDE.bpanel(page === 'problems' ? 'problems' : 'term', { history: page === 'terminal', reflow: page === 'terminal' && params.get('term') === 'reflow' })) : ''}</section></div>`;
  const desc = (title, detail, control) => `<div class="set-row"><div class="grow"><div class="m">${title}</div><div class="d">${detail}</div></div>${control}</div>`;
  const restoreLabel = '恢复上次的项目与布局';
  const general = () => `<div class="ide-proto-settings"><div class="f ai jb g2"><h2>通用</h2><button class="btn" ${action('work')}>关闭</button></div><div class="set-grp"><div class="gt">启动与窗口</div><div class="card">
    ${desc(restoreLabel, '启动时打开上次的项目；在本机记住布局、未命名标签和未保存草稿。', `<button type="button" class="tog${state.restore ? ' on' : ''}" role="switch" aria-label="${restoreLabel}" aria-checked="${state.restore}" ${action('toggle-restore')}></button>`)}
    </div></div></div>`;
  const filePreviewLabel = '单击打开预览标签';
  state.filePreview = params.get('file-preview') !== '0';
  state.autosave = params.get('autosave') === 'focus' ? 2 : 1;
  const formatPreview = params.get('format-save');
  const formatTypes = ['Go', 'JSON', 'Markdown', 'JavaScript', 'TypeScript', 'Python', 'HTML', 'CSS', 'Rust', 'Java', 'C/C++', 'Shell', 'YAML', 'TOML', '纯文本', '无扩展名'];
  const formatSelected = new Set(formatPreview === 'none' ? [] : formatPreview === 'selected' ? ['Go', 'JSON'] : formatTypes.filter(type => formatPreview !== 'python-off' || type !== 'Python'));
  let formatSave = ['on', 'python-off', 'selected', 'none', 'error'].includes(formatPreview);
  let formatSaveError = formatPreview === 'error';
  let indentSaveError = params.get('indent') === 'error';
  const projectChoices = [params.has('project-options') ? 2 : 0, 0, 0, 0, 0];
  const projectOptions = () => ['项目自动保存', '保存时格式化', 'CodeLens', '嵌套关联文件', '记录本地历史'].map((title, index) => desc(title, '', U.seg(index ? ['跟随全局', '关', '开'] : ['跟随全局', '关', '延时', '失焦'], projectChoices[index], '', 'project-choice-' + index))).join('');
  const formatSettings = () => {
    const toggle = (id, label, on, disabled = false) => `<button class="tog${on ? ' on' : ''}" type="button" role="switch" aria-label="${label}" aria-checked="${on}" ${action(id)} ${disabled ? 'disabled' : ''}></button>`;
    return `<div class="set-grp"><div class="gt">Markdown 与格式化</div><div class="card">
      ${desc('Markdown 默认视图', '打开 .md、.markdown 和 .mdc 时使用的视图。可在当前标签单独切换。', U.seg(['所见即所得', '源码'], state.mdDefault, '', 'md-default'))}
      ${desc('保存时格式化', '保存时使用内置格式化。关闭总开关会保留各类型的选择。', toggle('format-save', '保存时格式化', formatSave))}
      ${desc('文件类型', '可多选。全选或全不选也决定新类型的默认值；之后可单独调整。', ['全选', '全不选'].map((label, index) => `<button class="btn sm" ${action(index ? 'format-none' : 'format-all')} ${formatSave ? '' : 'disabled'}>${label}</button>`).join(''))}
      <div class="format-types" role="group" aria-label="保存时格式化的文件类型">${formatTypes.map(type => `<label><input type="checkbox" data-format-type="${type}" ${formatSelected.has(type) ? 'checked' : ''} ${formatSave ? '' : 'disabled'}>${type}</label>`).join('')}</div>
      <div class="format-note t3 fs-cap">已选 ${formatSelected.size} / ${formatTypes.length} · Go、JSON、Markdown 使用内置规则，其他文本仅整理空白。</div>
    </div></div>`;
  };
  const editorSettings = () => `<div class="ide-proto-settings"><div class="f ai jb g2"><h2>编辑器</h2><button class="btn" ${action('work')}>关闭</button></div>
    <div class="set-grp"><div class="gt">字号与缩进</div><div class="card">${desc('缩进', '自动检测文件缩进，无法判断时跟随语言；项目 .editorconfig 优先。', `<select data-pick="indent" aria-label="缩进">${IDE.indentOptions.map(([value, label]) => `<option value="${value}" ${value === state.indent ? 'selected' : ''}>${label}</option>`).join('')}</select>`)}${desc('自动保存', '', U.seg(['关', '延时', '失焦'], state.autosave, '', 'editor-autosave'))}</div></div>
    ${formatSettings()}
    <div class="set-grp"><div class="gt">当前项目 · router-demo</div><div class="card">${projectOptions()}</div></div>
    <div class="set-grp"><div class="gt">文件树</div><div class="card">
    ${desc(filePreviewLabel, '开启时单击预览、双击保留；关闭时单击直接保留。修改预览文件时会自动保留标签。', `<button type="button" class="tog${state.filePreview ? ' on' : ''}" role="switch" aria-label="${filePreviewLabel}" aria-checked="${state.filePreview}" ${action('toggle-file-preview')}></button>`)}
    </div></div></div>`;
  state.shortcutRecording = params.get('record') === '1' ? '向下拆分' : '';
  state.shortcutConflict = params.get('conflict') === '1';
  state.shortcutSaveError = params.get('save-shortcut') === 'error';
  const shortcutSettings = () => {
    const mac = state.platform === 'mac';
    const cmd = mac ? '⌘' : 'Ctrl';
    const alt = mac ? '⌥' : 'Alt';
    const shift = mac ? '⇧' : 'Shift';
    const groups = [
      ['工作台', [['项目内替换', `${cmd} ${shift} H`], ['显示 / 隐藏问题面板', `${cmd} ${shift} M`], ['最大化 / 还原底部面板', `${cmd} ${shift} J`]]],
      ['编辑器', [
        ['Go 调试或继续', 'F5'], ['切换 Go 断点', 'F9'],
        ['当前文件查找', `${cmd} F`], ['当前文件替换', mac ? '⌘ ⌥ F' : 'Ctrl H'],
        ['下一个标签', 'Ctrl Tab'], ['上一个标签', `Ctrl ${shift} Tab`], ['向右拆分', `${cmd} \\`], ['向下拆分', `${cmd} ${alt} \\`],
        ['选中当前行', `${cmd} L`], ['向上移动行', `${alt} ↑`], ['向下移动行', `${alt} ↓`],
        ['向上复制行', `${alt} ${shift} ↑`], ['向下复制行', `${alt} ${shift} ↓`],
        ['重复选区或当前行', `${cmd} ${shift} D`], ['删除当前行', `${cmd} ${shift} K`],
        ['在上方插入空行', `${cmd} ${shift} ⏎`], ['在下方插入空行', `${cmd} ⏎`],
        ['增加缩进', `${cmd} ]`], ['减少缩进', `${cmd} [`],
        ['在上方添加光标', `${cmd} ${alt} ↑`], ['在下方添加光标', `${cmd} ${alt} ↓`], ['在所选行末添加光标', `${alt} ${shift} I`],
        ['折叠当前块', mac ? '⌘ ⌥ [' : 'Ctrl Shift ['], ['展开当前块', mac ? '⌘ ⌥ ]' : 'Ctrl Shift ]'],
      ]],
      ['终端', [['显示 / 隐藏底部终端', 'Ctrl `'], ['新建底部终端', `Ctrl ${shift} ${'`'}`], ['终端查找', `${cmd} F`]]],
    ];
    const binding = (title, keys) => `<button class="btn sm" ${action('shortcut-record')} data-shortcut="${esc(title)}" aria-label="修改${esc(title)}的快捷键">${title === state.shortcutRecording ? '按下新快捷键…' : keys.split(' ').map(key => `<kbd>${esc(key)}</kbd>`).join(' ')}</button>`;
    return `<div class="ide-proto-settings"><div class="f ai jb g2"><h2>快捷键</h2><button class="btn" ${action('work')}>关闭</button></div><p class="t3">点击键帽录制。输入修饰键加按键，或使用功能键；系统保留键和作用域冲突会提示。</p>
      ${state.shortcutRecording ? `<div class="draft-note" role="status">正在录制：按下新快捷键，或按 Esc 取消。 <button class="btn sm" ${action('shortcut-cancel')}>取消</button></div>` : ''}
      ${state.shortcutConflict ? '<div class="draft-note" role="alert">与「项目内搜索」（工作台）的快捷键冲突。</div>' : ''}
      ${groups.map(([group, items]) => `<div class="set-grp"><div class="gt">${group}</div><div class="card">${items.map(([title, keys]) => desc(title, group === '编辑器' ? '焦点位于编辑区时生效。' : title === '终端查找' ? '焦点位于终端时生效。' : '', binding(title, keys))).join('')}</div></div>`).join('')}
      <button class="btn" ${action('shortcut-cancel')}>恢复默认</button></div>`;
  };
  const changed = () => state.path || state.blur || state.opacity !== 100 || state.frost;
  const sample = '示例壁纸';
  const wallpaperErrors = {
    error: '无法加载壁纸。请重新选择或清除。',
    'file-limit': '图片文件超过 192 MiB。请压缩图片后重新选择。',
    'pixel-limit': '图片分辨率超出解码安全上限。请缩小图片后重新选择。',
  };
  const restartNeeded = () => state.platform === 'win' && state.frost !== state.frostAtLaunch;
  const opacityDisabled = () => state.platform === 'opaque' || state.platform === 'win' && (state.frost || state.frostAtLaunch);
  const frostDisabled = () => ['legacy', 'linux', 'opaque'].includes(state.platform);
  const frostHint = () => {
    if (state.platform === 'opaque') return '系统要求降低透明度，已暂停窗口透明和系统磨砂。';
    if (state.platform === 'legacy') return '此系统不支持原生磨砂；仍可使用壁纸模糊和整窗半透明。';
    if (state.platform === 'linux') return 'Linux 不提供原生磨砂；仍可使用壁纸模糊，整窗半透明取决于桌面合成器。';
    if (restartNeeded()) return 'Windows 的磨砂和整窗半透明不能同时使用。退出应用后重新打开，即可切换。';
    if (state.frost && state.wallpaper) return '当前壁纸覆盖系统背景，清除壁纸后可看到磨砂。';
    if (state.platform === 'win' && state.frostAtLaunch) return '磨砂窗口固定为 100% 不透明度；关闭磨砂并重新打开后可调整。';
    return '';
  };
  const wallpaperState = params.get('wallpaper');
  if (wallpaperState === 'sample') state.wallpaper = state.path = sample;
  if (wallpaperState === 'loading') Object.assign(state, { path: '风景.jpg', loading: true });
  if (Object.hasOwn(wallpaperErrors, wallpaperState)) Object.assign(state, { path: '风景.png', error: wallpaperState });
  state.saving = params.get('save') === 'loading';
  state.saveError = params.get('save') === 'error';
  let loadID = 0;
  const appearance = () => `<div class="ide-proto-settings"><div class="f ai jb g2"><h2>外观</h2><button class="btn" ${action('work')}>关闭</button></div><div class="set-grp"><div class="gt">壁纸与窗口</div><div class="card">
    ${desc('窗口壁纸', '图片居中铺满窗口；支持 PNG、JPEG、WebP、GIF、BMP、TIFF。大图自动缩放，不修改原文件。', `<button class="btn" ${action('choose')}>选择图片…</button><button class="btn" ${action('sample')}>示例</button><button class="btn" ${action('clear')} ${state.path ? '' : 'disabled'}>清除</button><input id="wallpaper-file" type="file" accept="image/png,image/jpeg,image/webp,image/gif,image/bmp,image/tiff" hidden>`)}
    <div class="ide-proto-load t3" role="status">${state.loading ? '正在加载壁纸…' : state.error ? `<span class="c-err">${wallpaperErrors[state.error]}</span>` : ''}</div>
    ${desc('壁纸模糊', '只模糊图片,不模糊代码与界面文字。', `<input aria-label="壁纸模糊" data-pref="blur" type="range" min="0" max="24" step="2" value="${state.blur}" ${state.wallpaper ? '' : 'disabled'}><output>${state.blur} px</output>`)}
    ${desc('窗口不透明度', '低于 100% 时可看见窗口后方，包括文字在内的整个窗口一起变透明。', `<input aria-label="窗口不透明度" data-pref="opacity" type="range" min="60" max="100" step="5" value="${state.opacity}" ${opacityDisabled() ? 'disabled' : ''}><output>${state.opacity}%</output>`)}
    ${desc('系统背景模糊', '使用原生磨砂材质。Windows 仅支持 Windows 11 22H2 或更新版本。', `<input aria-label="系统背景模糊" data-pref="frost" type="checkbox" ${state.frost ? 'checked' : ''} ${frostDisabled() ? 'disabled' : ''}>`)}
    ${desc('恢复默认', '清除壁纸,关闭模糊,将窗口恢复为完全不透明。', `<button class="btn" ${action('reset')} ${changed() ? '' : 'disabled'}>恢复默认</button>`)}
    <div class="ide-proto-appearance-note t3" role="status">${state.path ? esc(state.path) : '未选择壁纸，使用窗口背景。'}${frostHint() ? `<br>${frostHint()}` : ''}${restartNeeded() ? ` <button class="btn" ${action('reopen')}>模拟重新打开</button>` : ''}${state.saving ? '<br>正在保存外观…' : ''}${state.saveError ? `<br><span class="c-err">外观未保存。请检查设置目录权限后重试。</span> <button class="btn" ${action('retry-save')}>重试保存</button>` : ''}</div>
    </div></div><p class="t3">改动自动保存。大图缩略纹理仅在本机缓存；设置备份不包含路径或图片。取消选择保留原设置，文件失效时可重新选择。高对比度模式不显示壁纸。</p></div>`;
  const scrollbackPreview = params.get('scrollback');
  let scrollback = ['saved', 'error'].includes(scrollbackPreview) ? 2000 : 10000;
  let scrollbackDraft = scrollbackPreview === 'invalid' ? '100000' : scrollbackPreview === 'edited' ? '2000' : String(scrollback);
  let scrollbackSaveError = scrollbackPreview === 'error';
  const validScrollback = () => /^\d+$/.test(scrollbackDraft.trim()) && Number(scrollbackDraft) >= 500 && Number(scrollbackDraft) <= 50000;
  const terminalSettings = () => `<div class="ide-proto-settings"><div class="f ai jb g2"><h2>终端</h2><button class="btn" ${action('work')}>关闭</button></div><div class="set-grp"><div class="gt">外观</div><div class="card">${desc('回看行数', '500–50,000 行，默认 10,000。自动折行不额外计数；仅对新终端生效。回车应用，Esc 取消。', `<div><div class="f ai g2"><input class="inp" id="scrollback-input" aria-label="回看行数" inputmode="numeric" style="width:84px"><button class="btn sm" ${action('scrollback-apply')}>应用</button>${scrollback !== 10000 ? `<button class="btn sm ghost" ${action('scrollback-reset')}>恢复默认</button>` : ''}</div><div class="fs-cap" role="status" id="scrollback-invalid">请输入 500–50,000 的整数</div></div>`)}</div></div>${scrollbackSaveError ? `<div role="status">终端回看设置未保存。请检查设置目录权限后重试。<button class="btn sm" ${action('scrollback-retry')}>重试保存</button></div>` : ''}</div>`;
  function syncScrollbackField() {
    const input = $('#scrollback-input');
    input.value = scrollbackDraft;
    input.setAttribute('aria-invalid', String(!validScrollback()));
    $('#scrollback-invalid').hidden = validScrollback();
    $('[data-action="scrollback-apply"]').disabled = !validScrollback() || Number(scrollbackDraft) === scrollback;
  }
  const scanPreview = params.get('scan-limit');
  state.scanIgnored = false;
  let scanLimit = ['saved', 'error'].includes(scanPreview) ? 800 : 2000;
  let scanDraft = scanPreview === 'invalid' ? '6000' : scanPreview === 'edited' ? '800' : String(scanLimit);
  if (scanPreview === 'error') state.settingSaveError = true;
  const validScanLimit = () => /^\d+$/.test(scanDraft.trim()) && Number(scanDraft) >= 1 && Number(scanDraft) <= 5000;
  const lspSettings = () => `<div class="ide-proto-settings"><div class="f ai jb g2"><h2>语言服务</h2><button class="btn" ${action('work')}>关闭</button></div>
    <div class="set-grp"><div class="gt">语言服务</div><div class="card">${desc('工作区扫描文件上限', '1–5,000 个候选文件，默认 2,000。下次检查生效，不限制服务器返回的全局诊断。回车应用，Esc 取消。', `<div><div class="f ai g2"><input class="inp" id="scan-limit" aria-label="工作区扫描文件上限" inputmode="numeric" style="width:84px"><button class="btn sm" ${action('scan-apply')}>应用</button>${scanLimit !== 2000 ? `<button class="btn sm ghost" ${action('scan-reset')}>恢复默认</button>` : ''}</div><div class="fs-cap" role="status" id="scan-invalid">请输入 1–5,000 的整数</div></div>`)}
    ${desc('扫描时包含被 gitignore 的文件', '开启时跳过 Git 忽略规则，仍排除隐藏项及 target、node_modules 等常见产物目录。', `<button class="tog${state.scanIgnored ? ' on' : ''}" role="switch" aria-label="扫描时包含被 gitignore 的文件" aria-checked="${state.scanIgnored}" ${action('scan-ignored')}></button>`)}</div></div></div>`;
  function syncScanLimit() {
    const page = $('.ide-proto-settings');
    if (page && !$('#delve-path')) page.insertAdjacentHTML('beforeend', '<div class="set-grp"><div class="gt">Go 调试</div><div class="card"><div class="row"><span class="grow">Delve 路径</span><input class="inp" id="delve-path" aria-label="Delve 路径" placeholder="dlv"></div><div class="t3 fs-cap">留空时使用 PATH 中的 dlv。请选择支持当前 Go 版本的调试器。</div></div></div>');
    const field = $('#scan-limit');
    field.value = scanDraft;
    field.setAttribute('aria-invalid', String(!validScanLimit()));
    $('#scan-invalid').hidden = validScanLimit();
    $('[data-action="scan-apply"]').disabled = !validScanLimit() || Number(scanDraft) === scanLimit;
  }
  const settings = { general, appearance, 'editor-settings': editorSettings, 'lsp-settings': lspSettings, 'terminal-settings': terminalSettings, shortcuts: shortcutSettings };
  const inSettings = () => Object.hasOwn(settings, state.page);
  const brandSpec = () => {
    const samples = (items, theme) => `<div class="spec f ai g4" style="flex-wrap:wrap">${items.map(([label, size, mode]) => `<div class="fc ai g2">${U.brand.app({ s: 'grid', m: mode, t: theme, z: size })}<span class="t3">${label}</span></div>`).join('')}</div>`;
    return `<div class="ds"><h1>应用图标 · 棋盘</h1><p class="lede">3×3 方块居中铺开，占 824 单位底板宽度的约 87%。棋盘宽 720，每格 216、间隙 36、圆角 56；底板和外部透明区不变。</p>
      <section class="sec"><h2>Windows · 棋盘深色</h2><p>资源管理器、快捷方式、安装程序、任务栏、设置和关于共用同一图标。设置中仅保留应用图标预览。</p>${samples([['16 px', 16, 'dark'], ['32 px', 32, 'dark'], ['48 px', 48, 'dark'], ['128 px', 128, 'dark']], 'paper')}</section>
      <section class="sec"><h2>macOS · 棋盘外观</h2><p>选用棋盘时，各外观和配色采用相同几何。应用图标设置继续管理 Dock、切换器和访达的图标。</p>${samples([['浅色', 96, 'light'], ['深色', 96, 'dark'], ['透明', 96, 'clear'], ['着色', 96, 'tint']], state.theme)}</section></div>`;
  };
  function paint() {
    const preview = $('.ide-proto-window');
    const wallpaper = $('.ide-proto-wallpaper');
    preview.style.setProperty('--editor-size', editorSize + 'px');
    preview.style.setProperty('--editor-line-height', IDE.lineHeight + 'px');
    preview.style.setProperty('--window-opacity', state.platform === 'opaque' || state.platform === 'win' && state.frostAtLaunch ? 1 : state.opacity / 100);
    preview.classList.toggle('frost', !state.wallpaper && state.frost && (state.platform === 'mac' || state.platform === 'win' && state.frostAtLaunch));
    preview.classList.toggle('has-wallpaper', !!state.wallpaper);
    wallpaper.classList.toggle('sample', state.wallpaper === sample);
    wallpaper.style.backgroundImage = state.wallpaper && state.wallpaper !== sample ? `url("${state.wallpaper}")` : '';
    wallpaper.style.filter = `blur(${state.blur}px)`;
  }
  function fitRightTabs() {
    const strip = $('.right-term-tabs');
    if (!strip) return;
    const tabs = [...strip.querySelectorAll('.right-term-slot')];
    const count = Math.max(1, Math.floor((strip.clientWidth - 20) / 73));
    const end = Math.min(tabs.length, Math.max(count, state.rightActive + 1));
    tabs.forEach((tab, index) => { tab.hidden = index < end - count || index >= end; });
    strip.toggleAttribute('data-multiple', Math.min(count, tabs.length) > 1);
  }
  function submitTreeCreate(delay = 250) {
    const draft = tree.draft;
    if (!draft || draft.pending) return;
    const input = $('#tree-name');
    if (input) draft.value = input.value;
    const parts = draft.value.trim().replace(/\/$/, '').split('/');
    if (parts.some(part => !part.trim() || part === '.' || part === '..' || /[\\\x00-\x1f\x7f]/.test(part))) {
      draft.error = '请输入有效的相对名称';
      return render();
    }
    let path = draft.parent;
    const paths = parts.map(name => (path = path ? `${path}/${name}` : name));
    if (tree.items.has(path) || paths.some(part => tree.items.has(part) && tree.items.get(part).icon !== 'folder')) {
      draft.error = `已存在同名文件「${draft.value}」`;
      return render();
    }
    draft.pending = true;
    draft.error = '';
    render();
    setTimeout(() => {
      if (tree.draft !== draft) return;
      for (const part of paths) {
        const folder = part !== path || draft.folder;
        if (!tree.items.has(part)) tree.items.set(part, { icon: folder ? 'folder' : 'fileText', created: true });
        if (folder) tree.open.add(part);
      }
      tree.draft = null;
      tree.selected = path;
      tree.shut = false;
      for (let dir = draft.parent; dir; dir = treeParent(dir)) tree.open.add(dir);
      if (!draft.folder) {
        tree.opened = path;
        untitled = null;
        if (state.page === 'empty') state.treeFileOpen = false;
        show('work');
      } else render();
      $(`.tr[data-path="${encodeURIComponent(path)}"]`)?.scrollIntoView({ block: 'nearest' });
    }, delay);
  }
  function toggleTreeFilter() {
    tree.menu = false;
    tree.filterOpen = !tree.filterOpen;
    if (!tree.filterOpen) tree.query = '';
    render();
    $(tree.filterOpen ? '#tree-filter-input' : '[data-action="tree-more"]')?.focus();
  }
  let treeContext = null;
  function closeTreeMenu() {
    treeContext = null;
    tree.menu = false;
    $('.tree-menu')?.remove();
    $('[data-action="tree-more"]')?.setAttribute('aria-expanded', 'false');
  }
  function openTreeContext(anchor, x, y, kind = '') {
    closeTreeMenu();
    const path = decodeURIComponent(anchor.dataset.path || '');
    treeContext = { anchor, path, x, y, kind };
    document.body.insertAdjacentHTML('beforeend', IDE.treeContextMenu(tree, path, state.platform, kind));
    const menu = $('.tree-menu');
    menu.classList.add('tree-context');
    menu.style.left = `${Math.max(0, Math.min(x, innerWidth - menu.offsetWidth))}px`;
    menu.style.top = `${Math.max(0, Math.min(y, innerHeight - menu.offsetHeight))}px`;
    menu.tabIndex = -1;
    (menu.querySelector('button:not(:disabled)') || menu).focus({ preventScroll: true });
  }
  function closePalettePreview() {
    state.paletteLoad = false;
    const dialog = $('#palette-loading');
    dialog.close();
    dialog.remove();
    $('.ib[data-action="palette-open"]')?.focus();
  }
  function paletteFileRows(query) {
    if (!query.trim()) return '<div class="t3 fs-cap">最近访问</div><div class="row">router.rs　<small>src</small></div><div class="row">main.rs　<small>src</small></div>';
    if (query.startsWith('>')) return '<div class="row">格式化文档</div>';
    if (query.startsWith('#') || query.includes('@')) {
      const needle = query.split(/[#@]/).pop().toLowerCase();
      const rows = [['match_path', 17], ['normalize', 23]].filter(([name]) => name.includes(needle));
      return '<div class="t3 fs-cap">' + (query.startsWith('#') ? '工作区符号' : '文件符号') + '</div>' + (rows.map(([name, line]) => '<div class="row"><strong class="grow">' + name + '</strong>src/router.rs:' + line + '</div>').join('') || '没有匹配的项');
    }
    const position = query.trim().match(/^(.*?):([1-9]\d*)(?::([1-9]\d*))?$/);
    if (position && !position[1]) return `<div class="row"><span class="grow">转到第 ${position[2]} 行</span><span class="t3">当前文件</span></div>`;
    const needle = (position ? position[1] : query).trim().replaceAll('\\', '/').toLowerCase();
    const matches = ['api/src', 'web/src'].filter(dir => {
      const path = `${dir}/router.rs`;
      let start = 0;
      for (const char of needle) {
        const index = path.indexOf(char, start);
        if (index < 0) return false;
        start = index + 1;
      }
      return true;
    });
    return matches.map(dir => `<div class="row"><span class="grow">router.rs</span><span class="t3">${dir}</span></div>`).join('') || '<div class="row t3">没有匹配的项</div>';
  }
  function showPalettePreview() {
    const mode = state.paletteLoad === 'files' ? '快速打开文件' : state.paletteLoad === 'commands' ? '执行命令' : '搜索命令与文件';
    const items = state.paletteLoad === 'files' ? `<div id="palette-file-rows">${paletteFileRows(state.paletteQuery)}</div>` : `<div class="row">Git：打开提交图谱</div><button class="row" ${action('right-files')}>${ic('folder', 's12')}在右侧显示文件树</button>` + (state.page === 'work' ? `<button class="row" ${action('completion-open')}>触发代码补全 <kbd>Ctrl+Space</kbd></button>` : '');
    const extra = state.paletteLoad === 'loading' ? '<div class="row t3" role="status">正在查找文件…</div>' : '';
    const rules = state.paletteLoad === 'files' ? IDE.ignoreRulesToggle(state.paletteIgnored, 'palette-ignored') : '';
    $('#vmain').insertAdjacentHTML('beforeend', `<dialog id="palette-loading" aria-label="${mode}"><div class="dlg save-before"><div class="inp search-field">${ic('search', 's16')}<input class="grow" aria-label="${mode}" placeholder="${mode}" data-search-value="paletteQuery" autofocus>${rules}</div>${items}${extra}<button class="btn ghost" ${action('palette-close')}>关闭</button></div></dialog>`);
    const dialog = $('#palette-loading');
    dialog.querySelector('input').value = state.paletteQuery;
    dialog.addEventListener('cancel', event => { event.preventDefault(); closePalettePreview(); });
    dialog.showModal();
  }
  function render() {
    if (treeContext) closeTreeMenu();
    document.body.dataset.theme = state.theme;
    document.body.dataset.scheme = state.scheme;
    document.body.toggleAttribute('data-reduced-transparency', state.platform === 'opaque');
    $('#vbar').innerHTML = `<strong class="ttl">gode · 编辑器设计稿</strong><span class="grow"></span>${state.page === 'appearance' ? `<label>窗口预览 <select data-pick="platform">${previewPlatforms.map(([id, label]) => `<option value="${id}" ${id === state.platform ? 'selected' : ''}>${label}</option>`).join('')}</select></label>` : ''}<label>布局 <select data-pick="scheme">${SCHEMES.map(s => `<option value="${s.id}" ${s.id === state.scheme ? 'selected' : ''}>${s.name}</option>`).join('')}</select></label><label>主题 <select data-pick="theme">${THEMES.map(t => `<option value="${t.id}" ${t.id === state.theme ? 'selected' : ''}>${t.name}</option>`).join('')}</select></label>`;
    $('#vlist').innerHTML = PAGES.map(([group, items]) => `<div class="grp-h">${group}</div>${items.map(([id, icon, title]) => `<button class="row ${id === state.page ? 'on' : ''}" data-page="${id}">${ic(icon, 's12')}<span>${title}</span></button>`).join('')}`).join('');
    if (state.page === 'title-menus') {
      $('#vmain').innerHTML = TITLE_MENUS.render(params, work('work'), state.rightOpen) + STATUS_BLOCK(state.page);
      TITLE_MENUS.bind($('#vmain'));
    } else if (state.page === 'brand') {
      $('#vmain').innerHTML = brandSpec() + STATUS_BLOCK(state.page);
    } else {
      const encoding = state.page === 'work' && !tree.opened && !untitled && state.encoding;
      const format = !encoding ? 'UTF-8 · LF' : IDE.encodings.has(encoding) ? `<button ${action('encoding-menu')} aria-haspopup="menu" title="文件编码 · 以其他编码重新打开">${IDE.encodings.get(encoding)}</button> · ${encoding === 'cp1252' ? 'LF' : 'CRLF'}` : '';
      $('#vmain').innerHTML = `<div class="ide-proto-stage"><div class="ide-proto-window"><div class="ide-proto-wallpaper"></div><div class="ide-proto-content">${toolbar()}${inSettings() ? settings[state.page]() : work(state.page)}<div class="ide-proto-status">${ic('branch', 's12')} main <span class="grow"></span>${state.page === 'work' && state.treeFileOpen && format ? `<button ${action('indent-menu')} aria-haspopup="menu" aria-expanded="${state.indentMenuOpen}">${indentLabel()}</button> · ` : ''}${format}</div></div></div></div>${STATUS_BLOCK(state.page)}`;
      paint();
      if (params.has('md-language') && $('[data-action="md-language"]')) {
        IDE.pickCodeLanguage($('[data-action="md-language"]'), params.get('md-language'));
      }
      if (params.has('tab-menu') && state.page === 'work') {
        const mdItems = state.markdown ? `<button class="row" role="menuitem" data-act="md-view" data-i="${state.mdSource ? 0 : 1}">切换为${state.mdSource ? '所见即所得' : '源码'}</button><button class="row" role="menuitem">格式化文档</button>` : '';
        $('.ide-proto-content').insertAdjacentHTML('beforeend', `<div class="pop fc" role="menu" style="position:absolute;right:18px;top:70px;padding:6px"><button class="row" role="menuitemcheckbox" aria-checked="${!state.mdDefault}" data-act="md-default" data-i="${state.mdDefault ? 0 : 1}">${state.mdDefault ? '' : '✓ '}默认以所见即所得模式打开 Markdown</button><button class="row" role="menuitemcheckbox" aria-checked="true">✓ 按最近使用顺序切换标签</button><button class="row" role="menuitemcheckbox" aria-checked="false">同名标签显示目录</button>${mdItems}</div>`);
      }
      if (state.zen) {
        $('.ide-proto-status').insertAdjacentHTML('afterbegin', '<button data-action="leave-zen">退出专注</button>');
        $('.ide-proto-rail')?.remove();
      }
      if (state.page === 'work' && params.has('go-debug')) {
        const mode = params.get('go-debug');
        const paused = mode === 'paused';
        const actions = paused ? ['继续', '单步', '进入', '跳出', '停止'] : mode === 'running' ? ['暂停', '停止'] : ['调试'];
        const panel = $('.bpanel');
        if (panel) panel.innerHTML = '<div class="tabs"><span class="tab">终端</span><span class="tab">问题</span><span class="tab on">输出</span></div><div class="row"><span class="chip on">Go 任务</span>' + actions.map(name => '<button class="btn sm">' + name + '</button>').join('') + '</div><div class="term">' + (paused ? '断点 · main.go:17 · main.main' : mode === 'running' ? '调试中…' : mode === 'error' ? '找不到 dlv，请安装 Delve 后重试' : '调试结束') + '</div>';
        const gutter = document.querySelector('.gut .ln:nth-child(17)');
        if (gutter) gutter.style.borderLeft = '5px solid var(--err)';
        if (paused) document.querySelector('.src .ln:nth-child(17)')?.classList.add('cur');
      }
      if (state.page === 'work' && params.has('go-task')) {
        const mode = params.get('go-task');
        const status = { running: '正在构建…', success: '构建完成 · 1.4s', failure: '构建失败 · 退出码 1', canceled: '已停止', empty: '请选择 Go 构建或测试' }[mode];
        const panel = $('.bpanel');
        if (panel) panel.innerHTML = '<div class="tabs"><span class="tab">终端</span><span class="tab">问题</span><span class="tab on">输出</span></div><div class="row"><span class="chip on">Go 任务</span><span class="grow"></span><button class="btn sm">构建</button><button class="btn sm">测试</button><button class="btn sm">停止</button></div><div class="term">' + esc(status || '') + '</div>';
      }
      if (state.page === 'work' && params.has('inline-diff')) {
        const mode = params.get('inline-diff');
        const body = mode === 'loading' ? '正在加载差异…' : mode === 'error' ? '无法加载差异，请重试' : '<div class="diff-line c-err">− self.routes.get(path)</div><div class="diff-line c-ok">+ self.routes.get(&amp;key)</div>';
        $('.src-wrap')?.insertAdjacentHTML('beforeend', '<div class="ov pop" style="top:145px;left:12px;right:24px;padding:8px"><div class="row"><b class="grow">行内差异</b><button class="btn sm">暂存此块</button><button class="btn sm">还原此块</button><button data-page="diff">查看全部</button><button data-action="hide-inline">关闭</button></div>' + body + '</div>');
      }
      if (state.page === 'work' && state.nav === 'files') {
        const title = Array.from(document.querySelectorAll('.side-body .grp-h')).find(row => row.textContent.trim() === '时间线');
        if (title) {
          title.insertAdjacentHTML('beforeend', ib('filter', state.localHistory ? 'sm on' : 'sm', '切换本地历史与 Git 历史', action('local-history')));
          if (state.localHistory) {
            const list = title.nextElementSibling;
            const hint = { empty: '暂无本地历史', loading: '正在读取本地历史…', error: '读取失败，请刷新重试' }[state.localHistory];
            list.innerHTML = hint ? '<div class="row t3">' + hint + '</div>' : '<button class="row" data-action="history-compare">15:32　保存前</button><button class="row" data-action="history-restore">14:18　替换前　恢复</button>';
            if (state.localHistory === 'restore') {
              const dialog = document.createElement('dialog');
              dialog.innerHTML = '<div class="dlg"><strong>恢复此版本？</strong><p>将本地历史放入编辑器，可撤销。</p><button class="btn" data-action="history-dismiss">取消</button> <button class="btn pri" data-action="history-dismiss">恢复到编辑器</button></div>';
              $('#vmain').append(dialog);
              dialog.showModal();
            }
          }
        }
      }
      document.querySelectorAll('.split-tabs .ws-in').forEach(pane => pane.addEventListener('pointerdown', () => {
        document.querySelectorAll('.split-tabs .ws-in').forEach(other => { other.dataset.active = String(other === pane); });
      }));
      if (state.nav === 'search' && $('.search-fields')) {
        const button = document.createElement('button');
        button.className = 'btn sm ' + (state.searchOpened ? 'on' : 'ghost');
        button.dataset.action = 'search-opened';
        button.textContent = (state.searchOpened ? '✓ ' : '') + '仅已打开的文件';
        $('.search-fields').before(button);
        if (state.searchOpened) $('.stagger.side-scroll .proj:last-of-type')?.setAttribute('title', '包含未保存的修改');
      }
      if (state.page === 'work' && state.treeFileOpen && !tree.opened && !untitled && !state.openText && !state.largeText && !state.encoding) {
        const position = document.createElement('span');
        position.className = 'it';
        position.textContent = params.has('selection') ? '行 17，列 22 · 已选 10 个字符 · 1 行' : '行 17，列 12';
        $('.ide-proto-status .grow').after(position);
        if (params.has('goto')) {
          const code = $('.src-wrap');
          code?.insertAdjacentHTML('beforeend', '<div class="ov pop row" style="top:8px;left:18%">转到 <b>17:12</b>　Enter 确认 · Esc 还原</div>');
          code?.querySelector('.src .ln:nth-child(17)')?.classList.add('cur');
        }
      }
      IDE.bindEditorScroll($('#vmain'), state.page === 'work' ? params.get('editor-scroll') : null);
      if (state.page === 'terminal-settings') syncScrollbackField();
      if (state.page === 'lsp-settings') syncScanLimit();
      if (state.page === 'problems' && params.get('wsdiag') === 'trunc') {
        $('.bpanel .tabs').insertAdjacentHTML('afterend', `<div class="row" role="status"><span class="grow">本次扫描只取前 2000 个候选文件</span><button class="btn sm ghost" data-page="lsp-settings">调整上限…</button></div>`);
      }
    }
    if (state.rightOpen && state.rightConfirm && !inSettings() && state.page !== 'brand') {
      $('#vmain').insertAdjacentHTML('beforeend', IDE.rightTermConfirm());
      const dialog = $('#right-term-confirm');
      dialog.addEventListener('cancel', () => { state.rightConfirm = false; render(); });
      dialog.showModal();
    }
    if (state.page === 'work' && ['confirm', 'confirm-tab', 'confirm-group', 'confirm-saving', 'confirm-error'].includes(state.session)) {
      const name = state.session === 'confirm-tab' ? '关闭标签' : state.session === 'confirm-group' ? '关闭编辑器组' : '切换项目';
      $('#vmain').insertAdjacentHTML('beforeend', IDE.saveBefore(name, state.session.slice(8), 'id="project-switch"'));
      const dialog = $('#project-switch');
      dialog.addEventListener('cancel', event => {
        if (state.session === 'confirm-saving') event.preventDefault();
        else { state.session = ''; render(); }
      });
      dialog.addEventListener('click', event => {
        const leave = event.target.closest('[data-leave]')?.dataset.leave;
        if (leave) {
          if (leave !== 'cancel' && name === '切换项目') Object.assign(state, { panel: false, rightOpen: true, rightWidth: 280 });
          state.session = '';
          render();
        }
      });
      dialog.showModal();
    }
    const saveMessages = {
      busy: '其他程序正在占用文件，请解除占用后重试。',
      readonly: '文件为只读，请取消只读属性后重试。',
      denied: '没有写入权限，请检查文件和所在文件夹的权限。',
    };
    if (state.page === 'work' && Object.hasOwn(saveMessages, state.saveIssue)) {
      $('.ide-proto-content').insertAdjacentHTML('beforeend', `<div class="pop" role="alert" style="position:absolute;right:12px;top:44px;width:300px;padding:10px 12px">
        <div class="f ai g2">${ic('alert', 's12')}<strong class="grow">保存失败 · router.rs</strong>${ib('x', 'sm', '关闭', action('save-issue-close'))}</div>
        <p class="t3 fs-cap">${saveMessages[state.saveIssue]}</p><button class="btn pri sm" ${action('save-issue-retry')}>重试</button></div>`);
    }
    if (state.page === 'work' && state.session === 'save-error') {
      $('.ide-proto-content').insertAdjacentHTML('beforeend', `<div class="pop" role="status" style="position:absolute;right:12px;bottom:35px;padding:10px"><strong>项目会话未保存</strong><p class="t3">请检查应用数据目录是否可写。</p><button class="btn" ${action('session-dismiss')}>重试保存</button></div>`);
    }
    if (state.page === 'work' && state.untitledExit) {
      $('#vmain').insertAdjacentHTML('beforeend', IDE.untitledExit(state.untitledExit === 'exit-error'));
      const dialog = $('#untitled-exit');
      dialog.addEventListener('cancel', () => { state.untitledExit = ''; render(); });
      dialog.showModal();
    }
    if (state.page === 'shortcuts' && state.shortcutSaveError) {
      $('.ide-proto-content').insertAdjacentHTML('beforeend', `<div class="pop" role="status" style="position:absolute;right:12px;bottom:35px;padding:10px"><strong>快捷键未保存</strong><p class="t3">请检查设置目录权限后重试。</p><button class="btn" ${action('shortcut-retry')}>重试保存</button></div>`);
    }
    if (inSettings() && state.settingSaveError) {
      $('.ide-proto-content').insertAdjacentHTML('beforeend', `<div class="pop" role="status" style="position:absolute;right:12px;bottom:35px;padding:10px"><strong>偏好设置未保存</strong><p class="t3">请检查设置目录权限后重试。</p><button class="btn" ${action('settings-retry')}>重试保存</button></div>`);
    } else if (state.page === 'general' && ['invalid', 'save-error'].includes(state.backupIssue)) {
      const invalid = state.backupIssue === 'invalid';
      $('.ide-proto-content').insertAdjacentHTML('beforeend', `<div class="pop" role="status" style="position:absolute;right:12px;bottom:35px;padding:10px"><strong>${invalid ? '无法导入设置' : '导入设置未保存'}</strong><p class="t3">${invalid ? '不是有效的设置备份（需要 JSON 对象）' : '请检查设置目录权限后重试。'}</p><button class="btn" ${action('backup-retry')}>${invalid ? '重新选择…' : '重试保存'}</button></div>`);
    }
    if (state.page === 'editor-settings' && (formatSaveError || indentSaveError)) {
      $('.ide-proto-content').insertAdjacentHTML('beforeend', `<div class="pop" role="status" style="position:absolute;right:12px;bottom:35px;padding:10px"><strong>${indentSaveError ? '缩进' : '格式化'}设置未保存</strong><p class="t3">请检查设置目录权限后重试。</p><button class="btn" ${action('format-retry')}>重试保存</button></div>`);
    }
    if (state.page === 'work' && ['overwrite', 'recreate'].includes(state.external)) {
      $('#vmain').insertAdjacentHTML('beforeend', IDE.externalSave(state.external));
      const dialog = $('#external-save');
      dialog.addEventListener('cancel', () => { state.external = state.external === 'recreate' ? 'deleted' : 'changed'; render(); });
      dialog.showModal();
    }
    if (state.page === 'work' && ['preview', 'unavailable'].includes(symbolRename)) {
      const preview = symbolRename === 'preview';
      const dialog = document.createElement('dialog');
      dialog.innerHTML = '<div class="dlg save-before"><strong>' + (preview ? '重命名 3 处？' : '无法重命名符号') + '</strong><p class="t2">' +
        (preview ? 'normalize → normalize_path<br>src/router.rs · 3 处<br>修改将应用到编辑器，可撤销。' : '语言服务没有提供修改。可在项目中逐项预览同名文本。') +
        '</p><form method="dialog" class="f g2"><button class="btn ghost">取消</button><button class="btn" value="accept">' + (preview ? '应用修改' : '按文本查找') + '</button></form></div>';
      $('#vmain').append(dialog);
      dialog.onclose = () => { if (!preview && dialog.returnValue === 'accept') location.hash = 'page=search'; dialog.remove(); };
      dialog.showModal();
    }
    if (state.nav === 'search' && state.replacement === 'preview') {
      $('#vmain').insertAdjacentHTML('beforeend', IDE.replacePreview(searchGroups()));
      const dialog = $('#replace-preview');
      dialog.addEventListener('cancel', () => { state.replacement = ''; render(); });
      dialog.showModal();
    }
    if (state.paletteLoad && state.page !== 'brand') showPalettePreview();
    if (state.commandNavigation && ['terminal', 'right-panel'].includes(state.page)) {
      $('.ide-proto-content').insertAdjacentHTML('beforeend', IDE.commandNavigation());
    }
    if (params.get('term') === 'sticky' && state.page === 'terminal') {
      const output = $('.term-history');
      if (output) {
        output.insertAdjacentHTML('afterbegin', '<div class="row g2" style="position:sticky;top:0;background:var(--bg-raised);z-index:2"><button class="grow ell mono" title="返回命令">$ go test ./...</button><span class="c-err">退出码 1</span><span class="t3">2.31s</span><button title="复制命令输出">复制</button></div>');
        output.scrollTop = 100;
        output.querySelector('button').onclick = () => { output.scrollTop = 0; };
      }
    }
    if (state.page === 'work' && state.indentMenuOpen) {
      $('.ide-proto-content').insertAdjacentHTML('beforeend', IDE.editorRulesMenu(state.editorRules || (state.indent === 'auto' ? 'auto' : 'global'), state.indent));
    }
    for (const input of $('#vmain').querySelectorAll('[data-search-value]')) input.value = state[input.dataset.searchValue] || '';
    if ($('#tree-filter-input')) $('#tree-filter-input').value = tree.query;
    fitRightTabs();
    if ($('#md-grid')) IDE.mdGrid($('#md-grid'), params.get('md-grid'));
    const cellDialog = $('#table-cell-detail');
    if (cellDialog) {
      cellDialog.addEventListener('close', () => { state.tableCell = null; });
      cellDialog.showModal();
    }
    const nameInput = $('#tree-name');
    if (nameInput && tree.draft) {
      nameInput.value = tree.draft.value;
      nameInput.focus({ preventScroll: true });
      nameInput.scrollIntoView({ block: 'nearest' });
    }
    const rename = $('.right-term-rename input');
    if (rename) { rename.focus(); rename.select(); }
    filterPages();
  }
  function show(page) {
    if (page !== state.page) tree.draft = null;
    state.page = pages.some(([id]) => id === page) ? page : 'work';
    if (navs.some(([id]) => id === page)) state.nav = page;
    if (isEmptyPage(page)) { state.nav = 'files'; state.panel = false; }
    if (state.page === 'right-panel') state.rightOpen = true;
    render();
  }
  function clearWallpaper() {
    loadID++;
    if (state.wallpaper && state.wallpaper !== sample) URL.revokeObjectURL(state.wallpaper);
    Object.assign(state, { wallpaper: '', path: '', error: '', loading: false });
  }
  document.addEventListener('pointerover', event => {
    const name = event.target.closest('.tree-name');
    if (name) name.title = name.scrollWidth > name.clientWidth ? name.textContent : '';
  });
  document.addEventListener('contextmenu', event => {
    const cell = event.target.closest('[data-table-cell]');
    if (cell) {
      event.preventDefault();
      $('#preview-cell-menu')?.remove();
      const menu = document.createElement('div');
      menu.id = 'preview-cell-menu';
      menu.className = 'pop tree-menu tree-context';
      menu.style.left = `${Math.min(event.clientX, innerWidth - 194)}px`;
      menu.style.top = `${Math.min(event.clientY, innerHeight - 40)}px`;
      menu.innerHTML = `<button class="mi" data-action="table-cell-open" data-coords="${cell.dataset.tableCell}">查看单元格全文</button>`;
      document.body.append(menu);
      menu.firstElementChild.focus();
      return;
    }
    const area = event.target.closest('#tree-results, [data-action="tree-root"]');
    if (!area || event.target.closest('.tree-create, input, [data-action="tree-filter-clear"]')) {
      if (treeContext) closeTreeMenu();
      return;
    }
    event.preventDefault();
    const anchor = event.target.closest('.tr[data-path]') || area;
    const bounds = anchor.getBoundingClientRect();
    openTreeContext(anchor, event.clientX || bounds.left, event.clientY || bounds.bottom);
  });
  document.addEventListener('click', event => {
    const projectChoice = event.target.closest('[data-act^="project-choice-"]');
    if (projectChoice) {
      projectChoices[Number(projectChoice.dataset.act.slice(15))] = Number(projectChoice.dataset.i);
      return render();
    }
    const chooser = event.target.closest('[data-choose-root]');
    if (chooser && treeContext) return openTreeContext(treeContext.anchor, treeContext.x, treeContext.y, chooser.dataset.chooseRoot);
    const contextPath = event.target.closest('.tree-context') ? event.target.closest('[data-root]')?.dataset.root ?? treeContext?.path : undefined;
    if (treeContext || tree.menu && !event.target.closest('[data-action="tree-more"]')) closeTreeMenu();
    const draftTab = event.target.closest('[data-untitled-tab]');
    if (draftTab) {
      untitled = untitledTabs.find(tab => tab.number === Number(draftTab.dataset.untitledTab));
      render();
      $('.untitled-text')?.focus();
      return;
    }
    const page = event.target.closest('[data-page]')?.dataset.page;
    if (page) return show(page);
    const autosave = event.target.closest('[data-act="editor-autosave"]');
    if (autosave) {
      state.autosave = Number(autosave.dataset.i);
      return render();
    }
    const section = event.target.closest('.md-guide a[href^="#md-"]');
    if (section) {
      event.preventDefault();
      section.closest('.md-guide').querySelector(section.hash)?.scrollIntoView({block: 'start'});
      return;
    }
    const mdMode = event.target.closest('[data-act="md-default"], [data-act="md-view"]');
    if (mdMode) {
      if (mdMode.dataset.act === 'md-default') state.mdDefault = Number(mdMode.dataset.i);
      else state.mdSource = mdMode.dataset.i === '1';
      return render();
    }
    const control = event.target.closest('[data-action]');
    const id = control?.dataset.action;
    $('#preview-cell-menu')?.remove();
    if (id !== 'encoding-menu') $('#encoding-menu')?.remove();
    if (state.rightMenu && id !== 'right-more') {
      state.rightMenu = false;
      $('.right-term-menu')?.remove();
      $('[data-action="right-more"]')?.setAttribute('aria-expanded', 'false');
    }
    switch (id) {
      case 'md-split': state.markdown = 'split'; break;
      case 'md-language': return IDE.pickCodeLanguage(control);
      case 'md-copy-code': {
        const card = control.closest('.md-code-card');
        const code = card.dataset.large ? IDE.longMarkdownCode : card.querySelector('code').innerText;
        navigator.clipboard?.writeText(code).then(() => { control.textContent = '已复制'; }).catch(() => { control.textContent = '可选择代码复制'; });
        return;
      }
      case 'md-edit-fragment':
        state.markdown = 'notes-edit';
        render();
        $('.md-fragment')?.focus();
        return;
      case 'md-dismiss': state.mdNoteOff = true; control.closest('.draft-note').remove(); return;
      case 'md-retry': state.markdown = 'guide'; break;
      case 'md-image-retry': state.markdown = 'mixed'; break;
      case 'md-page-prev': state.mdPart = 0; break;
      case 'md-page-next': state.mdPart = 1; break;
      case 'md-edit-code': {
        const card = control.closest('.md-code-card');
        const language = card.querySelector('strong').textContent;
        const body = card.dataset.large ? IDE.longMarkdownCode : card.querySelector('code').textContent;
        state.mdSourceExample = `~~~${language === '纯文本' ? '' : language.toLowerCase()}\n${body}\n~~~`;
        state.mdCodeEdit = true;
        state.mdSource = true; break;
      }
      case 'table-cell-open': state.tableCell = control.dataset.coords.split(':').map(Number); state.tablePart = 0; break;
      case 'table-cell-close': state.tableCell = null; break;
      case 'table-part-prev': state.tablePart = 0; break;
      case 'table-part-next': state.tablePart = 1; break;
      case 'table-copy': navigator.clipboard?.writeText(control.dataset.full).catch(() => {}); return;
      case 'completion-pick': state.completionChoice = Number(control.dataset.index); state.completion = 'accepted'; break;
      case 'completion-retry': state.completion = 'import'; break;
      case 'completion-open': closePalettePreview(); state.completion = 'import'; break;
      case 'tree-new-file': case 'tree-new-folder': beginTreeCreate(id === 'tree-new-folder', contextPath); break;
      case 'tree-more':
        tree.menu = !tree.menu;
        render();
        $(tree.menu ? '.tree-menu button:not(:disabled)' : '[data-action="tree-more"]')?.focus();
        return;
      case 'tree-filter': return toggleTreeFilter();
      case 'tree-filter-clear': tree.query = ''; render(); $('#tree-filter-input')?.focus(); return;
      case 'tree-collapse': tree.open.clear(); break;
      case 'tree-hidden': tree.showHidden = !tree.showHidden; break;
      case 'tree-nesting': tree.nesting = !tree.nesting; break;
      case 'tree-nested-toggle': tree.nestedOpen = !tree.nestedOpen; break;
      case 'tree-refresh': break;
      case 'tree-root': tree.selected = ''; tree.shut = !tree.shut; break;
      case 'tree-paged':
        untitled = null;
        tree.opened = tree.selected = contextPath;
        state.largeText = 'ready';
        return show('work');
      case 'tree-select': {
        const path = decodeURIComponent(control.dataset.path);
        tree.selected = path;
        if (tree.items.get(path)?.icon === 'folder') {
          if (tree.open.has(path)) tree.open.delete(path); else tree.open.add(path);
        } else {
          untitled = null;
          state.largeText = '';
          if (tree.opened !== path) {
            state.markdown = /\.(md|markdown|mdc)$/i.test(path) ? 'lines' : null;
            state.mdSource = !!state.mdDefault;
            state.mdSourceExample = null;
            state.mdCodeEdit = true;
          }
          tree.opened = path === 'src/router.rs' ? '' : path;
          if (!tree.opened) state.treeFileOpen = true;
          else if (isEmptyPage(state.page)) state.treeFileOpen = false;
          return show('work');
        }
        break;
      }
      case 'tree-created-close': state.largeText = ''; state.encoding = ''; state.markdown = null; tree.opened = ''; tree.selected = null; if (!state.treeFileOpen) return show('empty'); break;
      case 'tree-file-open': state.treeFileOpen = true; tree.selected = 'src/router.rs'; tree.opened = ''; untitled = null; break;
      case 'tree-file-close':
        if (splitExample && control.closest('[data-pane]')) {
          splitFiles.splice(Number(control.closest('[data-pane]').dataset.pane), 1);
          if (!splitFiles.length) return show('empty');
          break;
        }
        state.treeFileOpen = false; tree.selected = ''; break;
      case 'untitled-back': if (!untitled && !tree.opened) return; untitled = null; tree.opened = ''; tree.selected = null; break;
      case 'untitled-retry': untitled.mode = 'edited'; break;
      case 'untitled-exit-cancel': state.untitledExit = ''; break;
      case 'untitled-exit-retry': state.untitledExit = 'exit-saving'; break;
      case 'toggle-restore': state.restore = !state.restore; break;
      case 'backup-retry': state.backupIssue = ''; break;
      case 'settings-retry': state.settingSaveError = false; break;
      case 'shortcut-record': state.shortcutRecording = control.dataset.shortcut; state.shortcutConflict = false; break;
      case 'shortcut-cancel': state.shortcutRecording = ''; state.shortcutConflict = false; break;
      case 'shortcut-retry': state.shortcutSaveError = false; break;
      case 'session-dismiss': state.session = ''; break;
      case 'save-issue-retry': case 'save-issue-close': state.saveIssue = ''; break;
      case 'file-open-cancel': state.openText = ''; return show('empty');
      case 'file-open-retry': state.openText = 'loading'; setTimeout(() => { if (state.openText === 'loading') { state.openText = ''; render(); } }, 450); break;
      case 'external-reload': case 'external-keep': case 'external-saved': state.external = ''; break;
      case 'external-cancel': state.external = state.external === 'recreate' ? 'deleted' : 'changed'; break;
      case 'external-close': state.external = ''; state.session = 'confirm-tab'; break;
      case 'external-diff': state.external = 'diff'; break;
      case 'search-hit': editorPreview.searchHit = true; break;
      case 'search-opened': state.searchOpened = !state.searchOpened; break;
      case 'local-history': state.localHistory = state.localHistory ? '' : 'list'; break;
      case 'history-compare': return show('diff');
      case 'hide-inline': control.closest('.ov').remove(); return;
      case 'leave-zen': state.zen = false; state.side = state.panel = true; break;
      case 'history-restore': state.localHistory = 'restore'; break;
      case 'history-dismiss': state.localHistory = 'list'; break;
      case 'replace-ignore': {
        if (state.replacement === 'writing') return;
        const line = Number(control.dataset.line);
        if (ignoredHits.has(line)) ignoredHits.delete(line); else ignoredHits.add(line);
        break;
      }
      case 'replace-start': {
        state.replacement = 'writing';
        const groups = searchGroups(), skipped = groups.find(group => group.path.startsWith('tests/'))?.selected.length || 0;
        const written = groups.find(group => group.path.startsWith('src/'))?.selected || [];
        replaceTimer = setTimeout(() => {
          for (const [line] of written) writtenHits.add(line);
          replaceReport = [`已替换 ${written.length} 处${ignoredHits.size ? ` · 已忽略 ${ignoredHits.size} 处` : ''}${skipped ? ` · 跳过 1 个文件（${skipped} 处）` : ''}`];
          if (skipped) replaceReport.push('tests/router_test.rs：有未保存的修改');
          state.replacement = 'report'; render();
        }, 600);
        break;
      }
      case 'replace-cancel':
        if (state.replacement === 'writing') {
          clearTimeout(replaceTimer);
          replaceReport = [`已替换 0 处${ignoredHits.size ? ` · 已忽略 ${ignoredHits.size} 处` : ''} · 已停止，剩余 ${searchGroups().filter(group => group.selected.length).length} 个文件`];
        }
        state.replacement = ''; break;
      case 'replace-dismiss': replaceReport = null; state.replacement = ''; break;
      case 'replace-preview': state.replacement = 'preview'; break;
      case 'diff-refresh':
        if (state.diffOperation !== 'save-stale') state.diffOperation = '';
        break;
      case 'palette-open':
        state.paletteLoad = 'all';
        state.paletteQuery = '';
        return showPalettePreview();
      case 'palette-close': return closePalettePreview();
      case 'search-details': state.searchDetails = !state.searchDetails; break;
      case 'search-ignored': state.searchIgnored = !state.searchIgnored; break;
      case 'palette-ignored': state.paletteIgnored = !state.paletteIgnored; break;
      case 'large-read': state.largeText = 'ready'; break;
      case 'encoding-menu':
        if ($('#encoding-menu')) return $('#encoding-menu').remove();
        $('.ide-proto-content').insertAdjacentHTML('beforeend', IDE.encodingMenu(state.encoding));
        $('#encoding-menu button').focus();
        return;
      case 'encoding-auto': if (IDE.encodings.has(initialEncoding)) state.encoding = initialEncoding; break;
      case 'encoding-open':
        if (initialEncoding !== 'invalid' || control.dataset.encoding === 'cp1252') state.encoding = control.dataset.encoding;
        break;
      case 'terminal-command': state.commandNavigation = false; break;
      case 'read-editor-rules': state.editorRules = 'project'; break;
      case 'indent-menu': state.indentMenuOpen = !state.indentMenuOpen; break;
      case 'set-indent':
        state.indent = control.dataset.indent;
        state.indentMenuOpen = false;
        if (state.editorRules !== 'project') state.editorRules = state.indent === 'auto' ? 'auto' : 'global';
        break;
      case 'draft-compare': state.session = 'draft-compare'; break;
      case 'format-save': formatSave = !formatSave; break;
      case 'format-retry': formatSaveError = indentSaveError = false; break;
      case 'scan-apply': if (validScanLimit()) { scanLimit = Number(scanDraft); scanDraft = String(scanLimit); } break;
      case 'scan-reset': scanLimit = 2000; scanDraft = String(scanLimit); break;
      case 'scan-ignored': state.scanIgnored = !state.scanIgnored; break;
      case 'scrollback-apply': if (validScrollback()) { scrollback = Number(scrollbackDraft); scrollbackDraft = String(scrollback); } break;
      case 'scrollback-reset': scrollback = 10000; scrollbackDraft = String(scrollback); break;
      case 'scrollback-retry': scrollbackSaveError = false; break;
      case 'format-all': case 'format-none':
        if (!formatSave) return;
        formatSelected.clear();
        if (id === 'format-all') formatTypes.forEach(type => formatSelected.add(type));
        break;
      case 'toggle-file-preview':
        state.filePreview = !state.filePreview;
        control.classList.toggle('on', state.filePreview);
        control.setAttribute('aria-checked', state.filePreview);
        return;
      case 'choose': $('#wallpaper-file').click(); return;
      case 'sample': clearWallpaper(); state.wallpaper = state.path = sample; break;
      case 'clear': clearWallpaper(); break;
      case 'reset': clearWallpaper(); Object.assign(state, { blur: 0, opacity: 100, frost: false }); break;
      case 'reopen': state.frostAtLaunch = state.frost; break;
      case 'retry-save': state.saveError = false; break;
      case 'side': state.side = !state.side; break;
      case 'panel': state.panel = !state.panel; break;
      case 'right-panel':
        if (inSettings()) {
          state.rightOpen = true;
          return show('work');
        }
        state.rightOpen = !state.rightOpen;
        if (!state.rightOpen) state.rightRename = false;
        break;
      case 'right-files':
        if (state.paletteLoad) closePalettePreview();
        state.rightOpen = state.rightFiles = true;
        state.rightRename = false;
        if (inSettings()) return show('work');
        break;
      case 'right-open-term':
        state.rightOpen = true;
        state.rightFiles = false;
        if (!rightCurrent()) newRightTerm();
        if (inSettings()) return show('work');
        break;
      case 'right-new-term': state.rightRename = false; newRightTerm(); break;
      case 'right-hide': state.rightOpen = state.rightRename = false; break;
      case 'right-select': state.rightRename = false; state.rightActive = Number(control.dataset.index); break;
      case 'right-more': state.rightMenu = !state.rightMenu; break;
      case 'right-rename': state.rightRename = true; break;
      case 'right-folder': state.rightEmpty = 'empty'; if (state.page === 'welcome') return show('empty'); break;
      case 'right-retry': case 'right-find-close': rightCurrent().mode = 'grid'; break;
      case 'right-cancel': case 'right-preview-exit': state.rightRename = false; closeRightTerm(); break;
      case 'right-end':
        state.rightRename = false;
        if (rightCurrent()?.busy) state.rightConfirm = true;
        else closeRightTerm();
        break;
      case 'right-end-cancel': state.rightConfirm = false; break;
      case 'right-end-confirm': state.rightConfirm = false; closeRightTerm(); break;
      case 'welcome-terminal': state.panel = true; break;
      case 'welcome-files': case 'welcome-search': case 'welcome-scm':
        state.nav = id.slice('welcome-'.length);
        state.side = true;
        break;
      case 'files': case 'search': case 'scm':
        state.nav = id;
        if (id !== 'files') state.side = true;
        if (isEmptyPage(state.page)) break;
        return show(id === 'files' ? 'work' : id);
      case 'appearance': case 'work': case 'empty': return show(id);
      default: return;
    }
    render();
    if (['search-details', 'search-ignored', 'palette-ignored'].includes(id)) $(`[data-action="${id}"]`)?.focus();
  });
  document.addEventListener('dblclick', event => {
    const blank = event.target.closest('.etab-blank, .ws-double-new');
    if (event.button === 0 && blank && !event.target.closest('button') && (isEmptyPage(state.page) || ['work', 'search'].includes(state.page))) {
      newUntitled();
      render();
      $('.untitled-text')?.focus();
      return;
    }
    const handle = event.target.closest('.right-sash');
    if (handle) {
      handle.closest('.ide-proto-editor-row').style.setProperty('--right-width', `${state.rightWidth = 360}px`);
      fitRightTabs();
    }
  });
  document.addEventListener('submit', event => {
    if (event.target.matches('.tree-create')) { event.preventDefault(); return submitTreeCreate(); }
    if (!event.target.matches('.right-term-rename')) return;
    event.preventDefault();
    rightCurrent().label = event.target.elements.title.value.trim();
    state.rightRename = false;
    render();
  });
  document.addEventListener('focusout', event => {
    if (event.target.matches('.md-fragment')) {
      state.markdown = 'notes';
      render();
    }
  });
  document.addEventListener('keydown', event => {
    if (event.key === 'Escape' && event.target.matches('.md-fragment')) {
      event.target.blur();
      return;
    }
    if (event.isComposing) return;
    if (event.target.id === 'scan-limit') {
      if (event.key === 'Enter') { event.preventDefault(); $('[data-action="scan-apply"]').click(); }
      if (event.key === 'Escape') { scanDraft = String(scanLimit); syncScanLimit(); }
      return;
    }
    if (event.target.id === 'scrollback-input') {
      if (event.key === 'Enter') { event.preventDefault(); $('[data-action="scrollback-apply"]').click(); }
      if (event.key === 'Escape') { scrollbackDraft = String(scrollback); syncScrollbackField(); }
      return;
    }
    if (state.page === 'work' && state.completion && !state.paletteLoad && !event.target.closest('input, textarea, select')) {
      if (state.completion === 'import' && ['ArrowDown', 'ArrowUp'].includes(event.key)) state.completionChoice = 1 - state.completionChoice;
      else if (state.completion === 'import' && ['Enter', 'Tab'].includes(event.key)) state.completion = 'accepted';
      else if (event.key === 'Escape') state.completion = 'closed';
      else if (event.ctrlKey && event.code === 'Space') state.completion = 'import';
      else if (state.completion === 'accepted' && (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'z') state.completion = 'closed';
      else return;
      event.preventDefault(); render(); return;
    }
    if (treeContext?.kind && ['Escape', 'ArrowLeft'].includes(event.key)) {
      event.preventDefault();
      const { anchor, x, y, kind } = treeContext;
      openTreeContext(anchor, x, y);
      $(`[data-choose-root="${kind}"]`)?.focus();
      return;
    }
    if (event.key === 'ArrowRight' && event.target.matches('[data-choose-root]')) { event.preventDefault(); event.target.click(); return; }
    if ((treeContext || tree.menu) && event.key === 'Escape') { const anchor = treeContext?.anchor || $('[data-action="tree-more"]'); closeTreeMenu(); anchor?.focus(); return; }
    if (event.key === 'Escape' && $('#preview-cell-menu')) { $('#preview-cell-menu').remove(); return; }
    if (event.key === 'Escape' && $('#encoding-menu')) { $('#encoding-menu').remove(); $('[data-action="encoding-menu"]')?.focus(); return; }
    if (event.target.closest('.tree-menu') && ['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) {
      event.preventDefault();
      const items = [...$('.tree-menu').querySelectorAll('button:not(:disabled)')];
      const next = event.key === 'Home' ? 0 : event.key === 'End' ? items.length - 1 : (items.indexOf(event.target) + (event.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length;
      items[next]?.focus();
      return;
    }
    if (event.target.id !== 'tree-name' && event.target.closest('.tree-h, #tree-results, .tree-filter') && !event.shiftKey && !event.altKey && (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'f') {
      event.preventDefault();
      return toggleTreeFilter();
    }
    if (event.target.id === 'tree-filter-input' && event.key === 'Escape') { event.preventDefault(); return toggleTreeFilter(); }
    if (event.target.id === 'tree-filter-input' && tree.query.trim() && !event.isComposing && !event.shiftKey && !event.altKey && !event.ctrlKey && !event.metaKey && ['ArrowDown', 'ArrowUp'].includes(event.key)) {
      event.preventDefault();
      const files = [...document.querySelectorAll('#tree-results .tr[data-path]:not(.dir)')];
      if (!files.length) return;
      const current = files.findIndex(row => row.classList.contains('on'));
      const next = event.key === 'ArrowDown' ? (current + 1) % files.length : (Math.max(current, 0) + files.length - 1) % files.length;
      tree.selected = decodeURIComponent(files[next].dataset.path);
      $('#tree-results .tr.on')?.classList.remove('on');
      files[next].classList.add('on');
      files[next].scrollIntoView({ block: 'nearest' });
      return;
    }
    if (event.target.id === 'tree-name' && event.key === 'Escape' && !event.isComposing) {
      const folder = tree.draft.folder;
      tree.draft = null;
      render();
      $(`[data-action="tree-new-${folder ? 'folder' : 'file'}"]`)?.focus();
      return;
    }
    if (event.key !== 'Escape' || !state.rightMenu && !state.rightRename) return;
    state.rightMenu = state.rightRename = false;
    render();
  });
  window.addEventListener('resize', fitRightTabs);
  document.addEventListener('pointerdown', event => {
    if (tree.draft && !tree.draft.pending && !event.target.closest('.tree-create')) {
      tree.draft = null;
      $('.tree-create')?.remove();
    }
    const handle = event.target.closest('.right-sash');
    if (!handle || event.button !== 0) return;
    const layout = handle.closest('.ide-proto-editor-row');
    const available = layout.clientWidth;
    const limit = available < 540 ? available : available - 300;
    const startWidth = handle.parentElement.getBoundingClientRect().width;
    const startX = event.clientX;
    handle.setPointerCapture(event.pointerId);
    handle.classList.add('dragging');
    handle.onpointermove = move => {
      state.rightWidth = Math.max(Math.min(240, limit), Math.min(limit, startWidth + startX - move.clientX));
      layout.style.setProperty('--right-width', `${state.rightWidth}px`);
      fitRightTabs();
    };
    handle.onlostpointercapture = () => { handle.onpointermove = null; handle.classList.remove('dragging'); };
  });
  document.addEventListener('input', event => {
    if (state.markdown === 'markers' && event.target.closest('.md-guide')) {
      $('[data-action="md-dismiss"]')?.click();
      return;
    }
    if (event.target.id === 'scan-limit') { scanDraft = event.target.value; syncScanLimit(); return; }
    if (event.target.id === 'scrollback-input') { scrollbackDraft = event.target.value; syncScrollbackField(); return; }
    if (event.target.id === 'tree-filter-input') {
      tree.query = event.target.value;
      const { count, rows } = IDE.treeResults(tree, treeSelection(state.page), state.page === 'work' && treeClosePreview, activeTreeDir(state.page));
      $('#tree-results').innerHTML = rows;
      $('#tree-filter-count').textContent = tree.query.trim() ? `${count} 项` : '';
      $('.tree-filter [data-action="tree-filter-clear"]').hidden = !tree.query.trim();
      return;
    }
    if (event.target.id === 'tree-name' && tree.draft) {
      tree.draft.value = event.target.value;
      if (tree.draft.error) {
        tree.draft.error = '';
        event.target.removeAttribute('aria-invalid');
        event.target.removeAttribute('aria-describedby');
        $('#tree-error')?.remove();
      }
      return;
    }
    if (untitled && event.target.matches('.untitled-text')) {
      untitled.text = event.target.value;
      $(`[data-untitled-tab="${untitled.number}"] .x`).innerHTML = untitled.text ? '<span class="mod" title="未保存修改"></span>' : ic('x', 's12');
      return;
    }
    const searchValue = event.target.dataset.searchValue;
    if (searchValue) {
      const previousError = searchRangeError();
      state[searchValue] = event.target.value;
      if (!event.isComposing && previousError !== searchRangeError()) {
        const offset = event.target.selectionStart;
        render();
        const field = $(`[data-search-value="${searchValue}"]`);
        field?.focus();
        field?.setSelectionRange(offset, offset);
      }
      if (searchValue === 'paletteQuery' && $('#palette-file-rows')) $('#palette-file-rows').innerHTML = paletteFileRows(state.paletteQuery);
      return;
    }
    const key = event.target.dataset.pref;
    if (!key) return;
    state[key] = key === 'frost' ? event.target.checked : Number(event.target.value);
    if (key === 'frost') return render();
    paint();
    if (key !== 'frost') event.target.nextElementSibling.value = `${state[key]}${key === 'blur' ? ' px' : '%'}`;
    $('[data-action="reset"]').disabled = !changed();
  });
  document.addEventListener('change', event => {
    if (formatSave && event.target.matches('[data-format-type]')) {
      const type = event.target.dataset.formatType;
      if (event.target.checked) formatSelected.add(type); else formatSelected.delete(type);
      return render();
    }
    const pick = event.target.dataset.pick;
    if (pick) { state[pick] = event.target.value; render(); return; }
    const file = event.target.id === 'wallpaper-file' && event.target.files[0];
    if (!file) return;
    clearWallpaper();
    state.path = file.name;
    if (file.size > 192 * 1024 * 1024) {
      state.error = 'file-limit';
      render();
      return;
    }
    const id = loadID;
    const url = URL.createObjectURL(file);
    const image = new Image();
    state.loading = true;
    render();
    image.onload = () => {
      if (loadID !== id) { URL.revokeObjectURL(url); return; }
      if (Math.max(image.naturalWidth, image.naturalHeight) > 32768 || image.naturalWidth * image.naturalHeight > 64000000) {
        state.error = 'pixel-limit';
        URL.revokeObjectURL(url);
      } else {
        state.wallpaper = url;
      }
      state.loading = false;
      render();
    };
    image.onerror = () => { URL.revokeObjectURL(url); if (loadID === id) { state.error = 'error'; state.loading = false; render(); } };
    image.src = url;
  });
  const filter = document.createElement('input');
  const renameExample = params.get('rename-syntax');
  if (state.page === 'work' && ['before', 'after'].includes(renameExample)) {
    const name = renameExample === 'before' ? '1' : 'main.go';
    tree.items.set(name, { icon: renameExample === 'before' ? 'fileText' : 'code', created: true, renameExample: true });
    tree.selected = tree.opened = name;
  }
  filter.placeholder = '搜索页面';
  function filterPages() { for (const row of $('#vlist').querySelectorAll('button')) row.hidden = !row.textContent.includes(filter.value.trim()); }
  filter.addEventListener('input', filterPages);
  $('#vsearch').append(filter);
  show(state.page);
  if (tree.draft && createPreview === 'pending') submitTreeCreate(3000);
  const contextExample = { folder: '.tr[data-path="src"]', file: '.tr[data-path="src%2Fmain.rs"]', root: '[data-action="tree-root"]', workspace: '[data-action="tree-root"]' }[params.get('tree-context')];
  if (contextExample && $(contextExample)) {
    const anchor = $(contextExample), bounds = anchor.getBoundingClientRect();
    openTreeContext(anchor, bounds.left + 18, bounds.bottom);
  }
})();

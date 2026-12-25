(function () {
'use strict';

var ICONS = {
  grid: '<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>',
  film: '<rect x="2.5" y="4" width="19" height="16" rx="2.5"/><path d="M7 4v16M17 4v16M2.5 9h4.5M2.5 15h4.5M17 9h4.5M17 15h4.5"/>',
  folder: '<path d="M3 6.5A2.5 2.5 0 0 1 5.5 4h3.2l2 2.2h7.8A2.5 2.5 0 0 1 21 8.7v8.8A2.5 2.5 0 0 1 18.5 20h-13A2.5 2.5 0 0 1 3 17.5z"/>',
  wand: '<path d="M15 4V2M15 10V8M11 6H9M21 6h-2M18.4 3.4l-1.4 1.4M18.4 8.6l-1.4-1.4M12.9 5.1 3 15l3 3L15.9 8.1z"/>',
  gear: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.9-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.9.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.9 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.9l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.9.3h.1a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.9-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.9v.1a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>',
  refresh: '<path d="M21 12a9 9 0 1 1-2.6-6.4L21 8M21 3v5h-5"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  trash: '<path d="M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6M10 11v6M14 11v6"/>',
  link: '<path d="M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.7 1.7"/><path d="M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.7-1.7"/>',
  video: '<rect x="2.5" y="5" width="14" height="14" rx="2.5"/><path d="m16.5 10 5-3v10l-5-3z"/>',
  file: '<path d="M14 2.5H7A2.5 2.5 0 0 0 4.5 5v14A2.5 2.5 0 0 0 7 21.5h10a2.5 2.5 0 0 0 2.5-2.5V8z"/><path d="M14 2.5V8h5.5"/>',
  logout: '<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9"/>',
  x: '<path d="M18 6 6 18M6 6l12 12"/>',
  key: '<circle cx="7.5" cy="15.5" r="4.5"/><path d="m10.7 12.3 8.8-8.8M16 7l3 3M13 10l2 2"/>',
  shield: '<path d="M12 2.5 4 6v6c0 5 3.4 8.3 8 9.5 4.6-1.2 8-4.5 8-9.5V6z"/><path d="m9 12 2 2 4-4"/>',
  edit: '<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"/>',
  chevron: '<path d="m9 6 6 6-6 6"/>',
  down: '<path d="M12 3v12M7 11l5 5 5-5M4 20h16"/>',
  pin: '<path d="M9.5 3h5l-1 6 2.5 2.5h-8L10.5 9z"/><path d="M12 11.5V21"/>',
  grip: '<circle cx="9" cy="6" r="1.3" fill="currentColor" stroke="none"/><circle cx="15" cy="6" r="1.3" fill="currentColor" stroke="none"/><circle cx="9" cy="12" r="1.3" fill="currentColor" stroke="none"/><circle cx="15" cy="12" r="1.3" fill="currentColor" stroke="none"/><circle cx="9" cy="18" r="1.3" fill="currentColor" stroke="none"/><circle cx="15" cy="18" r="1.3" fill="currentColor" stroke="none"/>',
  list: '<path d="M8 6h13M8 12h13M8 18h13M3.5 6h.01M3.5 12h.01M3.5 18h.01"/>',
  scrape: '<path d="m12 3 2.1 5.1 5.4 1.4-4 3.5 1.2 5.2L12 15.7l-4.7 2.5L8.5 13l-4-3.5 5.4-1.4z"/>'
};
function icon(name) {
  return '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">' + (ICONS[name] || '') + '</svg>';
}
// logoSvg 品牌 Logo：蓝紫渐变圆角方块 + 白色 Q 环，环内嵌播放三角，斜尾即 Q 的尾巴。
var logoSeq = 0;
function logoSvg() {
  var id = 'lg' + (++logoSeq);
  return '<svg viewBox="0 0 64 64" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">' +
    '<defs>' +
    '<linearGradient id="' + id + 'b" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#3b82f6"/><stop offset=".55" stop-color="#4f46e5"/><stop offset="1" stop-color="#7c3aed"/></linearGradient>' +
    '<radialGradient id="' + id + 'h" cx=".22" cy=".12" r=".9"><stop offset="0" stop-color="#fff" stop-opacity=".38"/><stop offset=".6" stop-color="#fff" stop-opacity="0"/></radialGradient>' +
    '<linearGradient id="' + id + 'f" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#fff"/><stop offset="1" stop-color="#dbe4ff"/></linearGradient>' +
    '</defs>' +
    '<rect width="64" height="64" rx="18" fill="url(#' + id + 'b)"/>' +
    '<rect width="64" height="64" rx="18" fill="url(#' + id + 'h)"/>' +
    '<rect x=".8" y=".8" width="62.4" height="62.4" rx="17.2" fill="none" stroke="#fff" stroke-opacity=".24" stroke-width="1.6"/>' +
    '<circle cx="29.5" cy="29.5" r="15.2" fill="none" stroke="url(#' + id + 'f)" stroke-width="7.2"/>' +
    '<path d="M27.2 23.9 36.9 29.5 27.2 35.1Z" fill="url(#' + id + 'f)" stroke="url(#' + id + 'f)" stroke-width="2.2" stroke-linejoin="round"/>' +
    '<path d="m40.6 40.6 9.2 9.2" fill="none" stroke="url(#' + id + 'f)" stroke-width="7.2" stroke-linecap="round"/>' +
    '</svg>';
}
function $(id) { return document.getElementById(id); }
function esc(s) {
  return String(s == null ? '' : s).replace(/[&<>"']/g, function (ch) {
    if (ch === '&') return '&amp;';
    if (ch === '<') return '&lt;';
    if (ch === '>') return '&gt;';
    if (ch === '"') return '&quot;';
    return '&#39;';
  });
}
function pad(n) { return n < 10 ? '0' + n : '' + n; }
function fmtTime(ms) {
  if (!ms) return '—';
  var d = new Date(ms);
  var s = pad(d.getMonth() + 1) + '-' + pad(d.getDate()) + ' ' + pad(d.getHours()) + ':' + pad(d.getMinutes());
  if (d.getFullYear() !== (new Date()).getFullYear()) s = d.getFullYear() + '-' + s;
  return s;
}
function fmtSize(bytes) {
  if (!bytes && bytes !== 0) return '';
  if (bytes < 1024) return bytes + ' B';
  var units = ['KB', 'MB', 'GB', 'TB'];
  var v = bytes / 1024, i = 0;
  while (v >= 1024 && i < units.length - 1) { v = v / 1024; i++; }
  return v.toFixed(v >= 100 ? 0 : 1) + ' ' + units[i];
}

function api(method, path, body) {
  var opt = { method: method, headers: { 'X-Requested-With': 'quarkstrm' } };
  if (body !== undefined && body !== null) {
    opt.headers['Content-Type'] = 'application/json';
    opt.body = JSON.stringify(body);
  }
  return fetch(path, opt).then(function (r) {
    return r.text().then(function (txt) {
      var data = {};
      try { data = txt ? JSON.parse(txt) : {}; } catch (e) { data = { error: txt || ('HTTP ' + r.status) }; }
      if (!r.ok) {
        var err = new Error(data.error || ('请求失败（' + r.status + '）'));
        err.status = r.status;
        throw err;
      }
      return data;
    });
  });
}

function toast(msg, type) {
  var root = $('toast-root');
  var d = document.createElement('div');
  d.className = 'toast ' + (type || '');
  d.textContent = msg;
  root.appendChild(d);
  setTimeout(function () {
    d.style.opacity = '0';
    d.style.transition = 'opacity .3s';
    setTimeout(function () { if (d.parentNode) d.parentNode.removeChild(d); }, 320);
  }, 3800);
}

// copyText 复制文本到剪贴板：局域网 http 不是安全上下文，navigator.clipboard 不可用，
// 因此优先用 textarea + execCommand('copy') 兜底，成功后只弹一个「已复制」气泡。
function copyText(text) {
  function legacyCopy() {
    var ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.style.cssText = 'position:fixed;left:-9999px;top:0;opacity:0';
    document.body.appendChild(ta);
    try {
      ta.focus();
      ta.select();
      ta.setSelectionRange(0, text.length);
      var ok = document.execCommand('copy');
      document.body.removeChild(ta);
      if (ok) { toast('已复制', 'ok'); return true; }
      return false;
    } catch (e) {
      if (ta.parentNode) ta.parentNode.removeChild(ta);
      return false;
    }
  }
  function fallback() {
    if (legacyCopy()) return;
    window.prompt('自动复制失败，请手动复制：', text);
  }
  if (navigator.clipboard && window.isSecureContext) {
    navigator.clipboard.writeText(text).then(function () { toast('已复制', 'ok'); }, fallback);
  } else {
    fallback();
  }
}

// ---------------- 状态 ----------------
function defaultRename() {
  return { seq: 0, fid: '', folder_name: '', folder_path: '', series: '', season: '', plan: null, warning: '', loading: false, error: '', checked: {}, edits: {}, applied: null, applying: false, history: [] };
}
// 网盘目录排序偏好按目录 fid 存 localStorage，刷新/重开页面后保持。
function loadFileSorts() {
  try {
    var raw = localStorage.getItem('qs.files.sorts');
    if (raw) {
      var obj = JSON.parse(raw);
      if (obj && typeof obj === 'object' && !Array.isArray(obj)) return obj;
    }
  } catch (e) {}
  return {};
}
function saveFileSorts() {
  try { localStorage.setItem('qs.files.sorts', JSON.stringify((state.files && state.files.sorts) || {})); } catch (e) {}
}
function defaultFiles() {
  return { loaded: false, loading: false, error: '', entries: [], selected: {}, renameOpen: false, sorts: loadFileSorts(), level2: false, batchBusy: '', batchDone: 0, batchTotal: 0, stack: [{ fid: '0', name: '夸克网盘' }] };
}
var state = {
  status: null,
  config: null,
  view: 'overview',
  files: defaultFiles(),
  ctxMenu: null,
  picker: { open: false, loading: false, error: '', entries: [], trail: [{ fid: '0', name: '夸克网盘' }] },
  rename: defaultRename(),
  scrape: { loaded: false, loading: false, running: false, enabled: false, keySet: false, proxy: '', items: [], error: '', timer: null, sort: { key: 'updated_at', dir: 'desc' }, expanded: {} },
  settings: { base: '', strmDir: '', play_mode: 'proxy', interval: '30', cookieDraft: '', scrapeEnabled: false, scrapeProxy: '', jellyfinUrl: '', jellyfinKeyDraft: '', jellyfinNotify: false },
  confirm: null,
  editLib: null,
  qr: null
};
var qrTimer = null;

// ---------------- 启动（无密码，局域网自用） ----------------
function boot() {
  api('GET', '/api/status').then(function (st) {
    state.status = st;
    enterApp();
  }).catch(function (err) {
    $('app').innerHTML = '<div class="auth-wrap"><div class="auth-card"><div class="auth-logo">' + logoSvg() + '</div><h1>无法连接服务</h1><p class="sub">' + esc(err.message) + '</p></div></div>';
  });
}

function enterApp() {
  api('GET', '/api/config').then(function (cfg) {
    state.config = cfg;
    syncSettingsFromConfig();
    if (!location.hash || location.hash === '#/' || location.hash === '#') location.hash = '#/overview';
    applyRoute();
    if (!state.files.loaded && state.view === 'files') loadFiles(state.files.stack[state.files.stack.length - 1].fid);
    if (state.view === 'scrape' && !state.scrape.loaded) loadScrape();
    renderApp();
    if (cfg.cookie_set && (!cfg.account || !cfg.account.checked_at || Date.now() - cfg.account.checked_at > 10 * 60 * 1000)) {
      checkAccount(true);
    }
  }).catch(function (err) {
    $('app').innerHTML = '<div class="auth-wrap"><div class="auth-card"><div class="auth-logo">' + logoSvg() + '</div><h1>无法读取配置</h1><p class="sub">' + esc(err.message) + '</p></div></div>';
  });
}

function reloadConfig(render) {
  return api('GET', '/api/config').then(function (cfg) {
    state.config = cfg;
    if (render !== false) renderApp();
    return cfg;
  }).catch(function () {});
}

function syncSettingsFromConfig() {
  var c = state.config || {};
  state.settings.base = c.public_base_url || '';
  state.settings.strmDir = c.strm_dir || '';
  state.settings.play_mode = c.play_mode || 'proxy';
  state.settings.interval = String(c.scan_interval_min == null ? 30 : c.scan_interval_min);
  state.settings.scrapeEnabled = c.scrape_enabled === true;
  state.settings.scrapeProxy = c.scrape_proxy || '';
  state.settings.jellyfinUrl = c.jellyfin_url || '';
  state.settings.jellyfinNotify = c.jellyfin_notify === true;
}

function checkAccount(silent) {
  return api('GET', '/api/account').then(function (res) {
    if (!res.ok) {
      if (!silent) toast(res.error || '夸克账号检查失败', 'err');
    } else if (!silent) {
      toast('夸克账号正常：' + (res.account && res.account.nickname ? res.account.nickname : '已登录'), 'ok');
    }
    return reloadConfig();
  }).catch(function (err) {
    if (!silent) toast(err.message, 'err');
  });
}

// ---------------- 路由 & 外壳 ----------------
var VIEWS = ['overview', 'libraries', 'files', 'scrape', 'settings'];
function applyRoute() {
  var h = (location.hash || '').replace('#/', '');
  if (h === 'rename') h = 'files';
  if (VIEWS.indexOf(h) < 0) h = 'overview';
  state.view = h;
}
window.addEventListener('hashchange', function () {
  applyRoute();
  if (state.view === 'files') {
    if (!state.files.loaded && !state.files.loading) loadFiles(state.files.stack[state.files.stack.length - 1].fid);
    if (state.files.renameOpen) loadRenameHistory();
  }
  if (state.view === 'scrape') loadScrape();
  if (state.view === 'overview') reloadConfig();
  renderApp();
});

function renderApp() {
  var c = state.config || {};
  var acct = c.account || null;
  var ok = c.cookie_set && acct && acct.ok;
  var nick = ok ? acct.nickname : (c.cookie_set ? '夸克账号' : '未连接夸克');
  var sub = ok ? '已连接' : (c.cookie_set ? '登录可能已失效' : '请先设置 Cookie');
  var dotCls = ok ? 'ok' : (c.cookie_set ? 'bad' : '');
  var nav = [['overview', '概览', 'grid'], ['libraries', '媒体库', 'film'], ['files', '网盘', 'folder'], ['scrape', '刮削', 'scrape'], ['settings', '设置', 'gear']];
  $('app').innerHTML =
    '<div class="shell"><aside class="sidebar">' +
      '<div class="brand"><div class="brand-logo">' + logoSvg() + '</div><div class="brand-text"><div class="brand-name">QuarkStrm</div><div class="brand-sub">夸克媒体库</div></div></div>' +
      '<nav class="nav">' + nav.map(function (it) {
        return '<a href="#/' + it[0] + '" class="' + (state.view === it[0] ? 'active' : '') + '" data-action="nav" data-id="' + it[0] + '" title="' + it[1] + '">' + icon(it[2]) + '<span>' + it[1] + '</span></a>';
      }).join('') + '</nav>' +
      '<div class="side-foot">' +
        '<div class="acct"><span class="acct-dot ' + dotCls + '"></span><div class="acct-text grow"><div class="acct-name">' + esc(nick) + '</div><div class="acct-sub">' + sub + '</div></div></div>' +
        '<div class="side-ver" title="程序版本">版本 v' + esc(c.version || '—') + '</div>' +
      '</div>' +
    '</aside><main class="main"><div class="main-inner">' + viewHtml() + '</div></main></div>';
}
function viewHtml() {
  if (state.view === 'libraries') return pageLibraries();
  if (state.view === 'files') return pageFiles();
  if (state.view === 'scrape') return pageScrape();
  if (state.view === 'settings') return pageSettings();
  return pageOverview();
}

// ---------------- 概览 ----------------
function pageOverview() {
  var c = state.config || {};
  var acct = c.account || null;
  var ok = c.cookie_set && acct && acct.ok;
  var modeText = c.play_mode === 'redirect' ? '302 直连' : '服务端代理';
  var h = [];
  h.push('<div class="page-head"><div><h1>概览</h1><p class="sub">夸克网盘 → STRM → Jellyfin，一条龙。</p></div>' +
    '<div class="head-actions"><button class="btn ghost" data-action="refresh-overview">' + icon('refresh') + '刷新</button></div></div>');
  h.push('<div class="grid-4">');
  h.push('<div class="stat"><div class="label">' + icon('film') + '媒体库</div><div class="value">' + (c.libraries ? c.libraries.length : 0) + '</div><div class="foot">个夸克文件夹已映射</div></div>');
  h.push('<div class="stat"><div class="label">' + icon('video') + 'STRM 文件</div><div class="value">' + (c.strm_count || 0) + '</div><div class="foot">Jellyfin 可扫描到的影片</div></div>');
  h.push('<div class="stat"><div class="label">' + icon('shield') + '播放方式</div><div class="value sm">' + modeText + '</div><div class="foot">' + (c.play_mode === 'redirect' ? '由播放器直连夸克 CDN' : '经本机中转，无需 VIP') + '</div></div>');
  h.push('<div class="stat"><div class="label">' + icon('key') + '夸克账号</div><div class="value sm">' + (ok ? esc(acct.nickname) : (c.cookie_set ? '登录可能已失效' : '未连接')) + '</div><div class="foot">' + (ok && acct.checked_at ? '检查于 ' + fmtTime(acct.checked_at) : '在「设置」中登录夸克') + '</div></div>');
  h.push('</div>');

  // 接入引导
  var step1 = !!c.cookie_set;
  var step2 = !!(c.libraries && c.libraries.length > 0);
  var step3 = (c.strm_count || 0) > 0;
  if (!(step1 && step2 && step3)) {
    h.push('<div class="card mt16"><div class="card-title"><h2>三步开始使用</h2><span class="hint">跟着做就行</span></div>');
    h.push(stepItem('1', '登录夸克网盘', '在「设置」粘贴浏览器 Cookie，或试试扫码登录。', step1, step1 ? '已完成' : '<button class="btn primary sm" data-action="nav" data-id="settings">去设置</button>'));
    h.push(stepItem('2', '添加媒体库', '在「网盘」里进入你的影视文件夹，点「设为媒体库」。', step2, step2 ? '已完成' : '<button class="btn ghost sm" data-action="nav" data-id="files">去网盘</button>'));
    h.push(stepItem('3', '生成 STRM 并接入 Jellyfin', '回到「媒体库」点「生成STRM」，生成 .strm 文件。', step3, step3 ? '已完成' : '<button class="btn ghost sm" data-action="nav" data-id="libraries">去媒体库</button>'));
    h.push('</div>');
  }

  // Jellyfin 提示
  h.push('<div class="card mt16"><div class="card-title"><h2>接入 Jellyfin</h2><span class="hint">一次性配置</span></div>' +
    '<div class="kv"><span class="k">STRM 目录</span><code class="grow">' + esc(c.strm_dir || '') + '</code></div>' +
    '<p class="hint mt8">在 Jellyfin 后台「媒体库 → 添加媒体库」：内容类型选「电影」或「剧集」，文件夹选上面 STRM 目录中对应的子文件夹（如 <code>strm/电视剧</code>），保存后让 Jellyfin 扫描即可。Jellyfin 服务器需要能访问到基础地址 <code>' + esc(c.public_base_url || '（首次生成时自动确定）') + '</code>。</p>' +
    '<div class="row mt12"><button class="btn ghost sm" data-action="copy-strm-dir">' + icon('link') + '复制 STRM 目录</button>' +
    (c.public_base_url ? '<span class="pill">' + esc(c.public_base_url) + '</span>' : '') + '</div></div>');

  // 最近播放
  var plays = c.recent_plays || [];
  h.push('<div class="card mt16"><div class="card-title"><h2>最近播放</h2><div style="display:flex;align-items:center;gap:10px"><span class="hint">Jellyfin 通过本服务请求的记录</span>' +
    (plays.length ? '<button class="btn ghost sm" data-action="clear-plays">' + icon('trash') + '清除</button>' : '') + '</div></div>');
  if (!plays.length) {
    h.push('<div class="empty"><div class="big">还没有播放记录</div>在 Jellyfin 里点开一部片子，这里就能看到。</div>');
  } else {
    h.push('<div class="table-wrap"><table class="table"><thead><tr><th>时间</th><th>文件</th><th>方式</th><th>状态</th><th>客户端</th></tr></thead><tbody>');
    plays.slice(0, 8).forEach(function (p) {
      h.push('<tr><td class="nowrap muted small">' + fmtTime(p.at) + '</td><td><div class="t-name">' + icon('video') + '<span class="txt">' + esc(p.name) + '</span></div></td><td><span class="badge info">' + esc(p.mode) + '</span></td><td class="nowrap">' + (p.status >= 200 && p.status < 400 ? '<span class="badge ok">' + p.status + '</span>' : '<span class="badge danger">' + p.status + '</span>') + '</td><td class="muted small"><span class="pill">' + esc(String(p.ua || '').slice(0, 46)) + '</span></td></tr>');
    });
    h.push('</tbody></table></div>');
  }
  h.push('</div>');

  // 最近重命名
  var renames = c.recent_renames || [];
  h.push('<div class="card mt16"><div class="card-title"><h2>最近重命名</h2><div style="display:flex;align-items:center;gap:10px"><span class="hint">在「网盘」进入剧集文件夹后使用「智能重命名」</span>' +
    (renames.length ? '<button class="btn ghost sm" data-action="clear-renames">' + icon('trash') + '清除</button>' : '') + '</div></div>');
  if (!renames.length) {
    h.push('<div class="empty"><div class="big">还没有重命名记录</div>在「网盘」里进入剧集文件夹，点击右上角「智能重命名」试试。</div>');
  } else {
    h.push('<ul class="list-clean">');
    renames.slice(0, 5).forEach(function (r) {
      h.push('<li><div class="grow"><div><strong>' + esc(r.series || '—') + '</strong> <span class="muted small">' + esc(r.folder_path || '') + '</span></div><div class="muted small">' + fmtTime(r.at) + '</div></div><div class="row"><span class="badge ok">成功 ' + r.ok + '</span>' + (r.failed ? '<span class="badge danger">失败 ' + r.failed + '</span>' : '') + (r.undone ? '<span class="badge muted">已撤销</span>' : '') + '</div></li>');
    });
    h.push('</ul>');
  }
  h.push('</div>');
  return h.join('');
}
function stepItem(no, title, desc, done, right) {
  return '<div class="row between" style="padding:11px 2px;border-bottom:1px solid var(--line)">' +
    '<div class="row" style="align-items:flex-start;gap:12px"><div style="width:26px;height:26px;border-radius:50%;background:' + (done ? 'var(--ok-soft)' : 'var(--brand-soft)') + ';color:' + (done ? 'var(--ok)' : 'var(--brand)') + ';display:flex;align-items:center;justify-content:center;font-weight:700;font-size:12.5px;flex-shrink:0">' + (done ? '✓' : no) + '</div>' +
    '<div><div style="font-weight:650">' + title + ' ' + (done ? '<span class="badge ok">已完成</span>' : '') + '</div><div class="hint">' + desc + '</div></div></div>' +
    '<div>' + (done ? '' : right) + '</div></div>';
}

// ---------------- 媒体库 ----------------
// libsCompactPref 读取媒体库布局偏好（默认紧凑布局）。
function libsCompactPref() {
  try { return localStorage.getItem('qs_libs_compact') !== '0'; } catch (e) { return true; }
}
// saveLibOrder 把新的媒体库顺序保存到服务端；失败则恢复服务端顺序。
function saveLibOrder(ids) {
  api('POST', '/api/libraries/reorder', { ids: ids }).catch(function (err) {
    toast('调整顺序失败：' + err.message, 'err');
    reloadConfig();
  });
}
function libActionsHtml(lib, s, syncing) {
  var dis = syncing ? ' disabled' : '';
  var h = [];
  h.push('<button class="btn primary sm" data-action="scan-lib" data-id="' + esc(lib.id) + '"' + dis + '>' + icon('refresh') + '生成STRM</button>');
  if (s && s.warning && s.warning.indexOf('批量删除保护') >= 0) {
    h.push('<button class="btn danger sm" data-action="scan-lib-force" data-id="' + esc(lib.id) + '"' + dis + ' title="确认网盘里确实少了这些文件后，清理多余的 .strm">' + icon('trash') + '强制清理</button>');
  }
  h.push('<button class="btn ghost sm" data-action="open-lib-folder" data-id="' + esc(lib.id) + '" title="跳转到网盘并打开这个夸克文件夹">' + icon('folder') + '进入文件夹</button>');
  h.push('<button class="btn ghost sm" data-action="edit-lib" data-id="' + esc(lib.id) + '">' + icon('edit') + '编辑</button>');
  h.push('<button class="btn ghost sm" data-action="delete-lib" data-id="' + esc(lib.id) + '">' + icon('trash') + '移除</button>');
  return h.join('');
}
function libScanBadges(s) {
  if (!s) return '<span class="badge muted">尚未生成</span>';
  if (s.error) return '<span class="badge danger">失败：' + esc(s.error) + '</span>';
  var h = '<span class="badge ok">新增 ' + (s.added || 0) + '</span><span class="badge info">更新 ' + (s.updated || 0) + '</span><span class="badge muted">未变 ' + (s.unchanged || 0) + '</span>';
  if (s.removed) h += '<span class="badge warn">清理 ' + s.removed + '</span>';
  if (s.warning) h += '<span class="badge warn">' + esc(s.warning) + '</span>';
  return h;
}
function pageLibraries() {
  var c = state.config || {};
  var libs = c.libraries || [];
  var compact = libsCompactPref();
  var h = [];
  h.push('<div class="page-head"><div><h1>媒体库</h1><p class="sub">每个媒体库对应夸克里的一个文件夹，点「生成STRM」把视频生成 .strm 到本地目录。拖动左侧把手可调整排列顺序。</p></div>' +
    '<div class="head-actions">' +
      '<button class="btn ghost" data-action="toggle-lib-layout" title="切换紧凑 / 详细布局">' + icon('list') + (compact ? '详细布局' : '紧凑布局') + '</button>' +
      '<button class="btn ghost" data-action="scan-all"' + (c.syncing ? ' disabled' : '') + '>' + (c.syncing ? '<span class="spin"></span>生成中…' : icon('refresh') + '全部生成STRM') + '</button>' +
      '<button class="btn primary" data-action="open-picker">' + icon('plus') + '添加媒体库</button>' +
    '</div></div>');
  if (!libs.length) {
    h.push('<div class="card"><div class="empty"><div class="big">还没有媒体库</div><p>点击右上角「添加媒体库」，选择夸克网盘里的影视文件夹。</p><p class="mt12"><button class="btn primary" data-action="open-picker">' + icon('plus') + '添加媒体库</button></p></div></div>');
    return h.join('');
  }
  if (compact) {
    h.push('<div class="card slim"><div class="row"><span class="hint">本地目录</span><code class="grow">' + esc(c.strm_dir || '') + '</code><button class="btn ghost sm" data-action="copy-strm-dir">' + icon('link') + '复制</button></div></div>');
    h.push('<div class="card lib-list">');
    libs.forEach(function (lib) {
      var s = lib.last_scan || null;
      h.push('<div class="lib-row" data-lib-id="' + esc(lib.id) + '">' +
        '<span class="drag-handle" draggable="true" data-drag-lib="' + esc(lib.id) + '" title="按住拖动调整顺序">' + icon('grip') + '</span>' +
        '<div class="lib-main">');
      h.push('<div class="lib-line">' +
        '<span class="lib-name">' + esc(lib.name) + '</span>' +
        (lib.enabled ? '' : '<span class="badge muted">已停用</span>') +
        '<span class="lib-time">' + (s ? '生成 ' + fmtTime(s.at) : '尚未生成') + '</span>' +
        libScanBadges(s) + '</div>');
      h.push('<div class="lib-sub"><span class="pill">' + icon('folder') + '夸克 ' + esc(lib.remote_path || ('fid:' + lib.remote_fid)) + '</span><span class="pill">本地 ' + esc(lib.local_subdir) + '</span><span class="pill">' + (lib.file_count || 0) + ' 个视频</span></div>');
      h.push('</div><div class="lib-actions">' + libActionsHtml(lib, s, c.syncing) + '</div></div>');
    });
    h.push('</div>');
    return h.join('');
  }
  h.push('<div class="card"><div class="card-title"><h2>本地目录</h2><span class="hint">把 Jellyfin 的媒体库指向这里</span></div><div class="row"><code class="grow">' + esc(c.strm_dir || '') + '</code><button class="btn ghost sm" data-action="copy-strm-dir">' + icon('link') + '复制</button></div></div>');
  libs.forEach(function (lib) {
    var s = lib.last_scan || null;
    h.push('<div class="card mt16 lib-card" data-lib-id="' + esc(lib.id) + '"><div class="lib">' +
      '<span class="drag-handle" draggable="true" data-drag-lib="' + esc(lib.id) + '" title="按住拖动调整顺序">' + icon('grip') + '</span>' +
      '<div class="lib-main">');
    h.push('<div class="lib-name">' + esc(lib.name) + (lib.enabled ? '' : ' <span class="badge muted">已停用</span>') + '</div>');
    h.push('<div class="lib-meta"><span class="pill">' + icon('folder') + '夸克 ' + esc(lib.remote_path || ('fid:' + lib.remote_fid)) + '</span><span class="pill">本地 ' + esc(lib.local_subdir) + '</span><span class="pill">' + (lib.file_count || 0) + ' 个视频已生成</span></div>');
    h.push('<div class="lib-scan">' + (s ? '<span>上次生成 ' + fmtTime(s.at) + '</span>' + libScanBadges(s) : '尚未生成过') + '</div>');
    h.push('</div><div class="lib-actions">' + libActionsHtml(lib, s, c.syncing) + '</div></div></div>');
  });
  return h.join('');
}

function scanOne(id, btn, force) {
  if (btn) { btn.disabled = true; btn.innerHTML = '<span class="spin"></span>' + (force ? '清理中…' : '生成中…'); }
  state.config.syncing = true;
  api('POST', '/api/libraries/' + encodeURIComponent(id) + '/scan', { force: !!force }).then(function (res) {
    var s = res.summary || {};
    if (s.error) toast('生成失败：' + s.error, 'err');
    else toast('「' + res.name + '」生成完成：新增 ' + (s.added || 0) + '，更新 ' + (s.updated || 0) + '，清理 ' + (s.removed || 0) + (s.warning ? '（有提醒）' : ''), s.warning ? 'warn' : 'ok');
    if (s.warning && !s.error) toast(s.warning, 'warn');
  }).catch(function (err) {
    toast(err.message, 'err');
  }).then(function () {
    return reloadConfig();
  });
}
function scanAll() {
  state.config.syncing = true;
  renderApp();
  api('POST', '/api/scan', { force: false }).then(function (res) {
    var rs = res.results || [];
    if (!rs.length) { toast('没有启用的媒体库', 'warn'); return; }
    var added = 0, removed = 0, errs = 0;
    rs.forEach(function (r) { var s = r.summary || {}; added += s.added || 0; removed += s.removed || 0; if (s.error) errs++; });
    toast('全部生成完成：共新增 ' + added + '，清理 ' + removed + (errs ? '，' + errs + ' 个媒体库失败' : ''), errs ? 'warn' : 'ok');
  }).catch(function (err) {
    toast(err.message, 'err');
  }).then(function () {
    return reloadConfig();
  });
}

// ---------------- 弹窗 ----------------
function closeModal() {
  if (state.qr) { clearTimeout(qrTimer); state.qr = null; }
  state.confirm = null;
  state.editLib = null;
  state.picker.open = false;
  $('modal-root').innerHTML = '';
}
function openConfirm(opts) {
  state.confirm = opts;
  $('modal-root').innerHTML =
    '<div class="modal-mask" data-action="modal-mask"><div class="modal" style="max-width:440px">' +
      '<div class="modal-head"><h3>' + esc(opts.title) + '</h3><button class="x-btn" data-action="modal-close">' + icon('x') + '</button></div>' +
      '<div class="modal-body"><p class="muted">' + esc(opts.message) + '</p></div>' +
      '<div class="modal-foot"><button class="btn ghost" data-action="modal-close">取消</button><button class="btn ' + (opts.danger ? 'danger' : 'primary') + '" data-action="confirm-ok">' + esc(opts.okText || '确定') + '</button></div>' +
    '</div></div>';
}

// findLib 按条件从已加载配置里查找媒体库。
function findLib(pred) {
  var libs = (state.config && state.config.libraries) || [];
  for (var i = 0; i < libs.length; i++) {
    if (pred(libs[i])) return libs[i];
  }
  return null;
}

function openEditLib(id) {
  var lib = findLib(function (l) { return l.id === id; });
  if (!lib) return;
  var h = '<div class="modal-mask" data-action="modal-mask"><div class="modal" style="max-width:460px">' +
    '<div class="modal-head"><h3>编辑媒体库</h3><button class="x-btn" data-action="modal-close">' + icon('x') + '</button></div>' +
    '<div class="modal-body">' +
      '<div class="field"><label>显示名称</label><input class="input" id="el-name" value="' + esc(lib.name) + '"></div>' +
      '<div class="field mt12"><label>本地子目录名</label><input class="input" id="el-sub" value="' + esc(lib.local_subdir) + '"><div class="hint">STRM 会生成到 本地目录/子目录名 下。修改后重新生成，旧的 .strm 会被安全清理。</div></div>' +
      '<label class="row mt12" style="cursor:pointer"><input type="checkbox" id="el-enabled"' + (lib.enabled ? ' checked' : '') + '><span>启用定时生成</span></label>' +
    '</div>' +
    '<div class="modal-foot"><button class="btn ghost" data-action="modal-close">取消</button><button class="btn primary" data-action="edit-lib-save" data-id="' + esc(id) + '">保存</button></div>' +
  '</div></div>';
  $('modal-root').innerHTML = h;
}

// ---------------- 文件夹选择器 ----------------
function openPicker() {
  state.picker = { open: true, loading: true, error: '', entries: [], trail: [{ fid: '0', name: '夸克网盘' }] };
  renderPicker();
  pickerLoad('0');
}
function pickerLoad(fid) {
  state.picker.loading = true;
  state.picker.error = '';
  renderPicker();
  api('GET', '/api/files?fid=' + encodeURIComponent(fid) + '&probe=0').then(function (res) {
    state.picker.entries = (res.entries || []).filter(function (e) { return e.dir; });
    state.picker.loading = false;
    renderPicker();
  }).catch(function (err) {
    state.picker.loading = false;
    state.picker.error = err.message;
    renderPicker();
  });
}
function renderPicker() {
  var p = state.picker;
  if (!p.open) { $('modal-root').innerHTML = ''; return; }
  var cur = p.trail[p.trail.length - 1];
  var curPath = '/' + p.trail.slice(1).map(function (t) { return t.name; }).join('/');
  var h = '<div class="modal-mask" data-action="modal-mask"><div class="modal">' +
    '<div class="modal-head"><h3>选择夸克文件夹</h3><button class="x-btn" data-action="modal-close">' + icon('x') + '</button></div>' +
    '<div class="modal-body">' +
      '<div class="crumb" style="margin-bottom:10px">' + p.trail.map(function (t, i) {
        return (i ? '<span class="sep">/</span>' : '') + '<button class="' + (i === p.trail.length - 1 ? 'cur' : '') + '" data-action="picker-crumb" data-idx="' + i + '">' + esc(t.name) + '</button>';
      }).join('') + '</div>';
  if (p.loading) h += '<div class="loading-line"><span class="spin"></span>正在读取目录…</div>';
  else if (p.error) h += '<div class="err-box">' + esc(p.error) + '</div>';
  else if (!p.entries.length) h += '<div class="empty">这里没有子文件夹，可以直接选择当前文件夹。</div>';
  else {
    h += '<div class="table-wrap"><table class="table"><tbody>';
    p.entries.forEach(function (e) {
      h += '<tr style="cursor:pointer" data-action="picker-enter" data-fid="' + esc(e.fid) + '" data-name="' + esc(e.name) + '"><td><div class="t-name dir">' + icon('folder') + '<span class="txt">' + esc(e.name) + '</span></div></td><td style="text-align:right;width:40px">' + icon('chevron') + '</td></tr>';
    });
    h += '</tbody></table></div>';
  }
  h += '</div><div class="modal-foot"><div class="grow hint" style="align-self:center;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">已选：' + esc(curPath || '/') + '</div><button class="btn ghost" data-action="modal-close">取消</button><button class="btn primary" data-action="picker-choose"' + (p.loading ? ' disabled' : '') + '>选择此文件夹</button></div>' +
    '</div></div>';
  $('modal-root').innerHTML = h;
}
function pickerChoose() {
  var p = state.picker;
  var cur = p.trail[p.trail.length - 1];
  var path = '/' + p.trail.slice(1).map(function (t) { return t.name; }).join('/');
  var trail = p.trail.slice(1).map(function (t) { return { fid: t.fid, name: t.name }; });
  api('POST', '/api/libraries', { fid: cur.fid, path: path, trail: trail }).then(function (lib) {
    closeModal();
    state.picker.open = false;
    toast('已添加媒体库「' + lib.name + '」，去媒体库页面点「生成STRM」即可生成 STRM', 'ok');
    location.hash = '#/libraries';
    reloadConfig();
  }).catch(function (err) {
    toast(err.message, 'err');
  });
}

// enterLibraryFolder 从媒体库跳到网盘并直接打开该库绑定的夸克文件夹。
function enterLibraryFolder(id) {
  var lib = findLib(function (l) { return l.id === id; });
  if (!lib) { toast('媒体库不存在', 'err'); return; }
  closeModal();
  closeCtxMenu();
  resetRenamePanelState();
  var stack = [{ fid: '0', name: '夸克网盘' }];
  if (lib.trail && lib.trail.length) {
    lib.trail.forEach(function (t) { stack.push({ fid: t.fid, name: t.name }); });
  }
  var last = stack[stack.length - 1];
  if (last.fid !== lib.remote_fid) {
    var segs = String(lib.remote_path || '').split('/').filter(function (x) { return x !== ''; });
    stack.push({ fid: lib.remote_fid, name: segs.length ? segs[segs.length - 1] : lib.name });
  }
  state.files.stack = stack;
  state.files.entries = [];
  state.files.selected = {};
  state.files.loaded = true; // 避免 hashchange 时重复请求
  state.files.renameOpen = false;
  loadFiles(lib.remote_fid);
  if (state.view !== 'files') location.hash = '#/files';
  else renderApp();
}

// ---------------- 网盘 ----------------
// sortedFilesEntries 返回按当前排序规则排好的副本：目录始终在前；名称按中文/数字自然序，日期与大小按数值。
function sortedFilesEntries(f, fid) {
  var arr = (f.entries || []).slice();
  var st = (f.sorts && f.sorts[fid]) || { key: 'name', dir: 'asc' };
  arr.sort(function (a, b) {
    if (a.dir !== b.dir) return a.dir ? -1 : 1;
    var r = 0;
    if (st.key === 'updated_at') r = (a.updated_at || 0) - (b.updated_at || 0);
    else if (st.key === 'size') r = (a.size || 0) - (b.size || 0);
    else r = String(a.name).localeCompare(String(b.name), 'zh-CN', { numeric: true, sensitivity: 'base' });
    if (r === 0) r = String(a.name).localeCompare(String(b.name), 'zh-CN', { numeric: true });
    return st.dir === 'desc' ? -r : r;
  });
  return arr;
}
function sortTh(label, key, fid) {
  var st = (state.files && state.files.sorts && state.files.sorts[fid]) || { key: 'name', dir: 'asc' };
  var active = st.key === key;
  var mark = active ? (st.dir === 'asc' ? '▲' : '▼') : '↕';
  return '<th class="sortable' + (active ? ' active' : '') + '" data-action="files-sort" data-key="' + key + '" data-fid="' + esc(fid) + '" title="点击切换升序 / 降序（按目录记忆）">' + label + '<span class="sort-mark">' + mark + '</span></th>';
}
// ownerLibrary 返回当前目录往上最近的祖先媒体库（含当前目录自身），以及从该库根到当前目录的相对路径。
// 用于把某一行的「生成STRM」合并进所属媒体库的清单，支持媒体库里多套一层目录的情况。
function ownerLibrary() {
  var st = (state.files && state.files.stack) || [];
  for (var i = st.length - 1; i >= 1; i--) {
    var found = findLib(function (l) { return l.remote_fid === st[i].fid; });
    if (found) return { lib: found, rel: st.slice(i + 1).map(function (t) { return t.name; }) };
  }
  return null;
}
// genStrmForFolder 生成某个文件夹行的 STRM：
// - 该文件夹本身已是媒体库：整库生成；
// - 它在某个祖先媒体库内（如 RY/电影/熊出没）：只生成该子目录的 STRM，合并进所属媒体库，其它子目录不动；
// - 不在任何媒体库内：先自动设为媒体库再整库生成。
function genStrmForFolderRequest(fid, name, ctx) {
  ctx = ctx || {};
  var owner = ctx.hasOwnProperty('owner') ? ctx.owner : ownerLibrary();
  var libs = (state.config && state.config.libraries) || [];
  var existing = null;
  libs.forEach(function (l) { if (l.remote_fid === fid) existing = l; });
  var p;
  if (existing) {
    p = api('POST', '/api/libraries/' + encodeURIComponent(existing.id) + '/scan', { force: false });
  } else if (owner) {
    var relParts = owner.rel.concat([name]);
    p = api('POST', '/api/scan', { force: false, library_id: owner.lib.id, sub_fid: fid, sub_name: relParts.join('/') });
  } else {
    var path = (ctx.dirPath || filesPathOf(state.files.stack)) + '/' + name;
    var trail = (ctx.trail || state.files.stack.slice(1).map(function (t) { return { fid: t.fid, name: t.name }; })).slice();
    trail.push({ fid: fid, name: name });
    p = api('POST', '/api/libraries', { fid: fid, path: path, trail: trail }).then(function (lib) {
      return api('POST', '/api/libraries/' + encodeURIComponent(lib.id) + '/scan', { force: false });
    }, function (err) {
      if (String(err.message || '').indexOf('已经添加') < 0) throw err;
      return api('GET', '/api/config').then(function (cfg) {
        state.config = cfg;
        var found = null;
        (cfg.libraries || []).forEach(function (l) { if (l.remote_fid === fid) found = l; });
        if (!found) throw err;
        return api('POST', '/api/libraries/' + encodeURIComponent(found.id) + '/scan', { force: false });
      });
    });
  }
  return p.then(function (res) { res.name = res.name || name; return res; });
}
function genStrmForFolder(fid, name, btn) {
  if (btn) { btn.disabled = true; btn.innerHTML = '<span class="spin"></span>生成中…'; }
  genStrmForFolderRequest(fid, name).then(function (res) {
    var s = res.summary || {};
    if (s.error) toast('生成失败：' + s.error, 'err');
    else toast('「' + (res.name || name) + '」生成完成：新增 ' + (s.added || 0) + '，更新 ' + (s.updated || 0) + '，清理 ' + (s.removed || 0) + (s.warning ? '（有提醒）' : ''), s.warning ? 'warn' : 'ok');
    if (s.warning && !s.error) toast(s.warning, 'warn');
  }).catch(function (err) {
    toast(err.message, 'err');
  }).then(function () {
    return reloadConfig();
  });
}
// genStrmSelected 批量生成勾选文件夹的 STRM（仅二级目录页面可用）：逐个顺序执行，全部完成后刷新。
function genStrmSelected() {
  var f = state.files;
  if (!f.level2 || f.batchBusy) return;
  var items = Object.keys(f.selected || {}).map(function (k) { return f.selected[k]; }).filter(function (x) { return x.dir; });
  if (!items.length) { toast('请先勾选要生成 STRM 的文件夹', 'warn'); return; }
  f.batchBusy = 'gen';
  f.batchDone = 0;
  f.batchTotal = items.length;
  // 先把当前目录上下文固定下来，批量过程中切换页面也不会影响剩余目录的归属判断
  var snapStack = f.stack.map(function (t) { return { fid: t.fid, name: t.name }; });
  var batchCtx = {
    owner: ownerLibrary(),
    dirPath: filesPathOf(snapStack),
    trail: snapStack.slice(1).map(function (t) { return { fid: t.fid, name: t.name }; })
  };
  renderApp();
  var okN = 0, failN = 0, added = 0, updated = 0, removed = 0, firstErr = '';
  var chain = Promise.resolve();
  items.forEach(function (it) {
    chain = chain.then(function () {
      return genStrmForFolderRequest(it.fid, it.name, batchCtx).then(function (res) {
        var s = res.summary || {};
        if (s.error) { failN++; if (!firstErr) firstErr = '「' + it.name + '」' + s.error; }
        else { okN++; added += s.added || 0; updated += s.updated || 0; removed += s.removed || 0; }
      }).catch(function (err) {
        failN++;
        if (!firstErr) firstErr = '「' + it.name + '」' + (err.message || err);
      }).then(function () {
        f.batchDone++;
        renderApp();
      });
    });
  });
  chain.then(function () {
    f.batchBusy = '';
    if (!failN) toast('批量生成完成：' + okN + ' 个目录，新增 ' + added + '，更新 ' + updated + '，清理 ' + removed, 'ok');
    else toast('批量生成结束：成功 ' + okN + ' 个，失败 ' + failN + ' 个' + (firstErr ? '（' + firstErr + '）' : ''), 'warn');
    renderApp();
    return reloadConfig();
  });
}
// scrapeForFolder 手动刮削某个网盘文件夹对应的本地 STRM 目录（需先「生成STRM」或已设为媒体库）。
function scrapeForFolder(fid, name, btn) {
  var owner = ownerLibrary();
  var libs = (state.config && state.config.libraries) || [];
  var existing = null;
  libs.forEach(function (l) { if (l.remote_fid === fid) existing = l; });
  var lib = null, subName = '';
  if (existing) {
    lib = existing;
  } else if (owner) {
    lib = owner.lib;
    subName = owner.rel.concat([name]).join('/');
  } else {
    toast('该文件夹尚未生成 STRM，请先点「生成STRM」加入媒体库后再刮削', 'warn');
    return;
  }
  if (btn) { btn.disabled = true; btn.innerHTML = '<span class="spin"></span>刮削中…'; }
  api('POST', '/api/scrape/folder', { library_id: lib.id, sub_name: subName }).then(function () {
    toast('已开始刮削「' + name + '」，完成后可在「刮削」页查看', 'ok');
    state.scrape.loaded = false;
  }).catch(function (err) {
    toast(err.message, 'err');
  }).then(function () {
    if (btn && document.body.contains(btn)) { btn.disabled = false; btn.innerHTML = icon('scrape') + '刮削'; }
  });
}
// batchScrapeSelected 批量刮削勾选的文件夹（仅二级目录页面可用）：一次提交，后台按顺序逐个刮削。
// force=true 时为「批量重新刮削」：全量覆盖式重刮（等同刮削页的「重新刮削」，先删本程序写过的文件再重抓）。
function batchScrapeSelected(force) {
  var f = state.files;
  if (!f.level2 || f.batchBusy) return;
  var items = Object.keys(f.selected || {}).map(function (k) { return f.selected[k]; }).filter(function (x) { return x.dir; });
  if (!items.length) { toast('请先勾选要刮削的文件夹', 'warn'); return; }
  var owner = ownerLibrary();
  var libs = (state.config && state.config.libraries) || [];
  var reqItems = [], missing = '';
  items.forEach(function (it) {
    var existing = null;
    libs.forEach(function (l) { if (l.remote_fid === it.fid) existing = l; });
    if (existing) {
      reqItems.push({ library_id: existing.id, sub_name: '' });
    } else if (owner) {
      reqItems.push({ library_id: owner.lib.id, sub_name: owner.rel.concat([it.name]).join('/') });
    } else if (!missing) {
      missing = it.name;
    }
  });
  if (missing) { toast('「' + missing + '」尚未生成 STRM，请先点「批量生成STRM」', 'warn'); return; }
  var busyKey = force ? 'rescrape' : 'scrape';
  f.batchBusy = busyKey;
  renderApp();
  api('POST', '/api/scrape/folders', { items: reqItems, force: !!force }).then(function (res) {
    f.batchBusy = '';
    state.scrape.loaded = false;
    toast('已开始' + (force ? '批量重新刮削（覆盖式）' : '批量刮削') + ' ' + (res.count || reqItems.length) + ' 个目录，完成后可在「刮削」页查看', 'ok');
    renderApp();
  }).catch(function (err) {
    f.batchBusy = '';
    toast(err.message, 'err');
    renderApp();
  });
}
function pageFiles() {
  var f = state.files;
  var cur = f.stack[f.stack.length - 1];
  var curFid = cur.fid;
  var sel = f.selected || {};
  var selCount = Object.keys(sel).length;
  var selDirCount = Object.keys(sel).filter(function (k) { return sel[k].dir; }).length;
  var list = sortedFilesEntries(f, curFid);
  var renameOpen = !!(f.renameOpen && state.rename.fid);
  // 只有当前目录里直接放着视频文件时才显示「智能重命名」（仅包含子文件夹的目录不显示）
  var hasDirectVideo = (f.entries || []).some(function (e) { return !e.dir && e.is_video; });
  // 第 2 级目录（子文件夹直接装着视频）的文件夹行显示「刮削」「生成STRM」，不显示「设为媒体库」
  var level2 = f.level2 === true;
  var allChecked = list.length > 0 && list.every(function (e) { return sel[e.fid] !== undefined; });
  var h = [];
  h.push('<div class="page-head"><div><h1>夸克网盘</h1><p class="sub">进入放有剧集视频的文件夹后，右上角会出现「智能重命名」；文件夹行可「设为媒体库」或直接「生成STRM」（二级目录可在生成前先「刮削」）；二级目录勾选多项后可批量刮削、批量生成STRM 或批量删除，其他目录仅支持批量删除，右键有更多操作。</p></div>' +
    '<div class="head-actions"><button class="btn ghost" data-action="files-refresh">' + icon('refresh') + '刷新</button></div></div>');
  h.push('<div class="card files-card">');
  h.push('<div class="row between" style="margin-bottom:8px"><div class="crumb">' + f.stack.map(function (t, i) {
    return (i ? '<span class="sep">/</span>' : '') + '<button class="' + (i === f.stack.length - 1 ? 'cur' : '') + '" data-action="files-crumb" data-idx="' + i + '">' + esc(t.name) + '</button>';
  }).join('') + '</div><div class="row">' +
    (!renameOpen && hasDirectVideo ? '<button class="btn primary sm" data-action="rename-open">' + icon('wand') + '智能重命名</button>' : '') +
    (!renameOpen && selCount ? '<span class="hint">已选 ' + selCount + ' 项</span>' +
      (level2 ? '<button class="btn primary sm" data-action="files-rescrape-selected"' + (f.batchBusy ? ' disabled' : '') + ' title="全量覆盖式重新刮削（等同刮削页的「重新刮削」）：先删除本程序写过的 NFO/图片再重新抓取">' + (f.batchBusy === 'rescrape' ? '<span class="spin"></span>提交中…' : icon('refresh') + '批量重新刮削（' + selDirCount + '）') + '</button>' +
        '<button class="btn primary sm" data-action="files-scrape-selected"' + (f.batchBusy ? ' disabled' : '') + '>' + (f.batchBusy === 'scrape' ? '<span class="spin"></span>提交中…' : icon('scrape') + '批量刮削（' + selDirCount + '）') + '</button>' +
        '<button class="btn primary sm" data-action="files-gen-selected"' + (f.batchBusy ? ' disabled' : '') + '>' + (f.batchBusy === 'gen' ? '<span class="spin"></span>生成中 ' + Math.min((f.batchDone || 0) + 1, f.batchTotal || 1) + '/' + (f.batchTotal || 1) + '…' : icon('refresh') + '批量生成STRM（' + selDirCount + '）') + '</button>' : '') +
      '<button class="btn danger sm" data-action="files-delete-selected"' + (f.batchBusy ? ' disabled' : '') + '>' + icon('trash') + '删除所选（' + selCount + '）</button>' : '') +
    '</div></div>');
  if (renameOpen) {
    h.push('</div>');
    h.push(renamePanelHtml());
    return h.join('');
  }
  if (f.loading && !f.entries.length) {
    h.push('<div class="loading-line"><span class="spin"></span>正在读取夸克目录…</div>');
  } else if (f.error) {
    h.push('<div class="err-box">' + esc(f.error) + '</div>' + (String(f.error).indexOf('Cookie') >= 0 || String(f.error).indexOf('登录') >= 0 ? '<div class="mt12"><button class="btn primary sm" data-action="nav" data-id="settings">去设置 Cookie</button></div>' : ''));
  } else if (!f.entries.length) {
    h.push('<div class="empty"><div class="big">空文件夹</div>这里什么也没有。</div>');
  } else {
    h.push('<div class="table-wrap"><table class="table compact"><thead><tr><th style="width:30px"><input type="checkbox" id="files-check-all"' + (allChecked ? ' checked' : '') + (f.batchBusy ? ' disabled' : '') + ' title="全选"></th>' + sortTh('名称', 'name', curFid) + sortTh('大小', 'size', curFid) + sortTh('修改时间', 'updated_at', curFid) + '<th style="text-align:right">操作</th></tr></thead><tbody>');
    list.forEach(function (e) {
      var ic = e.dir ? 'folder' : (e.is_video ? 'video' : 'file');
      var nameHtml = e.dir ? '<span class="txt" data-action="files-dir" data-fid="' + esc(e.fid) + '" data-name="' + esc(e.name) + '">' + esc(e.name) + '</span>' : '<span class="txt">' + esc(e.name) + '</span>';
      var rowAttrs = ' data-fid="' + esc(e.fid) + '" data-name="' + esc(e.name) + '" data-dir="' + (e.dir ? '1' : '0') + '" data-video="' + (e.is_video ? '1' : '0') + '"';
      h.push('<tr data-row="1"' + rowAttrs + '><td><input type="checkbox" class="file-check" data-fid="' + esc(e.fid) + '" data-name="' + esc(e.name) + '" data-dir="' + (e.dir ? '1' : '0') + '"' + (sel[e.fid] !== undefined ? ' checked' : '') + (f.batchBusy ? ' disabled' : '') + '></td><td><div class="t-name ' + (e.dir ? 'dir' : '') + '">' + icon(ic) + nameHtml + '</div></td><td class="nowrap muted small">' + (e.dir ? '—' : fmtSize(e.size)) + '</td><td class="nowrap muted small">' + fmtTime(e.updated_at) + '</td><td><div class="t-actions">');
      if (e.dir) {
        if (!level2) {
          h.push('<button class="btn ghost sm" data-action="lib-from-dir"' + rowAttrs + '>' + icon('film') + '设为媒体库</button>');
          h.push('<button class="btn ghost sm" data-action="gen-strm-row"' + rowAttrs + '>' + icon('refresh') + '生成STRM</button>');
        } else {
          // 只有二级目录（子文件夹直接装着视频）才提供「刮削」：手动刮削该目录对应的本地 STRM
          h.push('<button class="btn primary sm" data-action="scrape-row"' + rowAttrs + '>' + icon('scrape') + '刮削</button>');
          h.push('<button class="btn primary sm" data-action="gen-strm-row"' + rowAttrs + '>' + icon('refresh') + '生成STRM</button>');
        }
      } else if (e.is_video) {
        h.push('<button class="btn ghost sm" data-action="copy-stream"' + rowAttrs + '>' + icon('link') + '复制播放链接</button>');
      }
      h.push('<button class="btn ghost sm" data-action="file-rename-ask"' + rowAttrs + '>' + icon('edit') + '重命名</button>');
      h.push('<button class="btn ghost sm" data-action="delete-ask"' + rowAttrs + '>' + icon('trash') + '删除</button>');
      h.push('</div></td></tr>');
    });
    h.push('</tbody></table></div>');
    h.push('<div class="hint mt12">提示：在任意一行上点右键，可以快速打开 / 重命名 / 删除；二级目录勾选多项后，右上角会出现「批量刮削」「批量生成STRM」和「删除所选」。</div>');
  }
  h.push('</div>');
  return h.join('');
}
function loadFiles(fid) {
  var f = state.files;
  f.loading = true;
  f.error = '';
  f.selected = {};
  if (!f.entries.length) renderApp();
  api('GET', '/api/files?fid=' + encodeURIComponent(fid)).then(function (res) {
    f.loaded = true;
    f.loading = false;
    f.entries = res.entries || [];
    f.level2 = res.level2 === true;
    f.selected = {};
    renderApp();
  }).catch(function (err) {
    f.loading = false;
    f.error = err.message;
    f.entries = [];
    f.selected = {};
    renderApp();
  });
}

// 重命名弹窗（文件夹 / 文件通用）
function openRenamePrompt(fid, oldName, isDir, isVideo) {
  $('modal-root').innerHTML =
    '<div class="modal-mask" data-action="modal-mask"><div class="modal" style="max-width:480px">' +
      '<div class="modal-head"><h3>重命名' + (isDir ? '文件夹' : '文件') + '</h3><button class="x-btn" data-action="modal-close">' + icon('x') + '</button></div>' +
      '<div class="modal-body">' +
        '<div class="field"><label>当前名称</label><div class="muted" style="word-break:break-all">' + esc(oldName) + '</div></div>' +
        '<div class="field mt12"><label>新名称</label><input class="input" id="fr-name" value="' + esc(oldName) + '" autocomplete="off"></div>' +
        (isVideo ? '<div class="hint mt8">视频文件请保留扩展名（如 .mp4 / .mkv），否则媒体库和 Jellyfin 无法识别。</div>' : '') +
        '<div class="hint mt8">改名会直接作用于夸克网盘。媒体库里的内容改名后，下次生成会按新名称更新 STRM，播放不受影响。</div>' +
      '</div>' +
      '<div class="modal-foot"><button class="btn ghost" data-action="modal-close">取消</button><button class="btn primary" data-action="file-rename-save" data-fid="' + esc(fid) + '" data-old="' + esc(oldName) + '" data-dir="' + (isDir ? '1' : '0') + '" data-video="' + (isVideo ? '1' : '0') + '">保存</button></div>' +
    '</div></div>';
  setTimeout(function () {
    var el = $('fr-name');
    if (!el) return;
    el.focus();
    var dot = oldName.lastIndexOf('.');
    if (!isDir && dot > 0) el.setSelectionRange(0, dot); else el.select();
  }, 40);
}

// 右键菜单
function renderCtxMenu() {
  var c = state.ctxMenu;
  var root = $('ctx-root');
  if (!root) return;
  if (!c) { root.innerHTML = ''; return; }
  var items = [];
  if (c.dir === '1') {
    items.push(['ctx-open', '打开', 'folder']);
    if (state.files && state.files.level2) {
      items.push(['scrape-row', '刮削', 'scrape']);
    } else {
      items.push(['lib-from-dir', '设为媒体库', 'film']);
    }
    items.push(['gen-strm-row', '生成STRM', 'refresh']);
  } else if (c.video === '1') {
    items.push(['copy-stream', '复制播放链接', 'link']);
  }
  items.push(['file-rename-ask', '重命名', 'edit']);
  items.push(['delete-ask', '删除', 'trash', true]);
  var attrs = ' data-fid="' + esc(c.fid) + '" data-name="' + esc(c.name) + '" data-dir="' + c.dir + '" data-video="' + c.video + '"';
  root.innerHTML = '<div class="ctx-menu">' + items.map(function (it) {
    return '<button class="ctx-item' + (it[3] ? ' danger' : '') + '" data-action="' + it[0] + '"' + attrs + '>' + icon(it[2]) + '<span>' + it[1] + '</span></button>';
  }).join('') + '</div>';
  var menu = root.firstChild;
  var rect = menu.getBoundingClientRect();
  var x = c.x, y = c.y;
  if (x + rect.width > window.innerWidth - 8) x = window.innerWidth - rect.width - 8;
  if (y + rect.height > window.innerHeight - 8) y = window.innerHeight - rect.height - 8;
  menu.style.left = Math.max(8, x) + 'px';
  menu.style.top = Math.max(8, y) + 'px';
}
function closeCtxMenu() {
  if (state.ctxMenu) {
    state.ctxMenu = null;
    var root = $('ctx-root');
    if (root) root.innerHTML = '';
  }
}

// 删除确认
function openDeleteConfirm(items) {
  if (!items.length) return;
  var n = items.length;
  var names = items.slice(0, 5).map(function (x) { return (x.dir ? '[文件夹] ' : '') + x.name; }).join('、') + (n > 5 ? ' 等' : '');
  openConfirm({
    title: '删除确认',
    message: '确定删除以下 ' + n + ' 项吗？' + names + '。删除后进入夸克回收站（可在夸克 App 中恢复）；媒体库里的内容被删后，后台会自动重新生成并清理对应的 .strm。',
    okText: '删除 ' + n + ' 项',
    danger: true,
    onOk: function () { doFilesDelete(items.map(function (x) { return x.fid; })); }
  });
}
function doFilesDelete(fids) {
  toast('正在删除…');
  api('POST', '/api/files/delete', { fids: fids }).then(function (res) {
    state.files.selected = {};
    toast('已删除 ' + (res.count || fids.length) + ' 项，已移入夸克回收站', 'ok');
    loadFiles(state.files.stack[state.files.stack.length - 1].fid);
    reloadConfig(false);
  }).catch(function (err) {
    toast('删除失败：' + err.message, 'err');
  });
}
function filesPathOf(stack) {
  return '/' + stack.slice(1).map(function (t) { return t.name; }).join('/');
}
function openRenamePanel(fid, name, path) {
  clearTimeout(rnPreviewTimer);
  state.rename = defaultRename();
  state.rename.fid = fid;
  state.rename.folder_name = name;
  state.rename.folder_path = path;
  state.files.renameOpen = true;
  loadRenameHistory();
  loadRenamePreview(false);
}
function closeRenamePanel() {
  clearTimeout(rnPreviewTimer);
  state.files.renameOpen = false;
  state.rename = defaultRename();
  loadFiles(state.files.stack[state.files.stack.length - 1].fid);
}
function resetRenamePanelState() {
  if (state.files.renameOpen) {
    clearTimeout(rnPreviewTimer);
    state.files.renameOpen = false;
    state.rename = defaultRename();
  }
}

// ---------------- 智能重命名（嵌在网盘目录内） ----------------
function renamePanelHtml() {
  var r = state.rename;
  var h = [];
  h.push('<div class="card">');
  h.push('<div class="row between" style="margin-bottom:14px"><div class="row"><h2 style="font-size:16px">智能重命名</h2><span class="pill">' + icon('folder') + esc(r.folder_path || r.folder_name) + '</span></div><div class="row">' +
    '<button class="btn ghost sm" data-action="rename-repreview"' + (r.loading ? ' disabled' : '') + '>' + icon('refresh') + '重新预览</button>' +
    '<button class="btn ghost sm" data-action="rename-close">' + icon('x') + '返回文件列表</button></div></div>');
  h.push('<div class="rename-bar">' +
    '<div class="field grow"><label>剧名</label><input class="input" id="rn-series" value="' + esc(r.series) + '" placeholder="例如：庆余年"></div>' +
    '<div class="field" style="width:120px;min-width:0"><label>季（留空自动）</label><input class="input" id="rn-season" type="number" min="1" max="99" value="' + esc(r.season) + '" placeholder="自动"></div>' +
    '</div>');
  h.push('<div class="hint mt8">剧名默认取自文件夹名（自动去掉 4K、1080p、第二季 等）；文件名里带 S02E05 时以文件为准。修改剧名/季后会自动重新生成预览（约 1 秒），也可以点「重新预览」立即刷新。</div>');
  h.push('</div>');

  if (r.loading) {
    h.push('<div class="card mt16"><div class="loading-line"><span class="spin"></span>正在读取文件夹并分析集数…（子目录较多时需要一点时间）</div></div>');
  } else if (r.error) {
    h.push('<div class="card mt16"><div class="err-box">' + esc(r.error) + '</div><div class="mt12"><button class="btn ghost sm" data-action="rename-repreview">重试</button></div></div>');
  } else if (r.plan) {
    var plan = r.plan;
    if (r.applied) h.push(renderApplied(r.applied));
    h.push('<div class="card mt16"><div class="card-title"><h2>预览结果 · ' + (plan.items || []).length + ' 个视频</h2><div class="row">' +
      '<span class="badge info">将重命名 ' + plan.renameable + '</span>' +
      (plan.unchanged ? '<span class="badge ok">已规范 ' + plan.unchanged + '</span>' : '') +
      (plan.skipped ? '<span class="badge muted">跳过 ' + plan.skipped + '</span>' : '') +
      (plan.conflicts ? '<span class="badge danger">冲突 ' + plan.conflicts + '</span>' : '') +
      '</div></div>');
    if (r.warning) h.push('<div class="warn-box" style="margin-bottom:12px">' + esc(r.warning) + '</div>');
    if (!(plan.items || []).length) {
      h.push('<div class="empty"><div class="big">这个文件夹里没有找到视频文件</div>请进入存放剧集的文件夹后再点「智能重命名」。</div>');
    } else {
      h.push('<div class="table-wrap"><table class="table"><thead><tr><th style="width:36px"></th><th>原文件名</th><th>新文件名（可修改）</th><th>状态</th></tr></thead><tbody>');
      plan.items.forEach(function (it) {
        var fid = esc(it.fid);
        if (it.status === 'rename') {
          var newVal = r.edits[it.fid] !== undefined ? r.edits[it.fid] : it.new_name;
          var checked = r.checked[it.fid] !== false;
          h.push('<tr><td><input type="checkbox" data-role="rn-check" data-fid="' + fid + '"' + (checked ? ' checked' : '') + '></td>' +
            '<td><div class="t-name">' + icon('video') + '<span class="txt" title="' + esc(it.old_name) + '">' + esc(it.old_name) + '</span></div></td>' +
            '<td><input class="input sm new-name-input" data-role="rn-name" data-fid="' + fid + '" value="' + esc(newVal) + '"></td>' +
            '<td><span class="badge info">将重命名</span></td></tr>');
        } else if (it.status === 'same') {
          h.push('<tr><td></td><td><div class="t-name">' + icon('video') + '<span class="txt" title="' + esc(it.old_name) + '">' + esc(it.old_name) + '</span></div></td><td class="muted">' + esc(it.new_name) + '</td><td><span class="badge ok">已是目标名</span></td></tr>');
        } else if (it.status === 'conflict') {
          h.push('<tr><td></td><td><div class="t-name">' + icon('video') + '<span class="txt" title="' + esc(it.old_name) + '">' + esc(it.old_name) + '</span></div></td><td class="muted">' + esc(it.new_name) + '</td><td><span class="badge danger">冲突</span> <span class="hint">' + esc(it.reason || '') + '</span></td></tr>');
        } else {
          h.push('<tr><td></td><td><div class="t-name">' + icon('file') + '<span class="txt" title="' + esc(it.old_name) + '">' + esc(it.old_name) + '</span></div></td><td class="muted">—</td><td><span class="badge muted">跳过</span> <span class="hint">' + esc(it.reason || '') + '</span></td></tr>');
        }
      });
      h.push('</tbody></table></div>');
      h.push('<div class="action-bar"><div class="hint">重命名会在夸克网盘直接生效；已生成的 STRM 对应的是文件 fid，不受改名影响。重名冲突和未识别的文件不会被改动。</div>' +
        '<button class="btn primary" id="rn-apply-btn" data-action="rename-apply"' + (r.applying ? ' disabled' : '') + '>' + (r.applying ? '<span class="spin"></span>正在重命名…' : icon('wand') + '<span id="rn-apply-label">' + renameBtnLabel() + '</span>') + '</button></div>');
    }
    h.push('</div>');
  }

  // 规则说明
  h.push('<details class="help mt16"><summary>它能识别哪些命名？</summary><ul>' +
    '<li><b>集数</b>：S01E02、S1E2、S01E01E02（多集）、第12集、第十二集、EP05、E05、[07]、【07】、独立的 1~3 位数字（自动忽略 1080p、x264、5.1、2024 等）</li>' +
    '<li><b>季</b>：文件名里的 S02 / 第2季 / Season 2 优先；其次是子文件夹名（如 Season 2、第二季）；最后用文件夹名或你填的季，默认 S01</li>' +
    '<li><b>剧名</b>：取文件夹名，自动去掉括号内容、分辨率/编码/字幕组等标签、季标记</li>' +
    '<li><b>输出</b>：<code>剧名.S01E01.mp4</code>（保留原扩展名）；已经是目标名的文件不动；同一目录多个文件抢同一个名字时全部标为冲突、不自动改</li>' +
    '<li><b>安全</b>：仅处理视频文件；应用前可逐个修改新名字或取消勾选；每次应用都会记录历史，可一键撤销</li>' +
    '</ul></details>');

  // 历史
  h.push('<div class="card mt16"><div class="card-title"><h2>重命名历史</h2><span class="hint">最近 20 次，可撤销</span></div>');
  if (!r.history.length) {
    h.push('<div class="empty">还没有重命名记录。</div>');
  } else {
    h.push('<div class="table-wrap"><table class="table"><thead><tr><th>时间</th><th>文件夹</th><th>结果</th><th style="text-align:right">操作</th></tr></thead><tbody>');
    r.history.forEach(function (b) {
      var okN = 0, failN = 0;
      (b.items || []).forEach(function (it) { if (it.ok) okN++; else failN++; });
      h.push('<tr><td class="nowrap muted small">' + fmtTime(b.at) + '</td>' +
        '<td><div><strong>' + esc(b.series || '—') + '</strong></div><div class="muted small">' + esc(b.folder_path || '') + '</div></td>' +
        '<td><div class="row">' + (okN ? '<span class="badge ok">成功 ' + okN + '</span>' : '') + (failN ? '<span class="badge danger">失败 ' + failN + '</span>' : '') +
        (b.undone ? '<span class="badge muted">已撤销' + (b.undo_fail ? '（' + b.undo_fail + ' 个失败）' : '') + '</span>' : '') + '</div></td>' +
        '<td><div class="t-actions">' + (b.undone ? '' : '<button class="btn ghost sm" data-action="rename-undo" data-id="' + esc(b.id) + '">' + icon('refresh') + '撤销</button>') + '</div></td></tr>');
    });
    h.push('</tbody></table></div>');
  }
  h.push('</div>');
  return h.join('');
}
function renderApplied(ap) {
  if (!ap) return '';
  var h = '<div class="card mt16"><div class="card-title"><h2>本次执行结果</h2><div class="row">' + (ap.ok ? '<span class="badge ok">成功 ' + ap.ok + '</span>' : '') + (ap.failed ? '<span class="badge danger">失败 ' + ap.failed + '</span>' : '') + '</div></div>';
  var fails = (ap.results || []).filter(function (x) { return !x.ok; });
  if (!fails.length) {
    h += '<div class="ok-box">全部成功。如果 Jellyfin 里文件名没变，重新扫描一下媒体库即可。</div>';
  } else {
    h += '<ul class="list-clean">';
    fails.slice(0, 12).forEach(function (x) {
      h += '<li><span class="grow">' + esc(x.old_name) + ' → ' + esc(x.new_name) + '</span><span class="badge danger">' + esc(x.message || '失败') + '</span></li>';
    });
    h += '</ul>';
  }
  return h + '</div>';
}
function renameCheckedItems() {
  var r = state.rename;
  if (!r.plan) return [];
  var out = [];
  (r.plan.items || []).forEach(function (it) {
    if (it.status !== 'rename' || r.checked[it.fid] === false) return;
    var name = r.edits[it.fid] !== undefined ? r.edits[it.fid] : it.new_name;
    out.push({ fid: it.fid, dir_fid: it.dir_fid || '', old_name: it.old_name, new_name: name });
  });
  return out;
}
function renameBtnLabel() {
  var n = renameCheckedItems().length;
  return '应用重命名（' + n + '）';
}
function updateRenameButton() {
  var btn = $('rn-apply-btn');
  if (!btn) return;
  var n = renameCheckedItems().length;
  var lab = $('rn-apply-label');
  if (lab) lab.textContent = '应用重命名（' + n + '）';
  btn.disabled = state.rename.applying || n === 0;
}
var rnPreviewTimer = null;
function scheduleRenamePreview() {
  clearTimeout(rnPreviewTimer);
  state.rename.applied = null;
  rnPreviewTimer = setTimeout(function () {
    if (state.rename.fid) loadRenamePreview(true, true);
  }, 650);
}
// loadRenamePreview 生成预览。useForm=true 时使用输入框里的剧名/季；quiet=true 时不显示整页加载态（用于输入时实时刷新）。
function loadRenamePreview(useForm, quiet) {
  var r = state.rename;
  if (!r.fid) return;
  if (useForm) syncRenameForm();
  r.seq = (r.seq || 0) + 1;
  var seq = r.seq;
  if (!quiet) {
    r.loading = true;
    r.error = '';
    r.applying = false;
    if (!useForm) {
      r.checked = {};
      r.edits = {};
    }
    renderApp();
  }
  var season = parseInt(r.season, 10);
  api('POST', '/api/rename/preview', {
    fid: r.fid,
    folder_name: r.folder_name,
    folder_path: r.folder_path,
    series: useForm ? r.series : '',
    season: useForm && !isNaN(season) ? season : 0
  }).then(function (res) {
    if (seq !== r.seq) return; // 丢弃过期的预览结果
    r.loading = false;
    r.error = '';
    r.plan = res.plan;
    r.warning = res.warning || '';
    r.edits = {};
    if (!useForm || !r.series) {
      r.series = res.plan.series || r.folder_name;
    }
    renderApp();
  }).catch(function (err) {
    if (seq !== r.seq) return;
    r.loading = false;
    r.error = err.message;
    renderApp();
  });
}
function syncRenameForm() {
  var el = $('rn-series');
  if (el) state.rename.series = el.value;
  var el2 = $('rn-season');
  if (el2) state.rename.season = el2.value;
}
function confirmRenameApply() {
  var r = state.rename;
  syncRenameForm();
  var items = renameCheckedItems();
  if (!items.length) { toast('没有勾选需要重命名的文件', 'warn'); return; }
  openConfirm({
    title: '确认重命名',
    message: '将对「' + (r.folder_path || r.folder_name) + '」中的 ' + items.length + ' 个文件在夸克网盘直接重命名。确定继续吗？',
    okText: '确定重命名 ' + items.length + ' 个',
    onOk: doRenameApply
  });
}
function doRenameApply() {
  closeModal();
  var r = state.rename;
  var items = renameCheckedItems();
  r.applying = true;
  r.applied = null;
  renderApp();
  api('POST', '/api/rename/apply', { folder_fid: r.fid, folder_path: r.folder_path, folder_name: r.folder_name, series: r.series, items: items }).then(function (res) {
    r.applying = false;
    r.applied = res;
    toast('重命名完成：成功 ' + res.ok + '，失败 ' + res.failed, res.failed ? 'warn' : 'ok');
    loadRenameHistory();
    reloadConfig(false);
    // 用当前结果静默刷新一次预览（applied 结果面板会保留）
    loadRenamePreview(true, true);
  }).catch(function (err) {
    r.applying = false;
    toast('应用失败：' + err.message, 'err');
    renderApp();
  });
}
function loadRenameHistory() {
  return api('GET', '/api/rename/history').then(function (res) {
    state.rename.history = res.batches || [];
    if (state.view === 'files' && state.files.renameOpen && !state.rename.loading) renderApp();
  }).catch(function () {});
}

// ---------------- 刮削 ----------------
var SCRAPE_DEFAULT_COLW = [230, 64, 250, 100, 120, 86, 300];
function scrapeColWidths() {
  try {
    var raw = localStorage.getItem('qs.scrape.colw');
    if (raw) {
      var w = JSON.parse(raw);
      if (Object.prototype.toString.call(w) === '[object Array]' && w.length === SCRAPE_DEFAULT_COLW.length) {
        var ok = w.every(function (x) { return typeof x === 'number' && isFinite(x) && x >= 40 && x <= 900; });
        if (ok) return w.slice();
      }
    }
  } catch (e) {}
  return SCRAPE_DEFAULT_COLW.slice();
}
function scrapeCompare(a, b, key) {
  var r = 0;
  if (key === 'updated_at') r = (a.updated_at || 0) - (b.updated_at || 0);
  else if (key === 'files') r = (a.files || 0) - (b.files || 0);
  else if (key === 'kind') r = String(a.kind || '').localeCompare(String(b.kind || ''));
  else if (key === 'status') {
    var rank = { error: 1, notfound: 2, ambiguous: 3, partial: 4, ok: 5 };
    r = (rank[a.status] || 0) - (rank[b.status] || 0);
  } else if (key === 'match') {
    r = String((a.title || a.query || '') + ' ' + (a.year || '')).localeCompare(String((b.title || b.query || '') + ' ' + (b.year || '')), 'zh-CN', { numeric: true });
  } else {
    r = String(a.key || '').localeCompare(String(b.key || ''), 'zh-CN', { numeric: true });
  }
  if (r === 0) r = String(a.key || '').localeCompare(String(b.key || ''), 'zh-CN', { numeric: true });
  return r;
}
function scrapeTh(label, key, st) {
  var active = st.key === key;
  var mark = active ? (st.dir === 'asc' ? '▲' : '▼') : '↕';
  return '<th class="sortable' + (active ? ' active' : '') + '" data-action="scrape-sort" data-key="' + key + '" title="点击切换升序 / 降序；拖动右边缘调整列宽">' + label + '<span class="sort-mark">' + mark + '</span><span class="col-resizer"></span></th>';
}
function scrapeStatusBadge(st) {
  switch (st) {
    case 'ok': return '<span class="badge ok">完成</span>';
    case 'partial': return '<span class="badge warn">部分完成</span>';
    case 'ambiguous': return '<span class="badge warn">需指定ID</span>';
    case 'notfound': return '<span class="badge warn">未找到</span>';
    case 'error': return '<span class="badge danger">失败</span>';
  }
  return '<span class="badge muted">' + esc(st || '—') + '</span>';
}
function pageScrape() {
  var sc = state.scrape;
  var h = [];
  h.push('<div class="page-head"><div><h1>刮削</h1><p class="sub">仅使用 TMDB 免费 API，为已生成的 STRM 目录补齐缺失的 NFO 与图片。只补缺、不覆盖已有文件；清理也只删除本程序生成的文件。</p></div>' +
    '<div class="head-actions">' +
    (sc.items.length ? '<button class="btn ghost" data-action="scrape-cleanup-all"' + (sc.running ? ' disabled' : '') + '>' + icon('trash') + '清理全部</button>' : '') +
    '<button class="btn primary" data-action="scrape-run"' + (sc.running || !sc.keySet ? ' disabled' : '') + '>' + (sc.running ? '<span class="spin"></span>刮削中…' : icon('scrape') + '开始刮削') + '</button>' +
    '</div></div>');
  if (!sc.loaded) {
    h.push('<div class="card"><div class="loading-line"><span class="spin"></span>正在读取刮削状态…</div></div>');
    return h.join('');
  }
  if (sc.error) {
    h.push('<div class="card"><div class="err-box">' + esc(sc.error) + '</div><div class="mt12"><button class="btn ghost sm" data-action="scrape-reload">重试</button></div></div>');
    return h.join('');
  }
  if (!sc.keySet) {
    h.push('<div class="card notice-compact"><div class="notice-head"><h2>尚未配置 TMDB API Key</h2><span class="badge muted">需要配置</span></div>' +
      '<div class="notice-body"><p class="hint">刮削需要免费申请一个 TMDB API Key（v3 auth）并在「设置 → 自动刮削」中填写；不填则无法刮削，STRM 生成与播放不受影响。</p>' +
      '<button class="btn primary sm" data-action="nav" data-id="settings">' + icon('gear') + '去设置</button></div></div>');
  } else if (!sc.enabled) {
    h.push('<div class="card notice-compact"><div class="notice-head"><h2>自动刮削未开启</h2><span class="badge muted">默认关闭</span></div>' +
      '<div class="notice-body"><p class="hint">自动刮削已关闭：生成 STRM 后不会自动补齐元数据；手动刮削不受影响，可随时点右上角「开始刮削」或在网盘目录行点「刮削」。可在「设置 → 自动刮削」中开启。</p>' +
      '<button class="btn primary sm" data-action="nav" data-id="settings">' + icon('gear') + '去设置</button></div></div>');
  }
  if (sc.running) {
    h.push('<div class="card mt16"><div class="loading-line"><span class="spin"></span>正在刮削…（仅写入缺失的 NFO 与图片，完成后自动刷新）</div></div>');
  }
  if (!sc.items.length) {
    if (!sc.running) h.push('<div class="card mt16"><div class="empty"><div class="big">还没有刮削记录</div>先到「媒体库」生成 STRM，然后点右上角「开始刮削」。</div></div>');
    return h.join('');
  }
  var st = sc.sort || { key: 'updated_at', dir: 'desc' };
  var items = (sc.items || []).slice().sort(function (a, b) {
    var r = scrapeCompare(a, b, st.key);
    return st.dir === 'asc' ? r : -r;
  });
  var colw = scrapeColWidths();
  state.scrape.colw = colw;
  var totalW = colw.reduce(function (s, x) { return s + x; }, 0);
  h.push('<div class="card mt16"><div class="card-title"><h2>刮削结果 · ' + items.length + ' 个目录</h2>' +
    '<div style="display:flex;align-items:center;gap:10px"><span class="hint">点击目录行可展开 / 收起详情；拖动表头右边缘可调列宽</span>' +
    '<button class="btn ghost sm" data-action="scrape-records-clear"' + (sc.running ? ' disabled' : '') + ' title="只清除列表中的刮削记录，不删除已写入的 NFO 与图片">' + icon('trash') + '清除</button></div></div>');
  h.push('<div class="table-wrap scrape-scroll"><table class="table scrape-table" style="width:' + totalW + 'px"><colgroup>' +
    colw.map(function (w) { return '<col style="width:' + w + 'px">'; }).join('') + '</colgroup><thead><tr>' +
    scrapeTh('目录', 'key', st) + scrapeTh('类型', 'kind', st) + scrapeTh('匹配', 'match', st) + scrapeTh('状态', 'status', st) +
    scrapeTh('修改时间', 'updated_at', st) + scrapeTh('生成文件', 'files', st) +
    '<th style="text-align:right">操作<span class="col-resizer"></span></th></tr></thead><tbody>');
  items.forEach(function (it) {
    var open = !!(sc.expanded && sc.expanded[it.key]);
    var kindText = it.kind === 'tv' ? '剧集' : '电影';
    var match = '';
    if (it.title) match += '<div><strong>' + esc(it.title) + '</strong>' + (it.year ? ' <span class="muted small">(' + esc(it.year) + ')</span>' : '') + '</div>';
    if (it.matched_id) match += '<div class="muted small">TMDB #' + it.matched_id + (it.manual_id ? ' · <span class="badge info">手动指定</span>' : '') + '</div>';
    else if (it.query) match += '<div class="muted small">搜索名：' + esc(it.query) + '</div>';
    if (!it.matched_id && it.manual_id) match += '<div class="muted small">指定 ID：#' + it.manual_id + '</div>';
    if (!match) match = '<span class="muted">—</span>';
    h.push('<tr class="scrape-row' + (open ? ' scrape-open' : '') + '" data-action="scrape-toggle" data-key="' + esc(it.key) + '">' +
      '<td><div class="scrape-dir"><div><strong>' + esc(String(it.key).split('/').pop()) + '</strong><div class="muted small">' + esc(it.key) + '</div></div></div></td>' +
      '<td><span class="badge info">' + kindText + '</span></td>' +
      '<td>' + match + '</td>' +
      '<td>' + scrapeStatusBadge(it.status) + '</td>' +
      '<td class="nowrap muted small">' + (it.updated_at ? fmtTime(it.updated_at) : '—') + '</td>' +
      '<td class="nowrap">' + (it.files ? '<span class="badge ok">' + it.files + ' 个</span>' : '<span class="muted small">0</span>') + '</td>' +
      '<td><div class="t-actions">' +
        '<button class="btn ghost sm" data-action="scrape-match-open" data-key="' + esc(it.key) + '"' + (sc.running ? ' disabled' : '') + '>' + icon('edit') + '指定ID</button>' +
        '<button class="btn primary sm" data-action="scrape-refresh" data-key="' + esc(it.key) + '"' + (sc.running ? ' disabled' : '') + '>' + icon('refresh') + '重新刮削</button>' +
        (it.files ? '<button class="btn ghost sm" data-action="scrape-cleanup" data-key="' + esc(it.key) + '"' + (sc.running ? ' disabled' : '') + '>' + icon('trash') + '清理</button>' : '') +
      '</div></td></tr>');
    if (open) {
      h.push('<tr class="scrape-detail"><td colspan="7"><div class="scrape-detail-grid">' +
        '<div><span class="k">完整路径</span><code>' + esc(it.key) + '</code></div>' +
        '<div><span class="k">搜索名</span><span>' + (it.query ? esc(it.query) : '—') + '</span></div>' +
        '<div><span class="k">匹配方式</span><span>' + (it.manual_id ? '手动指定 TMDB #' + it.manual_id : '自动匹配') + '</span></div>' +
        '<div><span class="k">最近更新</span><span>' + (it.updated_at ? fmtTime(it.updated_at) : '—') + '</span></div>' +
        '</div>' +
        (it.message ? '<div class="scrape-detail-msg"><span class="k">说明</span><span>' + esc(it.message) + '</span></div>' : '') +
        '</td></tr>');
    }
  });
  h.push('</tbody></table></div>');
  h.push('<div class="hint mt12">匹配不准时点「指定ID」：到 themoviedb.org 搜索作品，页面地址里的数字（如 /movie/1368337）就是 TMDB ID；填 0 表示恢复自动匹配。修改后会先删除本程序之前为该目录生成的文件，再按新 ID 重新刮削（你或 TMM 生成的文件不受影响）。</div>');
  h.push('</div>');
  h.push('<div class="card mt16"><div class="card-title"><h2>写入内容说明</h2><span class="hint">与 TMM（TMDB 数据源）的差异</span></div><ul class="list-clean">' +
    '<li><span class="grow">剧集：tvshow.nfo、海报/背景/clearlogo/季海报，每集 NFO 与剧照</span><span class="badge ok">已支持</span></li>' +
    '<li><span class="grow">电影：<code>片名.nfo</code>、<code>片名-poster.jpg</code>、<code>片名-fanart.jpg</code>、<code>片名-clearlogo.png</code></span><span class="badge ok">已支持</span></li>' +
    '<li><span class="grow">演员头像写在 NFO 里为 TMDB 远程地址，由 Jellyfin 自行拉取（与 TMM 一致）</span><span class="badge ok">已支持</span></li>' +
    '<li><span class="grow">评分：取 TMDB 评分；IMDb 评分（TMM 自带评分库）TMDB 免费 API 无法提供</span><span class="badge muted">差异</span></li>' +
    '</ul></div>');
  return h.join('');
}
function loadScrape(silent) {
  var sc = state.scrape;
  clearTimeout(sc.timer);
  if (!silent) { sc.loading = true; sc.error = ''; if (state.view === 'scrape') renderApp(); }
  return api('GET', '/api/scrape').then(function (res) {
    sc.loaded = true; sc.loading = false; sc.error = '';
    sc.running = !!res.running; sc.enabled = !!res.enabled; sc.keySet = !!res.key_set; sc.proxy = res.proxy || '';
    sc.items = res.items || [];
    if (state.view === 'scrape') renderApp();
    if (sc.running) sc.timer = setTimeout(function () { loadScrape(true); }, 2000);
  }).catch(function (err) {
    sc.loaded = true; sc.loading = false; sc.error = err.message;
    if (state.view === 'scrape') renderApp();
  });
}
function scrapItemByKey(key) {
  var found = null;
  (state.scrape.items || []).forEach(function (it) { if (it.key === key) found = it; });
  return found;
}
function openScrapeMatch(key) {
  var it = scrapItemByKey(key) || { key: key };
  var cur = it.matched_id ? ('当前匹配：' + (it.title || '') + (it.year ? ' (' + it.year + ')' : '') + ' · TMDB #' + it.matched_id) : '当前尚未匹配';
  $('modal-root').innerHTML =
    '<div class="modal-mask" data-action="modal-mask"><div class="modal" style="max-width:480px">' +
      '<div class="modal-head"><h3>指定 ID</h3><button class="x-btn" data-action="modal-close">' + icon('x') + '</button></div>' +
      '<div class="modal-body">' +
        '<div class="field"><label>目录</label><div class="muted" style="word-break:break-all">' + esc(key) + '</div></div>' +
        '<div class="hint mt8">' + esc(cur) + '</div>' +
        '<div class="field mt12"><label>TMDB ID（填 0 恢复自动匹配）</label><input class="input" id="sm-id" type="number" min="0" step="1" value="' + esc(it.manual_id || it.matched_id || '') + '" placeholder="例如 1368337" autocomplete="off"></div>' +
        '<div class="hint mt8">到 themoviedb.org 搜索作品，页面地址里的数字（如 /movie/1368337）或链接中的数字就是 TMDB ID。保存后会删除本程序此前为该目录生成的元数据并按新 ID 重新刮削；已有文件（如 TMM 生成的）不会被覆盖。</div>' +
      '</div>' +
      '<div class="modal-foot"><button class="btn ghost" data-action="modal-close">取消</button><button class="btn primary" data-action="scrape-match-save" data-key="' + esc(key) + '">保存并重新刮削</button></div>' +
    '</div></div>';
  setTimeout(function () { var el = $('sm-id'); if (el) { el.focus(); el.select(); } }, 40);
}

// ---------------- 设置 ----------------
function pageSettings() {
  var c = state.config || {};
  var acct = c.account || null;
  var ok = c.cookie_set && acct && acct.ok;
  var s = state.settings;
  var h = [];
  h.push('<div class="settings-page">');
  h.push('<div class="page-head"><div><h1>设置</h1><p class="sub">夸克账号、STRM 输出目录、刮削与 Jellyfin 联动。</p></div></div>');

  // 夸克账号
  h.push('<section class="card set-card"><div class="card-title"><div class="set-title"><h2>夸克账号</h2>' +
    (ok ? '<span class="badge ok">已连接 · ' + esc(acct.nickname) + '</span>' : (c.cookie_set ? '<span class="badge danger">登录可能已失效</span>' : '<span class="badge muted">未连接</span>')) +
    '</div><div class="row"><button class="btn ghost sm" data-action="check-account">' + icon('refresh') + '检查账号</button><button class="btn ghost sm" data-action="qr-open">' + icon('shield') + '扫码登录（实验性）</button></div></div>');
  h.push('<div class="field"><label>夸克 Cookie</label><textarea class="textarea" id="cookie-input" placeholder="粘贴以 __pus= 开头的完整 Cookie，例如：__pus=xxx; __puus=xxx; __kps=xxx; __uid=xxx; ...">' + esc(s.cookieDraft || '') + '</textarea>' +
    '<div class="hint">保存前会先向夸克验证，有效后加密保存在本机数据目录；程序会自动保存轮换后的登录凭据（__puus）并定时保活，改过夸克密码或退出登录导致失效时重新粘贴一次即可。</div></div>');
  h.push('<div class="set-foot"><details class="help set-help"><summary>怎么获取 Cookie？（电脑浏览器，1 分钟）</summary><ol>' +
    '<li>用 Chrome / Edge 打开 <code>https://pan.quark.cn</code> 并登录（建议扫码登录网页版）</li>' +
    '<li>按 <code>F12</code> 打开开发者工具，切到 <code>Network（网络）</code> 面板</li>' +
    '<li>刷新页面，在请求列表里点任意一个发往 <code>quark.cn</code> 的请求</li>' +
    '<li>在右侧 <code>Request Headers（请求标头）</code> 找到 <code>cookie:</code>，复制整行的值（不含 “cookie:” 本身）</li>' +
    '<li>粘贴到上面的输入框，点「保存并验证」</li>' +
    '</ol></details><button class="btn primary" id="save-cookie-btn" data-action="save-cookie">' + icon('key') + '保存并验证</button></div>');
  h.push('</section>');

  // 播放设置
  h.push('<section class="card set-card"><div class="card-title"><div class="set-title"><h2>播放与同步</h2><span class="hint">写入 .strm 的规则</span></div></div>');
  h.push('<div class="set-grid">');
  h.push('<div class="field"><label>基础地址（写入 .strm 的访问地址）</label><input class="input" id="set-base" value="' + esc(s.base) + '" placeholder="http://192.168.1.10:28090"><div class="hint">必须是 Jellyfin 服务器能访问到的 QuarkStrm 地址（局域网 IP + 端口）；留空时首次生成按当前访问地址自动填写。</div></div>');
  h.push('<div class="field"><label>STRM 输出目录</label><input class="input" id="set-strm" value="' + esc(s.strmDir) + '" placeholder="/vol1/1000/media/strm"><div class="hint">QuarkStrm 进程（或容器）内可写的<b>绝对路径</b>。Docker 部署先在 compose 把 NAS 目录挂进容器（如 <code>/vol1/1000/media/strm:/media/strm</code>），这里填容器内路径（如 <code>/media/strm</code>），并让 Jellyfin 指向同一目录；修改后需重新生成。</div></div>');
  h.push('<div class="field span-2"><label>播放方式</label><div class="radio-cards">' +
    '<label class="radio-card ' + (s.play_mode === 'proxy' ? 'on' : '') + '"><input type="radio" name="play_mode" value="proxy"' + (s.play_mode === 'proxy' ? ' checked' : '') + '><div><div class="t">服务端代理（推荐）</div><div class="d">QuarkStrm 从夸克取流再转发给 Jellyfin，不需要 VIP、兼容性最好；流量经过本机上下行，内置分块新连接加速。</div></div></label>' +
    '<label class="radio-card ' + (s.play_mode === 'redirect' ? 'on' : '') + '"><input type="radio" name="play_mode" value="redirect"' + (s.play_mode === 'redirect' ? ' checked' : '') + '><div><div class="t">302 直连</div><div class="d">服务端 302 重定向到夸克 CDN，由播放器直接取流，不占本机带宽；适合有夸克 SVIP 且播放器能跟随直链的客户端，CDN 校验 Cookie/UA 可能 403。</div></div></label>' +
    '</div></div>');
  h.push('<div class="field"><label>自动生成间隔（分钟，0 为关闭）</label><input class="input" id="set-interval" type="number" min="0" max="1440" value="' + esc(s.interval) + '"><div class="hint">后台定时重新生成已启用的媒体库，同步夸克里的新增/删除视频（只读网盘，不会改动夸克文件）；填 0 关闭，仍可随时手动点「生成STRM」。</div></div>');
  h.push('<div class="field"><label>Jellyfin 地址</label><input class="input" id="set-jellyfin-url" value="' + esc(s.jellyfinUrl) + '" placeholder="http://192.168.6.4:18096"><div class="hint">Jellyfin 服务端地址，需能从 QuarkStrm（或容器）访问。</div></div>');
  h.push('<div class="field"><label>Jellyfin API Key</label><div class="input-row"><input class="input" id="set-jellyfin-key" type="password" autocomplete="off" value="' + esc(s.jellyfinKeyDraft || '') + '" placeholder="' + (c.jellyfin_key_set ? '已保存（留空保持不变）' : 'Jellyfin 后台 → 控制台 → API 密钥 → 新建') + '">' +
    (c.jellyfin_key_set ? '<button class="btn ghost sm" data-action="jellyfin-clear-key">' + icon('trash') + '清除</button>' : '') + '</div><div class="hint">用于调用 Jellyfin 刷新媒体库接口；Key 只保存在本机 data/config.json。</div></div>');
  h.push('<div class="field"><label>刮削后自动扫盘</label><label class="check-tile"><input type="checkbox" id="set-jellyfin-notify"' + (s.jellyfinNotify ? ' checked' : '') + '><div><div class="t">刮削任务完成后通知 Jellyfin 自动扫盘</div><div class="d">全部任务结束后调用一次 Jellyfin「刷新媒体库」；批量刮削等所有勾选目录都完成后只通知一次。需先填写地址与 API Key。</div></div></label></div>');
  h.push('</div>');
  h.push('<div class="set-foot end"><span class="hint">本卡片单独保存，不影响自动刮削设置。</span><button class="btn primary" id="save-settings-btn" data-action="save-settings">保存设置</button></div>');
  h.push('</section>');

  // 自动刮削
  h.push('<section class="card set-card"><div class="card-title"><div class="set-title"><h2>自动刮削</h2>' +
    (c.scrape_enabled ? '<span class="badge ok">已开启</span>' : '<span class="badge muted">已关闭</span>') +
    '</div></div>');
  h.push('<label class="check-row"><input type="checkbox" id="set-scrape-enabled"' + (s.scrapeEnabled ? ' checked' : '') + '><div><div class="t">生成 STRM 后自动刮削缺失的元数据</div><div class="d">只补缺，不覆盖 TMM / 手工文件。这里只控制是否随生成自动执行；刮削功能始终可用，关闭时仍可在「刮削」页或网盘目录行手动刮削。</div></div></label>');
  h.push('<div class="set-grid mt12">');
  h.push('<div class="field"><label>TMDB API Key（v3 auth）</label><div class="input-row"><input class="input" id="set-scrape-key" type="password" autocomplete="off" value="' + esc(s.scrapeKeyDraft || '') + '" placeholder="' + (c.scrape_key_set ? '已保存（留空保持不变）' : '粘贴免费申请的 TMDB API Key') + '">' +
    (c.scrape_key_set ? '<button class="btn ghost sm" data-action="scrape-clear-key">' + icon('trash') + '清除</button>' : '') + '</div><div class="hint">到 themoviedb.org 免费注册 → 账号设置 → API → 复制 <b>API Key (v3 auth)</b>；只保存在本机 data/config.json。</div></div>');
  h.push('<div class="field"><label>刮削代理（可留空）</label><input class="input" id="set-scrape-proxy" value="' + esc(s.scrapeProxy) + '" placeholder="http://192.168.6.4:7890"><div class="hint">国内网络直连 api.themoviedb.org 通常超时，请填可访问 TMDB 的 HTTP / SOCKS5 代理；留空则用进程环境变量 HTTPS_PROXY。代理不通不影响 STRM 生成与播放。</div></div>');
  h.push('</div>');
  h.push('<div class="set-foot end"><span class="hint">仅使用 TMDB 免费 API，评分取 TMDB；已有 NFO/图片不覆盖；同名多候选在「刮削」页指定 ID。</span><button class="btn primary" id="save-scrape-btn" data-action="save-scrape">' + icon('key') + '保存自动刮削设置</button></div>');
  h.push('</section>');

  // 关于
  h.push('<section class="card set-card set-about"><div class="card-title"><div class="set-title"><h2>关于 QuarkStrm</h2><span class="badge info">v' + esc(c.version || '') + '</span></div></div>' +
    '<div class="set-grid"><div class="kv"><span class="k">数据目录</span><code class="grow">' + esc(c.data_dir || '') + '</code></div>' +
    '<div class="kv"><span class="k">STRM 目录</span><code class="grow">' + esc(c.strm_dir || '') + '</code></div></div>' +
    '<p class="hint mt8">夸克版 faststrm：夸克网盘 → STRM → Jellyfin，单二进制、零第三方依赖、小而美。播放与重命名依赖夸克网页端接口（非官方开放 API），可能随官方调整而变化；请遵守夸克服务条款，仅用于个人学习与自用。</p></section>');
  h.push('</div>');
  return h.join('');
}

function saveCookie() {
  var ta = $('cookie-input');
  if (!ta) return;
  var val = ta.value.trim();
  if (!val) { toast('请先粘贴 Cookie', 'warn'); return; }
  var btn = $('save-cookie-btn');
  btn.disabled = true;
  btn.innerHTML = '<span class="spin"></span> 验证中…';
  api('POST', '/api/account/cookie', { cookie: val }).then(function (res) {
    state.settings.cookieDraft = '';
    toast('Cookie 已保存，夸克账号：' + (res.account && res.account.nickname ? res.account.nickname : '已连接'), 'ok');
    return reloadConfig();
  }).catch(function (err) {
    toast(err.message, 'err');
    btn.disabled = false;
    btn.innerHTML = icon('key') + '保存并验证';
  });
}
function clearScrapeKey() {
  openConfirm({
    title: '清除 TMDB API Key',
    message: '清除后自动刮削将停止，且无法再手动刮削；已写入的 NFO 与图片不受影响。确定清除吗？',
    okText: '清除',
    danger: true,
    onOk: function () {
      api('PUT', '/api/config', { scrape_clear_key: true }).then(function (cfg) {
        state.config = cfg;
        state.settings.scrapeKeyDraft = '';
        syncSettingsFromConfig();
        toast('已清除 TMDB API Key', 'ok');
        renderApp();
      }).catch(function (err) { toast(err.message, 'err'); });
    }
  });
}
function clearJellyfinKey() {
  openConfirm({
    title: '清除 Jellyfin API Key',
    message: '清除后将关闭「刮削后通知 Jellyfin 扫盘」，不再自动通知 Jellyfin 刷新媒体库。确定清除吗？',
    okText: '清除',
    danger: true,
    onOk: function () {
      api('PUT', '/api/config', { jellyfin_clear_key: true }).then(function (cfg) {
        state.config = cfg;
        state.settings.jellyfinKeyDraft = '';
        syncSettingsFromConfig();
        toast('已清除 Jellyfin API Key', 'ok');
        renderApp();
      }).catch(function (err) { toast(err.message, 'err'); });
    }
  });
}
function saveScrapeSettings() {
  var enabled = !!($('set-scrape-enabled') && $('set-scrape-enabled').checked);
  var apiKey = (($('set-scrape-key') || {}).value || '').trim();
  var proxy = (($('set-scrape-proxy') || {}).value || '').trim();
  var c = state.config || {};
  var keySet = !!c.scrape_key_set;
  if (enabled && !keySet && !apiKey) { toast('开启自动刮削前请先填写 TMDB API Key', 'warn'); return; }
  var payload = { scrape_enabled: enabled, scrape_proxy: proxy };
  if (apiKey) payload.scrape_api_key = apiKey;
  var btn = $('save-scrape-btn');
  if (btn) { btn.disabled = true; btn.innerHTML = '<span class="spin"></span> 保存中…'; }
  api('PUT', '/api/config', payload).then(function (cfg) {
    state.config = cfg;
    state.settings.scrapeKeyDraft = '';
    syncSettingsFromConfig();
    state.scrape.loaded = false;
    toast('自动刮削设置已保存', 'ok');
    renderApp();
  }).catch(function (err) {
    toast(err.message, 'err');
    if (btn) { btn.disabled = false; btn.innerHTML = icon('key') + '保存自动刮削设置'; }
  });
}
function saveSettings() {
  var base = ($('set-base') || {}).value || '';
  var interval = parseInt(($('set-interval') || {}).value, 10);
  var strmDir = (($('set-strm') || {}).value || '').trim();
  if (isNaN(interval) || interval < 0) interval = 0;
  var oldDir = (state.config && state.config.strm_dir) || '';
  var dirChanged = strmDir !== '' && strmDir !== oldDir;
  var jfUrl = (($('set-jellyfin-url') || {}).value || '').trim();
  var jfKey = (($('set-jellyfin-key') || {}).value || '').trim();
  var jfNotify = !!($('set-jellyfin-notify') && $('set-jellyfin-notify').checked);
  var jfKeySet = !!(state.config && state.config.jellyfin_key_set);
  if (jfNotify && (!jfUrl || (!jfKeySet && !jfKey))) { toast('开启通知 Jellyfin 扫盘前请先填写 Jellyfin 地址和 API Key', 'warn'); return; }
  // 只提交本卡片的字段：后端按字段部分更新，不会影响自动刮削等其它配置
  var payload = { public_base_url: base, play_mode: state.settings.play_mode, scan_interval_min: interval, jellyfin_url: jfUrl, jellyfin_notify: jfNotify };
  if (strmDir !== '') payload.strm_dir = strmDir;
  if (jfKey) payload.jellyfin_api_key = jfKey;
  state.settings.base = base;
  state.settings.strmDir = strmDir;
  state.settings.interval = String(interval);
  state.settings.jellyfinUrl = jfUrl;
  state.settings.jellyfinNotify = jfNotify;
  var btn = $('save-settings-btn');
  if (btn) { btn.disabled = true; btn.innerHTML = '<span class="spin"></span> 保存中…'; }
  api('PUT', '/api/config', payload).then(function (cfg) {
    state.config = cfg;
    state.settings.jellyfinKeyDraft = '';
    syncSettingsFromConfig();
    if (dirChanged) toast('设置已保存。STRM 输出目录已更换，请到「媒体库」点「生成STRM」在新目录重新生成', 'ok');
    else toast('设置已保存', 'ok');
    renderApp();
  }).catch(function (err) {
    toast(err.message, 'err');
    renderApp();
  });
}

// ---------------- 扫码登录弹窗 ----------------
function makeQrSvg(text) {
  for (var t = 1; t <= 40; t++) {
    try {
      var q = qrcode(t, 'M');
      q.addData(text);
      q.make();
      return q.createSvgTag({ cellSize: 4, margin: 0 });
    } catch (e) { /* 容量不够，换更大的版本 */ }
  }
  return '';
}
function openQrModal() {
  state.qr = { open: true, loading: true, token: '', url: '', status: 'loading', message: '正在获取二维码…' };
  renderQrModal();
  api('POST', '/api/account/qr').then(function (res) {
    if (!state.qr || !state.qr.open) return;
    state.qr.loading = false;
    state.qr.token = res.token;
    state.qr.url = res.url;
    state.qr.status = 'waiting';
    state.qr.message = '请用手机夸克 App 扫码，并在手机上确认登录';
    renderQrModal();
    scheduleQrPoll();
  }).catch(function (err) {
    if (!state.qr) return;
    state.qr.loading = false;
    state.qr.status = 'error';
    state.qr.message = err.message;
    renderQrModal();
  });
}
function scheduleQrPoll() {
  clearTimeout(qrTimer);
  qrTimer = setTimeout(pollQr, 2000);
}
function pollQr() {
  var q = state.qr;
  if (!q || !q.open || q.status !== 'waiting') return;
  api('GET', '/api/account/qr/poll?token=' + encodeURIComponent(q.token)).then(function (res) {
    if (!state.qr || !state.qr.open) return;
    if (res.status === 'ok') {
      state.qr.status = 'ok';
      state.qr.message = res.message || '登录成功';
      renderQrModal();
      toast('夸克账号登录成功', 'ok');
      setTimeout(function () { if (state.qr && state.qr.status === 'ok') { closeModal(); renderApp(); } }, 700);
      reloadConfig();
    } else if (res.status === 'waiting') {
      state.qr.message = res.message && res.message !== 'ok' && res.message !== 'waiting' ? res.message : '等待扫码…';
      renderQrModal();
      scheduleQrPoll();
    } else {
      state.qr.status = res.status || 'error';
      state.qr.message = res.message || '二维码已失效';
      renderQrModal();
    }
  }).catch(function () {
    if (!state.qr || !state.qr.open) return;
    state.qr.message = '网络波动，重试中…';
    renderQrModal();
    scheduleQrPoll();
  });
}
function renderQrModal() {
  var q = state.qr;
  if (!q || !q.open) { $('modal-root').innerHTML = ''; return; }
  var body = '';
  if (q.loading) {
    body = '<div class="loading-line" style="justify-content:center"><span class="spin"></span>正在获取二维码…</div>';
  } else if (q.url) {
    body = '<div class="qr-box"><div class="qr-frame">' + (q.status === 'waiting' || q.status === 'ok' ? makeQrSvg(q.url) : '<span class="muted small">二维码已失效</span>') + '</div>' +
      '<div class="qr-state">' + (q.status === 'waiting' ? '<span class="spin"></span> ' : '') + esc(q.message) + '</div></div>';
  } else {
    body = '<div class="err-box">' + esc(q.message) + '</div>';
  }
  $('modal-root').innerHTML =
    '<div class="modal-mask" data-action="modal-mask"><div class="modal" style="max-width:400px">' +
      '<div class="modal-head"><h3>扫码登录夸克</h3><button class="x-btn" data-action="modal-close">' + icon('x') + '</button></div>' +
      '<div class="modal-body">' + body + '</div>' +
      '<div class="modal-foot"><button class="btn ghost" data-action="qr-refresh">' + icon('refresh') + '刷新二维码</button><button class="btn ghost" data-action="modal-close">关闭</button></div>' +
    '</div></div>';
}

// ---------------- 媒体库拖动排序 ----------------
function clearDropMarks() {
  Array.prototype.forEach.call(document.querySelectorAll('.drop-before,.drop-after'), function (el) {
    el.classList.remove('drop-before', 'drop-after');
  });
}
function clearDragMarks() {
  clearDropMarks();
  Array.prototype.forEach.call(document.querySelectorAll('.dragging'), function (el) {
    el.classList.remove('dragging');
  });
}
function libDragRow(ev) {
  var t = ev.target;
  if (!t || !t.closest) return null;
  return t.closest('.lib-row[data-lib-id],.lib-card[data-lib-id]');
}
document.addEventListener('dragstart', function (ev) {
  var h = ev.target && ev.target.closest ? ev.target.closest('[data-drag-lib]') : null;
  if (!h) return;
  state.dragLibId = h.getAttribute('data-drag-lib');
  var row = h.closest('.lib-row[data-lib-id],.lib-card[data-lib-id]');
  if (row) row.classList.add('dragging');
  document.body.classList.add('lib-dragging');
  if (ev.dataTransfer) {
    ev.dataTransfer.effectAllowed = 'move';
    try { ev.dataTransfer.setData('text/plain', state.dragLibId); } catch (e) {}
    try { ev.dataTransfer.setDragImage(row || h, 16, 16); } catch (e) {}
  }
});
document.addEventListener('dragover', function (ev) {
  if (!state.dragLibId) return;
  var row = libDragRow(ev);
  if (!row) return;
  if (row.getAttribute('data-lib-id') === state.dragLibId) { clearDropMarks(); return; }
  ev.preventDefault();
  if (ev.dataTransfer) ev.dataTransfer.dropEffect = 'move';
  var r = row.getBoundingClientRect();
  var after = ev.clientY > r.top + r.height / 2;
  clearDropMarks();
  row.classList.add(after ? 'drop-after' : 'drop-before');
});
document.addEventListener('drop', function (ev) {
  if (!state.dragLibId) return;
  var row = libDragRow(ev);
  if (!row) return;
  ev.preventDefault();
  var dragId = state.dragLibId;
  var targetId = row.getAttribute('data-lib-id');
  var after = row.classList.contains('drop-after');
  clearDragMarks();
  state.dragLibId = null;
  document.body.classList.remove('lib-dragging');
  if (dragId === targetId) return;
  var libs = ((state.config && state.config.libraries) || []).slice();
  var from = -1;
  libs.forEach(function (l, i) { if (l.id === dragId) from = i; });
  if (from < 0) return;
  var moved = libs.splice(from, 1)[0];
  var to = -1;
  libs.forEach(function (l, i) { if (l.id === targetId) to = i; });
  if (to < 0) return;
  if (after) to += 1;
  libs.splice(to, 0, moved);
  var oldIds = ((state.config && state.config.libraries) || []).map(function (l) { return l.id; }).join(',');
  var newIds = libs.map(function (l) { return l.id; }).join(',');
  if (oldIds === newIds) return;
  state.config.libraries = libs;
  renderApp();
  saveLibOrder(libs.map(function (l) { return l.id; }));
});
document.addEventListener('dragend', function () {
  clearDragMarks();
  state.dragLibId = null;
  document.body.classList.remove('lib-dragging');
});

// ---------------- 事件 ----------------
// 刮削结果表格列宽拖拽（列宽保存在 localStorage，刷新后保持）
var colResize = null;
var suppressClick = false;
document.addEventListener('mousedown', function (e) {
  var h = e.target.closest && e.target.closest('.col-resizer');
  if (!h) return;
  var th = h.closest('th');
  var table = h.closest('table');
  if (!th || !table || !th.parentElement) return;
  var ths = Array.prototype.slice.call(th.parentElement.children);
  var cols = table.querySelectorAll('colgroup col');
  if (cols.length !== ths.length) return;
  e.preventDefault();
  e.stopPropagation();
  var widths = [];
  for (var i = 0; i < cols.length; i++) widths.push(parseFloat(cols[i].style.width) || ths[i].getBoundingClientRect().width || 80);
  colResize = { idx: ths.indexOf(th), table: table, cols: cols, widths: widths, startX: e.clientX, live: null };
  document.body.classList.add('col-resizing');
});
document.addEventListener('mousemove', function (e) {
  if (!colResize) return;
  var live = colResize.widths.slice();
  live[colResize.idx] = Math.max(48, Math.round(colResize.widths[colResize.idx] + (e.clientX - colResize.startX)));
  var total = 0;
  for (var i = 0; i < live.length; i++) {
    colResize.cols[i].style.width = live[i] + 'px';
    total += live[i];
  }
  colResize.table.style.width = total + 'px';
  colResize.live = live;
});
document.addEventListener('mouseup', function () {
  if (!colResize) return;
  var live = colResize.live;
  if (live) {
    state.scrape.colw = live.slice();
    try { localStorage.setItem('qs.scrape.colw', JSON.stringify(live)); } catch (err) {}
  }
  colResize = null;
  document.body.classList.remove('col-resizing');
  suppressClick = true;
  setTimeout(function () { suppressClick = false; }, 0);
});
document.addEventListener('click', function (e) {
  if (suppressClick) {
    suppressClick = false;
    e.preventDefault();
    e.stopPropagation();
    return;
  }
  var el = e.target.closest('[data-action]');
  if (!el) return;
  var a = el.getAttribute('data-action');
  var id = el.getAttribute('data-id') || '';
  if (a === 'nav') {
    e.preventDefault();
    if (state.view !== id) location.hash = '#/' + id;
    return;
  }
  handleAction(a, id, el, e);
});

// enterDir 进入网盘子目录（行内点击与右键菜单共用）。
function enterDir(fid, name) {
  resetRenamePanelState();
  state.files.stack.push({ fid: fid, name: name });
  state.files.entries = [];
  loadFiles(fid);
}

// runScrapeAction 发起一次刮削类 POST（开始 / 重新刮削 / 指定 ID），统一处理按钮忙碌态与完成后刷新。
function runScrapeAction(btn, path, body, okMsg, afterOk) {
  var idle = btn ? btn.innerHTML : '';
  if (btn) { btn.disabled = true; btn.innerHTML = '<span class="spin"></span>刮削中…'; }
  api('POST', path, body).then(function () {
    if (afterOk) afterOk();
    state.scrape.running = true;
    toast(okMsg, 'ok');
    renderApp();
    loadScrape(true);
  }).catch(function (err) {
    toast(err.message, 'err');
    if (btn) { btn.disabled = false; btn.innerHTML = idle; }
    renderApp();
    loadScrape(true);
  });
}

function handleAction(a, id, el, ev) {
  closeCtxMenu();
  switch (a) {
    case 'refresh-overview':
      reloadConfig().then(function () { toast('已刷新', 'ok'); });
      break;
    case 'copy-strm-dir':
      copyText((state.config && state.config.strm_dir) || '');
      break;
    case 'scan-all':
      scanAll();
      break;
    case 'scan-lib':
      scanOne(id, el);
      break;
    case 'scan-lib-force': {
      var libF = findLib(function (l) { return l.id === id; });
      openConfirm({
        title: '强制清理多余的 STRM',
        message: '将对「' + (libF ? libF.name : '') + '」按夸克网盘当前内容强制清理 .strm（只删除本地 .strm 文件，不会动夸克网盘里的文件）。确定继续吗？',
        okText: '强制清理',
        danger: true,
        onOk: function () { scanOne(id, null, true); }
      });
      break;
    }
    case 'open-picker':
      openPicker();
      break;
    case 'open-lib-folder':
      enterLibraryFolder(id);
      break;
    case 'picker-enter': {
      var fid = el.getAttribute('data-fid');
      var name = el.getAttribute('data-name');
      state.picker.trail.push({ fid: fid, name: name });
      pickerLoad(fid);
      break;
    }
    case 'picker-crumb': {
      var idx = parseInt(el.getAttribute('data-idx'), 10);
      state.picker.trail = state.picker.trail.slice(0, idx + 1);
      pickerLoad(state.picker.trail[idx].fid);
      break;
    }
    case 'picker-choose':
      pickerChoose();
      break;
    case 'modal-close':
    case 'confirm-cancel':
      closeModal();
      break;
    case 'modal-mask':
      if (el === ev.target) closeModal();
      break;
    case 'confirm-ok': {
      var cb = state.confirm && state.confirm.onOk;
      closeModal();
      if (cb) cb();
      break;
    }
    case 'toggle-lib-layout': {
      var nextCompact = !libsCompactPref();
      try { localStorage.setItem('qs_libs_compact', nextCompact ? '1' : '0'); } catch (e) {}
      renderApp();
      break;
    }
    case 'edit-lib':
      openEditLib(id);
      break;
    case 'edit-lib-save': {
      var payload = {
        name: ($('el-name') || {}).value || '',
        local_subdir: ($('el-sub') || {}).value || '',
        enabled: !!($('el-enabled') && $('el-enabled').checked)
      };
      api('PUT', '/api/libraries/' + encodeURIComponent(id), payload).then(function () {
        closeModal();
        toast('媒体库已更新；如修改了本地子目录，请重新生成', 'ok');
        reloadConfig();
      }).catch(function (err) { toast(err.message, 'err'); });
      break;
    }
    case 'delete-lib': {
      var lib = findLib(function (l) { return l.id === id; });
      openConfirm({
        title: '移除媒体库',
        message: '移除「' + (lib ? lib.name : '') + '」的映射？已生成的 .strm 文件会保留在本地目录，不会删除夸克网盘里的文件。',
        okText: '移除',
        danger: true,
        onOk: function () {
          api('DELETE', '/api/libraries/' + encodeURIComponent(id)).then(function () {
            toast('已移除媒体库映射', 'ok');
            reloadConfig();
          }).catch(function (err) { toast(err.message, 'err'); });
        }
      });
      break;
    }
    case 'files-sort': {
      var key = el.getAttribute('data-key');
      var sfid = el.getAttribute('data-fid') || state.files.stack[state.files.stack.length - 1].fid;
      var f = state.files;
      if (!f.sorts) f.sorts = {};
      var cur = f.sorts[sfid] || { key: 'name', dir: 'asc' };
      if (cur.key === key) {
        cur = { key: key, dir: cur.dir === 'asc' ? 'desc' : 'asc' };
      } else {
        cur = { key: key, dir: key === 'name' ? 'asc' : 'desc' };
      }
      f.sorts[sfid] = cur;
      saveFileSorts();
      renderApp();
      break;
    }
    case 'gen-strm-row':
      genStrmForFolder(el.getAttribute('data-fid'), el.getAttribute('data-name'), el);
      break;
    case 'gen-strm-selected':
    case 'files-gen-selected':
      genStrmSelected();
      break;
    case 'scrape-row':
      scrapeForFolder(el.getAttribute('data-fid'), el.getAttribute('data-name'), el);
      break;
    case 'files-scrape-selected':
      batchScrapeSelected(false);
      break;
    case 'files-rescrape-selected':
      batchScrapeSelected(true);
      break;
    case 'files-refresh':
      loadFiles(state.files.stack[state.files.stack.length - 1].fid);
      toast('正在刷新目录…');
      break;
    case 'files-crumb': {
      resetRenamePanelState();
      var i2 = parseInt(el.getAttribute('data-idx'), 10);
      state.files.stack = state.files.stack.slice(0, i2 + 1);
      state.files.entries = [];
      loadFiles(state.files.stack[i2].fid);
      break;
    }
    case 'files-dir':
      enterDir(el.getAttribute('data-fid'), el.getAttribute('data-name'));
      break;
    case 'lib-from-dir': {
      var lfid = el.getAttribute('data-fid');
      var lname = el.getAttribute('data-name');
      var stack2 = state.files.stack.slice();
      var lpath = filesPathOf(stack2) + '/' + lname;
      var ltrail = stack2.slice(1).map(function (t) { return { fid: t.fid, name: t.name }; });
      ltrail.push({ fid: lfid, name: lname });
      api('POST', '/api/libraries', { fid: lfid, path: lpath, trail: ltrail }).then(function (lib2) {
        toast('已添加媒体库「' + lib2.name + '」，去「媒体库」点「生成STRM」生成 STRM', 'ok');
        reloadConfig();
      }).catch(function (err) { toast(err.message, 'err'); });
      break;
    }
    case 'copy-stream':
      api('GET', '/api/stream-url?fid=' + encodeURIComponent(el.getAttribute('data-fid')) + '&name=' + encodeURIComponent(el.getAttribute('data-name') || '')).then(function (res) {
        copyText(res.url);
      }).catch(function (err) { toast(err.message, 'err'); });
      break;
    case 'rename-open': {
      var stk = state.files.stack;
      var cdir = stk[stk.length - 1];
      openRenamePanel(cdir.fid, cdir.name, filesPathOf(stk));
      renderApp();
      break;
    }
    case 'rename-close':
      closeRenamePanel();
      break;
    case 'rename-repreview':
      state.rename.applied = null;
      loadRenamePreview(true);
      break;
    case 'rename-apply':
      confirmRenameApply();
      break;
    case 'rename-undo': {
      var batch = null;
      (state.rename.history || []).forEach(function (b) { if (b.id === id) batch = b; });
      openConfirm({
        title: '撤销重命名',
        message: '把这次批次里的 ' + (batch ? (batch.items || []).filter(function (x) { return x.ok; }).length : 0) + ' 个文件改回原来的名字？',
        okText: '撤销',
        danger: true,
        onOk: function () {
          toast('正在撤销…');
          api('POST', '/api/rename/undo', { id: id }).then(function (res) {
            toast('撤销完成：成功 ' + res.ok + '，失败 ' + res.failed + (res.message ? '（' + res.message + '）' : ''), res.failed ? 'warn' : 'ok');
            state.rename.applied = null;
            loadRenameHistory();
            reloadConfig(false);
            if (state.rename.fid) loadRenamePreview(true, true);
          }).catch(function (err) { toast(err.message, 'err'); });
        }
      });
      break;
    }
    case 'ctx-open':
      enterDir(el.getAttribute('data-fid'), el.getAttribute('data-name'));
      break;
    case 'file-rename-ask':
      openRenamePrompt(el.getAttribute('data-fid'), el.getAttribute('data-name'), el.getAttribute('data-dir') === '1', el.getAttribute('data-video') === '1');
      break;
    case 'file-rename-save': {
      var rfid = el.getAttribute('data-fid');
      var rold = el.getAttribute('data-old');
      var risdir = el.getAttribute('data-dir') === '1';
      var inp = $('fr-name');
      var rnew = inp ? inp.value.trim() : '';
      if (!rnew) { toast('请输入新名称', 'warn'); break; }
      if (rnew === rold) { closeModal(); break; }
      el.disabled = true;
      el.innerHTML = '<span class="spin"></span>保存中…';
      api('POST', '/api/files/rename', { fid: rfid, old_name: rold, new_name: rnew, is_dir: risdir }).then(function () {
        closeModal();
        toast('已重命名为「' + rnew + '」', 'ok');
        loadFiles(state.files.stack[state.files.stack.length - 1].fid);
      }).catch(function (err) {
        toast(err.message, 'err');
        el.disabled = false;
        el.textContent = '保存';
      });
      break;
    }
    case 'delete-ask':
      openDeleteConfirm([{ fid: el.getAttribute('data-fid'), name: el.getAttribute('data-name'), dir: el.getAttribute('data-dir') === '1' }]);
      break;
    case 'files-delete-selected': {
      var sel = state.files.selected || {};
      var items = Object.keys(sel).map(function (k) { return sel[k]; });
      openDeleteConfirm(items);
      break;
    }
    case 'check-account': {
      var b = el;
      b.disabled = true;
      b.innerHTML = '<span class="spin"></span>检查中…';
      checkAccount(false).then(function () { if (document.body.contains(b)) { b.disabled = false; b.innerHTML = icon('refresh') + '检查账号'; } });
      break;
    }
    case 'save-cookie':
      saveCookie();
      break;
    case 'qr-open':
      openQrModal();
      break;
    case 'qr-refresh':
      clearTimeout(qrTimer);
      openQrModal();
      break;
    case 'save-settings':
      saveSettings();
      break;
    case 'save-scrape':
      saveScrapeSettings();
      break;
    case 'scrape-clear-key':
      clearScrapeKey();
      break;
    case 'jellyfin-clear-key':
      clearJellyfinKey();
      break;
    case 'scrape-reload':
      loadScrape();
      break;
    case 'scrape-run':
      runScrapeAction(el, '/api/scrape/run', {}, '已开始刮削，完成后自动刷新');
      break;
    case 'scrape-match-open':
      openScrapeMatch(el.getAttribute('data-key'));
      break;
    case 'scrape-sort': {
      var sk = el.getAttribute('data-key') || 'updated_at';
      var sp = state.scrape.sort || { key: 'updated_at', dir: 'desc' };
      if (sp.key === sk) {
        state.scrape.sort = { key: sk, dir: sp.dir === 'asc' ? 'desc' : 'asc' };
      } else {
        state.scrape.sort = { key: sk, dir: (sk === 'updated_at' || sk === 'files') ? 'desc' : 'asc' };
      }
      renderApp();
      break;
    }
    case 'scrape-toggle': {
      var tk = el.getAttribute('data-key') || '';
      if (!state.scrape.expanded) state.scrape.expanded = {};
      state.scrape.expanded[tk] = !state.scrape.expanded[tk];
      renderApp();
      break;
    }
    case 'scrape-refresh':
      runScrapeAction(el, '/api/scrape/refresh', { key: el.getAttribute('data-key') }, '已开始重新刮削，完成后自动刷新');
      break;
    case 'scrape-match-save': {
      var mkey = el.getAttribute('data-key');
      var mid = parseInt((($('sm-id') || {}).value || '').trim(), 10);
      if (isNaN(mid) || mid < 0) { toast('请填写正确的 TMDB ID（纯数字，0 表示恢复自动匹配）', 'warn'); break; }
      runScrapeAction(el, '/api/scrape/match', { key: mkey, tmdb_id: mid }, '已按指定 ID 重新刮削', closeModal);
      break;
    }
    case 'scrape-cleanup': {
      var ckey = el.getAttribute('data-key');
      openConfirm({
        title: '清理刮削文件',
        message: '删除本程序为「' + ckey + '」生成的 NFO 与图片？你自己或 TMM 生成的文件不会受影响。',
        okText: '清理',
        danger: true,
        onOk: function () {
          api('POST', '/api/scrape/cleanup', { key: ckey }).then(function (res) {
            toast('已清理 ' + (res.removed || 0) + ' 个文件', 'ok');
            loadScrape(true);
          }).catch(function (err) { toast(err.message, 'err'); });
        }
      });
      break;
    }
    case 'clear-plays':
      openConfirm({
        title: '清除播放记录',
        message: '清空概览中的全部最近播放记录？不影响已生成的 STRM，也不影响正在播放的视频。',
        okText: '清除',
        danger: true,
        onOk: function () {
          api('POST', '/api/plays/clear', {}).then(function (res) {
            toast('已清除 ' + (res.cleared || 0) + ' 条播放记录', 'ok');
            reloadConfig();
          }).catch(function (err) { toast(err.message, 'err'); });
        }
      });
      break;
    case 'clear-renames':
      openConfirm({
        title: '清除重命名记录',
        message: '清空全部最近重命名记录？已改好的文件名不受影响，但清除后将无法再通过「重命名历史」撤销之前的重命名。',
        okText: '清除',
        danger: true,
        onOk: function () {
          api('POST', '/api/rename/history/clear', {}).then(function (res) {
            toast('已清除 ' + (res.cleared || 0) + ' 条重命名记录', 'ok');
            reloadConfig();
          }).catch(function (err) { toast(err.message, 'err'); });
        }
      });
      break;
    case 'scrape-records-clear':
      openConfirm({
        title: '清除刮削记录',
        message: '清空下方列表中的全部刮削记录？只删除记录，不会删除已写入的 NFO 与图片；清除后本程序不再追踪这些已生成文件，之后的「清理全部」也无法再删除它们。',
        okText: '清除',
        danger: true,
        onOk: function () {
          api('POST', '/api/scrape/cleanup', { records_only: true }).then(function (res) {
            toast('已清除 ' + (res.cleared || 0) + ' 条刮削记录', 'ok');
            loadScrape(true);
          }).catch(function (err) { toast(err.message, 'err'); });
        }
      });
      break;
    case 'scrape-cleanup-all':
      openConfirm({
        title: '清理全部刮削文件',
        message: '删除本程序为所有目录生成的 NFO 与图片？你自己或 TMM 生成的文件不会受影响。',
        okText: '全部清理',
        danger: true,
        onOk: function () {
          api('POST', '/api/scrape/cleanup', { all: true }).then(function (res) {
            toast('已清理 ' + (res.removed || 0) + ' 个文件', 'ok');
            loadScrape(true);
          }).catch(function (err) { toast(err.message, 'err'); });
        }
      });
      break;
  }
}

document.addEventListener('input', function (e) {
  var t = e.target;
  if (!t) return;
  if (t.id === 'cookie-input') state.settings.cookieDraft = t.value;
  else if (t.id === 'set-base') state.settings.base = t.value;
  else if (t.id === 'set-strm') state.settings.strmDir = t.value;
  else if (t.id === 'set-interval') state.settings.interval = t.value;
  else if (t.id === 'set-jellyfin-url') state.settings.jellyfinUrl = t.value;
  else if (t.id === 'set-jellyfin-key') state.settings.jellyfinKeyDraft = t.value;
  else if (t.id === 'set-scrape-proxy') state.settings.scrapeProxy = t.value;
  else if (t.id === 'set-scrape-key') state.settings.scrapeKeyDraft = t.value;
  else if (t.id === 'rn-series') { state.rename.series = t.value; scheduleRenamePreview(); }
  else if (t.id === 'rn-season') { state.rename.season = t.value; scheduleRenamePreview(); }
  else if (t.getAttribute && t.getAttribute('data-role') === 'rn-name') {
    state.rename.edits[t.getAttribute('data-fid')] = t.value;
  }
});

document.addEventListener('change', function (e) {
  var t = e.target;
  if (!t) return;
  if (t.name === 'play_mode') {
    state.settings.play_mode = t.value;
    renderApp();
  } else if (t.id === 'set-scrape-enabled') {
    state.settings.scrapeEnabled = t.checked;
  } else if (t.id === 'set-jellyfin-notify') {
    state.settings.jellyfinNotify = t.checked;
  } else if (t.getAttribute && t.getAttribute('data-role') === 'rn-check') {
    state.rename.checked[t.getAttribute('data-fid')] = t.checked;
    updateRenameButton();
  } else if (t.id === 'files-check-all') {
    var f = state.files;
    f.selected = {};
    if (t.checked) {
      f.entries.forEach(function (e) { f.selected[e.fid] = { fid: e.fid, name: e.name, dir: e.dir }; });
    }
    renderApp();
  } else if (t.classList && t.classList.contains('file-check')) {
    var fid = t.getAttribute('data-fid');
    if (t.checked) state.files.selected[fid] = { fid: fid, name: t.getAttribute('data-name'), dir: t.getAttribute('data-dir') === '1' };
    else delete state.files.selected[fid];
    renderApp();
  }
});

// 右键菜单与点击外部关闭
document.addEventListener('contextmenu', function (e) {
  if (state.view !== 'files' || state.files.renameOpen) return;
  var tr = e.target.closest && e.target.closest('tr[data-row]');
  if (!tr) return;
  e.preventDefault();
  state.ctxMenu = {
    x: e.clientX, y: e.clientY,
    fid: tr.getAttribute('data-fid'), name: tr.getAttribute('data-name'),
    dir: tr.getAttribute('data-dir'), video: tr.getAttribute('data-video')
  };
  renderCtxMenu();
});
document.addEventListener('mousedown', function (e) {
  if (state.ctxMenu && !(e.target.closest && e.target.closest('.ctx-menu'))) closeCtxMenu();
}, true);
window.addEventListener('scroll', closeCtxMenu, true);
window.addEventListener('resize', closeCtxMenu);

document.addEventListener('keydown', function (e) {
  if (e.key === 'Escape') {
    if (state.ctxMenu) { closeCtxMenu(); return; }
    if ($('modal-root').innerHTML) closeModal();
    return;
  }
  if (e.key === 'Enter' && document.activeElement && document.activeElement.id === 'fr-name') {
    var btn = document.querySelector('[data-action="file-rename-save"]');
    if (btn && !btn.disabled) { e.preventDefault(); btn.click(); }
  }
});

boot();
})();
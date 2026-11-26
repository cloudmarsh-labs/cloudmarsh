import './style.css';
import './dify-reference.css';

const icons = {
  logo: '<path d="M12 3.5 20 8v8l-8 4.5L4 16V8l8-4.5Z"/><path d="m7.5 10.5 4.5 2.5 4.5-2.5M12 13v5"/>',
  search: '<circle cx="10.8" cy="10.8" r="6.8"/><path d="m16 16 4.5 4.5"/>',
  arrow: '<path d="M5 12h13M13 6l6 6-6 6"/>',
  book: '<path d="M4 5.5A2.5 2.5 0 0 1 6.5 3H20v15H6.5A2.5 2.5 0 0 0 4 20.5v-15ZM4 20.5A2.5 2.5 0 0 1 6.5 18H20"/>',
  cloud: '<path d="M7 18h10a4 4 0 0 0 .5-7.97A5.5 5.5 0 0 0 7 8.5a4.75 4.75 0 0 0 0 9.5Z"/>',
  server: '<rect x="4" y="4" width="16" height="6" rx="1.5"/><rect x="4" y="14" width="16" height="6" rx="1.5"/><path d="M8 7h.01M8 17h.01M12 7h5M12 17h5"/>',
  code: '<path d="m8 8-4 4 4 4M16 8l4 4-4 4M14 5l-4 14"/>',
  layers: '<path d="m12 3 8 4-8 4-8-4 8-4ZM4 12l8 4 8-4M4 17l8 4 8-4"/>',
  pulse: '<path d="M3 12h4l2-7 4 14 2-7h6"/>',
  shield: '<path d="M12 3 19 6v5c0 4.5-3 8.2-7 10-4-1.8-7-5.5-7-10V6l7-3Z"/><path d="m9 12 2 2 4-4"/>',
  github: '<path d="M12 3.5a8.5 8.5 0 0 0-2.7 16.6c.4.1.6-.2.6-.4v-1.6c-2.4.5-2.9-1-2.9-1-.4-1-.9-1.3-.9-1.3-.8-.5.1-.5.1-.5.9.1 1.4.9 1.4.9.8 1.4 2.1 1 2.6.8.1-.6.3-1 .5-1.2-1.9-.2-3.9-1-3.9-4.2 0-.9.3-1.7.9-2.3-.1-.2-.4-1.1.1-2.3 0 0 .7-.2 2.4.9a8 8 0 0 1 4.4 0c1.7-1.1 2.4-.9 2.4-.9.5 1.2.2 2.1.1 2.3.6.6.9 1.4.9 2.3 0 3.2-2 4-3.9 4.2.3.3.5.8.5 1.6v2.3c0 .2.2.5.6.4A8.5 8.5 0 0 0 12 3.5Z"/>',
  sun: '<circle cx="12" cy="12" r="3.3"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
  copy: '<rect x="8" y="8" width="11" height="11" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>',
};
const icon = (name, size = 18) => `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${icons[name] || icons.book}</svg>`;

const cards = [
  ['API 接口参考', '把湖仓任务接入你的产品和自动化流程。', 'code', '#api', 'authenticated'],
  ['SQL 与 CDC', '了解 SQL 加工、CDC 同步和产物生成。', 'layers', '#jobs', 'document'],
  ['DAG 编排', '用依赖关系组织任务，支持补数与回溯感知。', 'pulse', '#orchestration', 'document'],
  ['可观测性', '从 Flink 状态、日志到 Grafana 指标一处查看。', 'pulse', '#observability', 'document'],
  ['数据资产', '连接数据源，探查表结构，沉淀可复用资产。', 'book', '#sources', 'document'],
  ['治理与权限', '多租户、审计和权限边界为团队协作服务。', 'shield', '#governance', 'document'],
];

// The home page only has a small number of real sections. Legacy card/search
// targets are redirected after rendering instead of silently landing at the top.
const targetAliases = {
  jobs: { id: 'developer', label: '接入 API 与任务' },
  sources: { id: 'developer', label: '接入 API 与任务' },
  orchestration: { id: 'architecture', label: '控制面与编排' },
  observability: { id: 'architecture', label: '控制面与编排' },
  governance: { id: 'architecture', label: '控制面与编排' },
  deploy: { id: 'quickstart', label: '开始使用' },
  overview: { id: 'home', label: 'lakehouse 文档' },
};
const cardTarget = (href) => href.startsWith('#') ? (targetAliases[href.slice(1)]?.id || href.slice(1)) : '';
const cardDescription = (href) => targetAliases[href.slice(1)]?.label ? `${legacyCardDescription(href)} · ${targetAliases[href.slice(1)].label}` : legacyCardDescription(href);
const legacyCardDescription = (href) => {
  if (href === '#api') return '认证方式、健康检查与任务查询接口';
  if (href === '#jobs') return '任务查询与运行记录接口';
  if (href === '#orchestration') return '用依赖关系组织任务，支持补数与回溯感知。';
  if (href === '#observability') return '从 Flink 状态、日志到 Grafana 指标一处查看。';
  if (href === '#sources') return '数据源、表结构与任务查询接口';
  if (href === '#governance') return '认证、租户与团队协作边界';
  return '';
};
const searchEntries = [
  ['概览', '平台定位、能力地图和版本状态', '#home', 'document'],
  ['快速开始', '安装、部署与第一条同步任务', '#learn', 'quickstart'],
  ['安装与部署', '本地运行并连接首个数据源', '#quickstart', 'quickstart'],
  ...cards.map(([title, , , href, type]) => [title, cardDescription(href), cardTarget(href), type]),
  ['健康检查', 'GET /api/v1/health · 公开接口', '#api', 'authenticated'],
  ['用户登录', 'POST /api/v1/auth/login · 获取 Bearer token', '#api', 'authenticated'],
  ['列出任务', 'GET /api/v1/jobs · 需要 Bearer token', '#api', 'authenticated'],
  ['获取任务详情', 'GET /api/v1/jobs/{id} · 需要 Bearer token', '#api', 'authenticated'],
  ['获取任务运行记录', 'GET /api/v1/jobs/{id}/runs · 需要 Bearer token', '#api', 'authenticated'],
  ['平台架构', '控制面、Flink 与 Iceberg 的关系', '#platform-map', 'document'],
  ['任务发布', '版本快照、发布与实际运行状态', '#jobs', 'document'],
  ['社区与贡献', '参与 Issue、实践分享与源码共建', '#community', 'document'],
];

function normalizeAPIOrigin(value) {
  if (typeof value !== 'string') return '';
  const candidate = value.trim();
  if (!candidate || /^current-origin$/i.test(candidate) || /\s/.test(candidate) || /[?#]/.test(candidate)) return '';
  try {
    const parsed = new URL(candidate.replace(/\/+$/, ''));
    if (!/^https?:$/.test(parsed.protocol) || parsed.username || parsed.password || parsed.pathname !== '/' || parsed.search || parsed.hash) return '';
    return parsed.origin.replace(/\/+$/, '');
  } catch {
    return '';
  }
}

// The control-plane origin is documentation configuration, never the origin
// serving this page. A blank origin keeps every example on the relative
// /api/v1 path.
const metaAPIOrigin = document.querySelector('meta[name="lakehouse-api-origin"]')?.getAttribute('content');
const bodyAPIOrigin = document.body?.dataset.apiOrigin;
const configuredAPIOrigin = metaAPIOrigin?.trim() ? metaAPIOrigin : (bodyAPIOrigin ?? '');
const apiOrigin = normalizeAPIOrigin(configuredAPIOrigin);
const apiOriginInvalid = Boolean(configuredAPIOrigin.trim()) && !apiOrigin;
const apiPathBase = '/api/v1';
const apiBase = apiOrigin ? `${apiOrigin}${apiPathBase}` : apiPathBase;
const healthPath = `${apiPathBase}/health`;
const loginPath = `${apiPathBase}/auth/login`;
const jobsPath = `${apiPathBase}/jobs`;
const jobDetailPath = `${apiPathBase}/jobs/{id}`;
const runsPath = `${apiPathBase}/jobs/{id}/runs`;
const loginExample = `curl --request POST '/api/v1/auth/login' \\
  --header 'Content-Type: application/json' \\
  --data '{"username":"YOUR_USERNAME","password":"YOUR_PASSWORD"}'`;
const jobsExample = `curl '/api/v1/jobs' \\
  --header 'Authorization: Bearer YOUR_TOKEN'`;

const endpointRows = [
  ['GET', healthPath, '公开', '检查控制面进程状态', healthPath],
  ['POST', loginPath, '公开', '用用户名和密码获取 Bearer token', loginPath],
  ['GET', jobsPath, 'Bearer token', '列出当前身份可访问的任务', jobsPath],
  ['GET', jobDetailPath, 'Bearer token', '读取单个任务的配置与发布信息', jobDetailPath],
  ['GET', runsPath, 'Bearer token', '读取任务的运行记录', runsPath],
];
const searchPath = (title) => {
  const map = {
    '健康检查': '/api/v1/health',
    '用户登录': '/api/v1/auth/login',
    '列出任务': '/api/v1/jobs',
    '获取任务详情': '/api/v1/jobs/{id}',
    '获取任务运行记录': '/api/v1/jobs/{id}/runs',
  };
  return map[title] || '';
};
const isMac = /Mac|iPhone|iPad/.test(navigator.platform);
const searchShortcut = isMac ? '⌘ K' : 'Ctrl K';
const safeText = (value) => String(value).replace(/[&<>"']/g, (char) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[char]);
const copyButton = (value, label = '复制') => `<button class="copy-button" type="button" data-copy="${safeText(value)}" aria-label="${label}：${safeText(value)}">${icon('copy', 13)}${label}</button>`;
const copyButtonCurl = (url) => copyButton(`curl '${url}'`, '复制健康检查');
const apiBaseDetail = apiOrigin
  ? `<p>控制面绝对地址 <code>${safeText(apiBase)}</code> 只用于说明和复制；API 示例仍使用相对 <code>/api/v1</code> 路径。</p>`
  : '';
const apiConfigWarning = apiOriginInvalid
  ? `<p role="alert"><strong>配置警告：</strong>配置的平台 origin 不是合法的绝对 http/https origin，已降级为空 origin。请修正 <code>meta[name="lakehouse-api-origin"]</code> 或 <code>body[data-api-origin]</code>。</p>`
  : apiOrigin ? '' : `<p role="alert"><strong>配置提示：</strong>独立文档站需通过 <code>meta[name="lakehouse-api-origin"]</code>（或 <code>body[data-api-origin]</code>）配置平台 origin；文档站不会自动反代 API。</p>`;
const endpointList = endpointRows.map(([method, path, auth, description, copyValue]) => `<li class="endpoint-row"><span class="method method-${method.toLowerCase()}">${method}</span><code>${path}</code><span class="endpoint-auth ${auth === '公开' ? 'public' : ''}">${auth}</span><span class="endpoint-description">${description}</span>${copyButton(copyValue, '复制地址')}</li>`).join('');

const appHtml = String.raw`
<div class="site-shell dify-shell"><header class="navbar dify-navbar"><div class="navbar-inner dify-navbar-inner">
<a class="brand dify-brand" href="#home" aria-label="lakehouse 首页"><span class="brand-mark">${icon('logo', 19)}</span><strong>lakehouse</strong><span class="brand-badge">开源</span></a>
<button class="select-pill" type="button" aria-label="文档语言">简体中文 <span>⌄</span></button><button class="select-pill product-pill" type="button" aria-label="部署方式">Self-host <span>⌄</span></button>
<nav class="primary-nav" aria-label="主导航"><a class="active" href="#home">使用</a><a href="#learn">学习</a><a href="#developer">开发者资源</a></nav>
<div class="nav-actions"><button class="search-trigger" type="button" aria-label="搜索文档" aria-haspopup="dialog" aria-controls="docs-search">${icon('search', 16)}<span class="search-label">搜索文档…</span><kbd>${searchShortcut}</kbd></button><button class="mobile-nav-trigger" type="button" aria-label="打开文档目录" aria-expanded="false" aria-controls="docs-sidebar"><svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"><path d="M4 7h16M4 12h16M4 17h16"/></svg></button><a class="nav-github" href="https://github.com/cloudmarsh-labs/cloudmarsh.git" target="_blank" rel="noreferrer" aria-label="GitHub">${icon('github', 16)}<span>GitHub</span></a><a class="try-button" href="#quickstart">开始使用</a><span class="theme-badge" aria-label="当前仅提供深色主题">深色</span></div>
</div></header>
<div class="ambient-media" aria-hidden="true"><div class="ambient-glow glow-one"></div><div class="ambient-glow glow-two"></div><div class="ambient-stream"><i></i><i></i><i></i><i></i><b></b></div></div>
<div class="dify-layout">
<div class="mobile-sidebar-backdrop"></div><aside class="dify-sidebar" id="docs-sidebar" aria-label="文档目录"><div class="dify-sidebar-head"><span>文档</span><span class="version-pill">v0.1</span></div><div class="dify-sidebar-scroll"><div class="nav-group"><div class="nav-group-title">开始使用</div><a class="side-link active" href="#home">${icon('book', 15)}<span>概览</span></a><a class="side-link" href="#learn">${icon('arrow', 15)}<span>快速开始</span></a><a class="side-link" href="#quickstart">${icon('server', 15)}<span>安装与部署</span></a></div><div class="nav-group"><div class="nav-group-title">核心概念</div><a class="side-link" href="#architecture">${icon('layers', 15)}<span>平台架构</span></a><a class="side-link" href="#learn">${icon('book', 15)}<span>数据源与资产</span></a><a class="side-link" href="#learn">${icon('pulse', 15)}<span>任务与发布</span></a></div><div class="nav-group"><div class="nav-group-title">运行实践</div><a class="side-link" href="#architecture">${icon('layers', 15)}<span>DAG 编排</span></a><a class="side-link" href="#architecture">${icon('pulse', 15)}<span>可观测性</span></a><a class="side-link" href="#developer">${icon('shield', 15)}<span>治理与权限</span></a></div><div class="sidebar-divider"></div><a class="side-link" href="#api"><span class="method-dot">API</span><span>接口参考</span></a><a class="side-link" href="#community">${icon('book', 15)}<span>常见问题</span></a></div><div class="dify-sidebar-footer"><a class="help-card" href="#community"><span class="help-icon">${icon('pulse', 16)}</span><div><strong>需要帮助？</strong><span>加入社区一起讨论</span></div>${icon('arrow', 15)}</a></div></aside>
<div class="search-modal" id="docs-search" role="dialog" aria-modal="true" aria-hidden="true" aria-label="搜索文档"><button type="button" class="search-backdrop" aria-label="关闭搜索"></button><div class="search-dialog"><div class="search-title-row"><h2 id="docs-search-title">搜索文档</h2><button class="search-close" type="button" aria-label="关闭搜索">Esc</button></div><div class="search-input-wrap">${icon('search', 17)}<input type="search" placeholder="搜索文档…" aria-label="搜索关键词" autocomplete="off" aria-controls="docs-search-results" /><kbd>${searchShortcut}</kbd></div><div class="search-results" id="docs-search-results" role="listbox" aria-label="搜索结果"></div><div class="search-hint"><kbd>↑</kbd> <kbd>↓</kbd> 选择 <span>·</span> <kbd>Enter</kbd> 打开 <span>·</span> <kbd>Esc</kbd> 关闭</div></div></div>
<main class="dify-main" id="home"><div class="dify-content"><div class="doc-article"><section class="hero-section" id="home-hero"><div class="eyebrow"><span class="eyebrow-dot"></span>开源湖仓同步平台</div><h1>让数据流动起来，<br><span>构建可观测的湖仓链路</span></h1><p class="hero-copy">lakehouse 把数据源、Flink 作业、Iceberg 表与运行观测收敛到一条清晰的产品链路。用更少的配置，交付更稳定的数据同步。</p><div class="hero-actions"><a class="button button-primary" href="#learn">开始使用 ${icon('arrow', 16)}</a><a class="button button-secondary" href="#api">接口参考 ${icon('code', 16)}</a></div><div class="hero-meta"><span class="status-dot"></span>当前版本 v0.1.0 <span class="meta-sep">·</span> MIT License <span class="meta-sep">·</span> 由社区驱动</div></section>
<section class="stats-grid" aria-label="平台能力"><div class="stat-card"><span class="stat-value">7+</span><span class="stat-label">数据源与目标</span><span class="stat-note">MySQL · PostgreSQL · ClickHouse · Doris</span></div><div class="stat-card"><span class="stat-value">3</span><span class="stat-label">同步任务形态</span><span class="stat-note">SQL · CDC · 加速</span></div><div class="stat-card"><span class="stat-value">1 条</span><span class="stat-label">可观测链路</span><span class="stat-note">状态 · 日志 · 指标 · 血缘</span></div></section>
<button class="mobile-docs-toggle" type="button" aria-expanded="false" aria-controls="mobile-doc-links">文档目录</button><nav class="mobile-doc-links" id="mobile-doc-links" aria-label="移动端目录"><a href="#learn">快速开始</a><a href="#architecture">核心能力</a><a href="#api">API 参考</a><a href="#community">加入社区</a></nav>
<section class="section-block" id="learn"><div class="section-heading"><div><span class="section-kicker">QUICK START</span><h2>五分钟开始同步</h2></div><a class="text-link" href="#api">查看 API 参考 ${icon('arrow', 15)}</a></div><p class="section-intro">先用本地环境跑通一条链路，再把同样的配置带到 Kubernetes。每一步都可以在控制台里看到结果。</p><div class="quickstart-layout" id="quickstart"><div class="steps"><div class="step active"><span class="step-index">01</span><div><strong>启动依赖服务</strong><p>启动 PostgreSQL、MinIO、Amoro 与 Flink。</p></div><span class="step-state">推荐</span></div><div class="step"><span class="step-index">02</span><div><strong>登记数据源</strong><p>连接 MySQL 或其他数据源，自动探查表结构。</p></div></div><div class="step"><span class="step-index">03</span><div><strong>创建并发布任务</strong><p>选择同步端点，预览产物后发布到 Flink。</p></div></div></div><div class="code-card"><div class="code-card-head"><span><i class="dot dot-red"></i><i class="dot dot-yellow"></i><i class="dot dot-green"></i></span><span>Terminal</span>${copyButton('go run ./backend/cmd/server serve', '复制')}</div><pre><code><span class="comment"># 进入平台目录</span>
<span class="prompt">$</span> <span class="cmd">cd</span> lakehouse-platform
<span class="comment"># 启动控制面</span>
<span class="prompt">$</span> <span class="cmd">go run</span> ./backend/cmd/server serve
<span class="comment"># 打开控制台</span>
<span class="prompt">$</span> <span class="cmd">open</span> http://localhost:5173</code></pre><div class="code-card-foot"><span class="terminal-status"></span>服务正在运行 <span class="code-foot-sep">·</span> 约 2 分钟完成</div></div></div></section>
<section class="section-block" id="architecture"><div class="section-heading"><div><span class="section-kicker">WHY LAKEHOUSE</span><h2>把复杂的链路，变成清晰的界面</h2></div></div><p class="section-intro">lakehouse 是控制面，不替代你的计算引擎。它负责配置、生成、发布、观测和编排，让每一次同步都可追踪、可回滚。</p><div class="capability-grid"><div class="capability-card accent-purple"><div class="capability-icon">${icon('layers', 22)}</div><span class="card-tag">CONTROL PLANE</span><h3>一处配置，贯通全链路</h3><p>从数据源登记到 Flink 资源发布，所有配置以版本快照保存，变更可审计。</p><a href="#learn">了解任务发布 ${icon('arrow', 14)}</a></div><div class="capability-card accent-blue"><div class="capability-icon">${icon('pulse', 22)}</div><span class="card-tag">OBSERVABILITY</span><h3>状态、日志、指标同步可见</h3><p>通过 Kubernetes Watch、Flink REST 与 Grafana，把运行现场带回任务工作台。</p><a href="#architecture">了解可观测性 ${icon('arrow', 14)}</a></div><div class="capability-card accent-teal"><div class="capability-icon">${icon('shield', 22)}</div><span class="card-tag">GOVERNANCE</span><h3>多租户与治理能力内建</h3><p>租户隔离、权限控制、审计日志和 AI 辅助，让平台适合团队协作。</p><a href="#developer">了解治理能力 ${icon('arrow', 14)}</a></div></div></section>
<section class="section-block architecture-section" id="platform-map"><div class="section-heading"><div><span class="section-kicker">CORE CONCEPTS</span><h2>一张图理解平台</h2></div><a class="text-link" href="#api">查看 API 参考 ${icon('arrow', 15)}</a></div><div class="architecture-card"><div class="arch-layer layer-top"><span class="arch-label">你看到的</span><div class="arch-node node-purple">数据源与资产</div><div class="arch-node node-blue">任务与 DAG</div><div class="arch-node node-teal">状态与观测</div></div><div class="arch-line"><span></span><span></span><span></span></div><div class="arch-layer layer-mid"><span class="arch-label">lakehouse 控制面</span><div class="arch-node node-main">配置 · 产物 · 发布 · 编排</div></div><div class="arch-line single"><span></span></div><div class="arch-layer layer-bottom"><span class="arch-label">真正执行的</span><div class="arch-node node-dark">Flink Operator</div><div class="arch-node node-dark">Iceberg / Amoro</div><div class="arch-node node-dark">MinIO / S3</div></div></div></section>
<section class="section-block split-section" id="jobs"><div class="split-copy"><span class="section-kicker">TASK WORKBENCH</span><h2>任务发布，每一步都有反馈</h2><p>SQL 加工、CDC 同步和数据加速共用同一个任务工作台。你可以预览生成的 SQL/YAML，发布版本，然后在同一页跟踪运行状态。</p><ul class="check-list"><li>${icon('arrow', 15)}版本快照与回滚</li><li>${icon('arrow', 15)}外部源、湖仓、ClickHouse 灵活组合</li><li>${icon('arrow', 15)}发布与实际运行状态分离</li></ul></div><div class="release-card"><div class="release-header"><span class="release-title">orders_daily</span><span class="release-status"><i></i> Running</span></div><div class="release-route"><span>MySQL</span><b>→</b><span>Iceberg</span><b>→</b><span>ClickHouse</span></div><div class="release-version"><div><span>当前版本</span><strong>release-v12</strong></div><div class="release-time">刚刚发布</div></div><div class="release-progress"><span style="width: 76%"></span></div><div class="release-footer"><span>${icon('pulse', 14)} 最近运行 2m 18s</span><span>查看日志 ${icon('arrow', 13)}</span></div></div></section>
<section class="section-block mini-sections" id="practice"><div class="mini-section"><span class="mini-number">01</span><div><span class="section-kicker">ORCHESTRATION</span><h3>让任务按依赖运行</h3><p>用 DAG 组织平台内同步任务，支持手动补数与回溯感知。依赖关系变化有迹可循。</p></div></div><div class="mini-section"><span class="mini-number">02</span><div><span class="section-kicker">OBSERVABILITY</span><h3>从运行状态到业务指标</h3><p>统一查看 Flink 状态、日志归档、Grafana 业务监控和上下游血缘。</p></div></div><div class="mini-section"><span class="mini-number">03</span><div><span class="section-kicker">GOVERNANCE</span><h3>为团队协作留好边界</h3><p>租户上下文、权限、审计与 AI 辅助能力，帮助平台在规模扩大后保持清晰。</p></div></div></section>
<section class="section-block" id="developer"><div class="section-heading"><div><span class="section-kicker">DEVELOPER RESOURCES</span><h2>继续探索 lakehouse</h2></div></div><div class="resource-grid"><a class="resource-card" href="#api"><span class="card-icon">${icon('code', 20)}</span><div><h3>API 接口参考</h3><p>认证方式、健康检查与任务查询接口</p></div>${icon('arrow', 16)}</a><a class="resource-card" href="https://github.com/cloudmarsh-labs/cloudmarsh.git" target="_blank" rel="noreferrer"><span class="card-icon">${icon('github', 20)}</span><div><h3>GitHub 仓库</h3><p>查看源码、提交 Issue、参与贡献</p></div>${icon('arrow', 16)}</a><a class="resource-card" href="#community"><span class="card-icon">${icon('pulse', 20)}</span><div><h3>社区与路线图</h3><p>了解版本计划与讨论方向</p></div>${icon('arrow', 16)}</a></div></section>
<section class="section api-section reveal" id="api" aria-labelledby="api-title"><div class="api-heading"><div><span class="section-kicker">API REFERENCE</span><h2 class="section-title" id="api-title">从控制面 API 开始</h2></div><span class="api-version">REST · /api/v1</span></div><p class="api-intro">通过 REST 接口登录、查询任务和运行记录。接口返回格式取决于控制面版本与当前用户权限；文档不会在页面加载时连接服务。</p><div class="api-overview"><div class="api-base-card"><span class="api-label">API BASE</span><code>同源 /api/v1</code><div class="api-config-note">${apiBaseDetail}${apiConfigWarning}</div><p>平台 origin 仅由文档配置注入，不会从文档站 origin 推断。</p>${copyButton(apiBase, '复制地址')}</div><div class="api-note"><span class="api-label">AUTHENTICATION</span><strong>Bearer token</strong><p>先调用登录接口获取 token，再放入 <code>Authorization</code> 请求头。健康检查无需认证。</p></div></div><div class="api-endpoint-block"><h3>主要端点</h3><ol class="endpoint-list">${endpointList}</ol></div><div class="api-examples"><article class="api-example"><div class="api-example-head"><span>登录并获取 token</span>${copyButton(loginExample)}</div><pre><code>${safeText(loginExample)}</code></pre><p>请替换为实际用户名和密码。不要在共享设备或提交到仓库的文件中保存 token。</p></article><article class="api-example"><div class="api-example-head"><span>带认证请求任务列表</span>${copyButton(jobsExample)}</div><pre><code>${safeText(jobsExample)}</code></pre><p>先完成登录，将响应中的 token 填入 <code>YOUR_TOKEN</code>，再请求任务接口。</p></article></div><div class="api-health"><div><span class="api-label">PUBLIC CHECK</span><p><code>GET ${safeText(healthPath)}</code> 是公开健康检查；本站不会自动调用它。</p></div>${copyButtonCurl(healthPath)}</div></section>
<section class="community-section" id="community"><div><span class="section-kicker">OPEN SOURCE, TOGETHER</span><h2 class="section-title">一起把湖仓做得更简单</h2><p>欢迎提交 Issue、分享实践，或者从一个小改动开始参与 lakehouse。</p></div><a class="try-button" href="https://github.com/cloudmarsh-labs/cloudmarsh.git" target="_blank" rel="noreferrer">前往 GitHub ${icon('github', 15)}</a></section><footer class="footer"><span>© 2026 lakehouse contributors</span><span>MIT License <i>·</i> Built with care for data teams</span></footer></div><aside class="dify-toc" aria-label="本页目录"><div class="toc-title">本页目录</div><a class="toc-link active" href="#home">概览</a><a class="toc-link" href="#learn">五分钟开始同步</a><a class="toc-link" href="#architecture">核心能力</a><a class="toc-link" href="#platform-map">平台架构</a><a class="toc-link" href="#jobs">任务发布</a><a class="toc-link" href="#api">API 参考</a><a class="toc-link" href="#community">加入社区</a><div class="toc-line"></div><span class="toc-muted">最近更新</span><span class="toc-date">2026 年 11 月 25 日</span></aside></div></div></main>
</div></div>
`;
document.querySelector('#app').innerHTML = appHtml;

const modal = document.querySelector('.search-modal');
const searchTrigger = document.querySelector('.search-trigger');
const searchInput = document.querySelector('#docs-search .search-input-wrap input');
const searchDialog = document.querySelector('.search-dialog');
const results = document.querySelector('.search-results');
let previousFocus = null;
let activeResultIndex = 0;
let filteredEntries = searchEntries;

function renderResults(query = '') {
  const normalized = query.trim().toLowerCase();
  filteredEntries = normalized ? searchEntries.filter(([title, description, href]) => [title, description, href].join(' ').toLowerCase().includes(normalized)) : searchEntries;
  activeResultIndex = 0;
  results.innerHTML = filteredEntries.length ? filteredEntries.map(([title, description, href, type], index) => {
    const path = searchPath(title);
    const selected = index === 0 ? ' selected' : '';
    const iconClass = type === 'authenticated' ? ' code' : '';
    const iconHtml = type === 'authenticated' ? '{ }' : icon('book', 15);
    const target = cardTarget(href);
    const resolvedHref = target ? '#' + target : href;
    return '<a class="result-item' + selected + '" href="' + resolvedHref + '" data-target="' + resolvedHref.slice(1) + '"><span class="result-icon' + iconClass + '">' + iconHtml + '</span><span><strong>' + title + '</strong><small>' + description + (path ? ' · ' + path : '') + '</small></span>' + icon('arrow', 15) + '</a>';
  }).join('') : '<div class="empty-result">没有找到相关内容，试试“登录”或“任务”。</div>';
  updateSelectedResult();
}
function updateSelectedResult() {
  const items = [...results.querySelectorAll('.result-item')];
  items.forEach((item, index) => { item.id = 'docs-search-result-' + index; item.classList.toggle('selected', index === activeResultIndex); item.setAttribute('aria-selected', String(index === activeResultIndex)); });
  searchInput.setAttribute('aria-activedescendant', items[activeResultIndex]?.id || '');
  items[activeResultIndex]?.scrollIntoView({ block: 'nearest' });
}
function focusResult(delta) {
  if (!filteredEntries.length) return;
  activeResultIndex = (activeResultIndex + delta + filteredEntries.length) % filteredEntries.length;
  updateSelectedResult();
}
function openSearch() {
  previousFocus = document.activeElement;
  modal.classList.add('open');
  modal.setAttribute('aria-hidden', 'false');
  searchInput.setAttribute('aria-activedescendant', '');
  document.body.classList.add('search-open');
  searchInput.value = '';
  renderResults();
  searchInput.focus();
}
function closeSearch({ restoreFocus = true } = {}) {
  if (!modal.classList.contains('open')) return;
  modal.classList.remove('open');
  modal.setAttribute('aria-hidden', 'true');
  document.body.classList.remove('search-open');
  if (restoreFocus) (previousFocus instanceof HTMLElement ? previousFocus : searchTrigger).focus();
}
searchTrigger.addEventListener('click', openSearch);
document.querySelector('.search-close')?.addEventListener('click', () => closeSearch());
// Search uses a dialog element in the current markup; accept the legacy
// backdrop selector if a template should reintroduce one.
document.querySelector('.search-backdrop')?.addEventListener('click', () => closeSearch());

// The visible sidebar has more than one matching element (desktop + mobile
// pieces in the legacy markup), so select the actual element explicitly.
const mobileNavTrigger = document.querySelector('.mobile-nav-trigger');
const mobileSidebar = document.querySelector('#docs-sidebar');
const mobileSidebarBackdrop = document.querySelector('.mobile-sidebar-backdrop');
function setMobileNav(open) {
  if (!mobileSidebar || !mobileSidebarBackdrop || !mobileNavTrigger) return;
  mobileSidebar.classList.toggle('mobile-open', open);
  mobileSidebarBackdrop.classList.toggle('open', open);
  mobileNavTrigger.setAttribute('aria-expanded', String(open));
}
mobileNavTrigger?.addEventListener('click', () => setMobileNav(!mobileSidebar?.classList.contains('mobile-open')));
mobileSidebarBackdrop?.addEventListener('click', () => setMobileNav(false));
mobileSidebar?.querySelectorAll('a[href]').forEach((link) => link.addEventListener('click', () => setMobileNav(false)));

searchInput.addEventListener('input', () => renderResults(searchInput.value));
searchInput.addEventListener('keydown', (event) => {
  if (event.key === 'ArrowDown') { event.preventDefault(); focusResult(1); }
  if (event.key === 'ArrowUp') { event.preventDefault(); focusResult(-1); }
  if (event.key === 'Enter' && filteredEntries[activeResultIndex]) {
    event.preventDefault();
    const href = filteredEntries[activeResultIndex][2];
    window.location.hash = cardTarget(href) || href;
    closeSearch({ restoreFocus: false });
  }
});
modal.addEventListener('keydown', (event) => {
  if (event.key === 'Escape') { closeSearch(); return; }
  if (event.key !== 'Tab') return;
  const focusable = [...searchDialog.querySelectorAll('button, input, a[href]')].filter((element) => !element.disabled);
  if (!focusable.length) return;
  const first = focusable[0]; const last = focusable[focusable.length - 1];
  if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); }
  else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
});
results.addEventListener('click', (event) => {
  if (event.target.closest('.result-item')) closeSearch({ restoreFocus: false });
});
results.addEventListener('mousemove', (event) => {
  const item = event.target.closest('.result-item');
  if (!item) return;
  const index = [...results.querySelectorAll('.result-item')].indexOf(item);
  if (index >= 0 && index !== activeResultIndex) { activeResultIndex = index; updateSelectedResult(); }
});
document.addEventListener('keydown', (event) => {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') { event.preventDefault(); openSearch(); }
  if (event.key === '/' && !['INPUT', 'TEXTAREA'].includes(document.activeElement?.tagName)) { event.preventDefault(); openSearch(); }
});

function fallbackCopyText(text) {
  const activeElement = document.activeElement;
  const textarea = document.createElement('textarea');
  textarea.value = text;
  textarea.setAttribute('readonly', '');
  textarea.setAttribute('aria-hidden', 'true');
  textarea.tabIndex = -1;
  textarea.style.position = 'fixed';
  textarea.style.top = '0';
  textarea.style.left = '-9999px';
  textarea.style.opacity = '0';
  textarea.style.pointerEvents = 'none';
  document.body.appendChild(textarea);
  let copied = false;
  try {
    textarea.focus({ preventScroll: true });
    textarea.select();
    textarea.setSelectionRange(0, textarea.value.length);
    copied = typeof document.execCommand === 'function' && document.execCommand('copy');
  } catch {
    copied = false;
  } finally {
    textarea.remove();
    if (activeElement instanceof HTMLElement && typeof activeElement.focus === 'function') activeElement.focus({ preventScroll: true });
  }
  return copied;
}

const originalCopyLabels = new WeakMap();
async function copyText(text, button) {
  const original = originalCopyLabels.get(button) || button.innerHTML;
  originalCopyLabels.set(button, original);
  let copied = false;
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      copied = true;
    }
  } catch {
    copied = false;
  }
  if (!copied) copied = fallbackCopyText(text);
  if (!copied) {
    button.textContent = '复制失败';
    setTimeout(() => { button.innerHTML = original; }, 1400);
    return;
  }
  button.textContent = '已复制';
  setTimeout(() => { button.innerHTML = original; }, 1400);
}
document.addEventListener('click', (event) => {
  const button = event.target.closest('[data-copy]');
  if (button) copyText(button.dataset.copy, button);
});

const targetIds = new Set(['home', 'home-hero', 'quickstart', 'learn', 'developer', 'api', 'architecture', 'platform-map', 'jobs', 'practice', 'community']);
function resolveHashTarget(hash) {
  if (!hash || !hash.startsWith('#')) return null;
  const rawId = decodeURIComponent(hash.slice(1));
  const id = targetAliases[rawId]?.id || rawId;
  return targetIds.has(id) ? document.getElementById(id) : null;
}
let hashFrame = 0;
function navigateHash({ initial = false } = {}) {
  cancelAnimationFrame(hashFrame);
  hashFrame = requestAnimationFrame(() => {
    const target = resolveHashTarget(window.location.hash);
    if (!target) return;
    target.scrollIntoView({ behavior: initial ? 'auto' : 'smooth', block: 'start' });
    if (!target.hasAttribute('tabindex')) target.setAttribute('tabindex', '-1');
    target.focus({ preventScroll: true });
  });
}
window.addEventListener('hashchange', () => navigateHash());
window.addEventListener('load', () => navigateHash({ initial: true }), { once: true });
navigateHash({ initial: true });

const motionPreference = window.matchMedia('(prefers-reduced-motion: reduce)');
const revealTargets = [...document.querySelectorAll('.reveal')];
const revealNow = (section) => { section.dataset.visible = ''; };
if ('IntersectionObserver' in window && !motionPreference.matches) {
  const revealObserver = new IntersectionObserver((entries) => {
    for (const entry of entries) {
      if (!entry.isIntersecting) continue;
      revealNow(entry.target);
      revealObserver.unobserve(entry.target);
    }
  }, { threshold: 0.04, rootMargin: '0px 0px -4% 0px' });
  revealTargets.forEach((section) => revealObserver.observe(section));
} else {
  revealTargets.forEach(revealNow);
}
// The browser may restore scroll after load; reveal the current target then too.
window.addEventListener('pageshow', () => {
  const target = resolveHashTarget(window.location.hash);
  if (target) revealNow(target);
});
const mobileDocsToggle = document.querySelector('.mobile-docs-toggle');
const mobileDocLinks = document.querySelector('.mobile-doc-links');
mobileDocsToggle?.addEventListener('click', () => {
  const open = !mobileDocLinks.classList.toggle('open');
  mobileDocsToggle.setAttribute('aria-expanded', String(!open));
});
mobileDocLinks?.addEventListener('click', (event) => {
  if (!event.target.closest('a')) return;
  mobileDocLinks.classList.remove('open');
  mobileDocsToggle.setAttribute('aria-expanded', 'false');
});
let ambientFrame = 0;
const updateAmbient = () => {
  ambientFrame = 0;
  if (motionPreference.matches) return;
  document.documentElement.style.setProperty('--ambient-shift', String(-Math.min(window.scrollY * 0.075, 42)) + 'px');
};
window.addEventListener('scroll', () => {
  if (ambientFrame) return;
  ambientFrame = requestAnimationFrame(updateAmbient);
}, { passive: true });
motionPreference.addEventListener?.('change', () => {
  document.documentElement.style.setProperty('--ambient-shift', motionPreference.matches ? '0px' : String(-Math.min(window.scrollY * 0.075, 42)) + 'px');
});

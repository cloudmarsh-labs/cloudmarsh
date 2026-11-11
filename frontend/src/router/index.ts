import { createRouter, createWebHistory } from 'vue-router'

import { canManageAccess, canManageSources, isAuthenticated, isSuperAdmin } from '../auth'

const CHUNK_RELOAD_KEY = 'lakehouse-platform:chunk-reload-attempted'
const chunkLoadErrorPatterns = [
  /Failed to fetch dynamically imported module/i,
  /Importing a module script failed/i,
  /Loading chunk .* failed/i,
  /Unable to preload CSS for/i
]

function isChunkLoadError(error: unknown) {
  const message = error instanceof Error ? error.message : String(error)
  return chunkLoadErrorPatterns.some((pattern) => pattern.test(message))
}

function reloadOnceForChunkError() {
  if (typeof window === 'undefined') {
    return false
  }
  if (window.sessionStorage.getItem(CHUNK_RELOAD_KEY) === '1') {
    return false
  }
  window.sessionStorage.setItem(CHUNK_RELOAD_KEY, '1')
  window.location.reload()
  return true
}

if (typeof window !== 'undefined') {
  window.addEventListener('vite:preloadError', (event) => {
    event.preventDefault()
    reloadOnceForChunkError()
  })

  window.addEventListener('unhandledrejection', (event) => {
    if (isChunkLoadError(event.reason) && reloadOnceForChunkError()) {
      event.preventDefault()
    }
  })
}

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'login',
      component: () => import('../views/LoginView.vue'),
      meta: {
        public: true,
        layout: false
      }
    },
    {
      path: '/',
      name: 'dashboard',
      component: () => import('../views/DashboardView.vue'),
      meta: {
        title: '概览',
        subtitle: '查看平台资源、任务状态和发布情况'
      }
    },
    {
      path: '/sources',
      name: 'sources',
      component: () => import('../views/SourcesView.vue'),
      meta: {
        title: '数据源管理',
        subtitle: '维护连接、测试连通性并执行探表',
        requiresSourceAdmin: true
      }
    },
    {
      path: '/lineage',
      name: 'lineage',
      component: () => import('../views/LineageMapView.vue'),
      meta: {
        title: '血缘地图',
        subtitle: '全租户表依赖关系与失败影响面'
      }
    },
    {
      path: '/assets',
      redirect: (to) => ({
        path: '/lakehouse-assets',
        query: to.query,
        hash: to.hash
      })
    },
    {
      path: '/assets/:pathMatch(.*)*',
      redirect: (to) => ({
        path: '/lakehouse-assets',
        query: to.query,
        hash: to.hash
      })
    },
    {
      path: '/lakehouse-assets',
      name: 'lakehouse-assets',
      component: () => import('../views/LakehouseAssetsView.vue'),
      meta: {
        title: '湖仓资产',
        subtitle: '以表为中心查看湖仓资产状态、质量和来源任务'
      }
    },
    {
      path: '/backfill-sensors',
      name: 'backfill-sensors',
      component: () => import('../views/BackfillSensorsView.vue'),
      meta: {
        title: '回溯与补数',
        subtitle: '统一发起历史补数并管理自动感知规则'
      }
    },
    {
      path: '/jobs',
      name: 'jobs',
      component: () => import('../views/JobsView.vue'),
      meta: {
        title: '同步任务管理',
        subtitle: '编辑产物、发布到 Kubernetes 并管理版本'
      }
    },
    {
      path: '/jobs/:jobId',
      name: 'job-detail',
      component: () => import('../views/JobWorkspaceView.vue'),
      meta: {
        title: '任务详情'
      }
    },
    {
      path: '/dags',
      name: 'dags',
      component: () => import('../views/DagsView.vue'),
      meta: {
        title: 'DAG 编排',
        subtitle: '配置同步任务上下游关系和统一调度'
      }
    },
    {
      path: '/dags/:dagId',
      name: 'dag-designer',
      component: () => import('../views/DagDesignerView.vue'),
      meta: {
        title: 'DAG 设计',
        subtitle: '在画布上关联同步任务并保存依赖关系'
      }
    },
    {
      path: '/jobs/:jobId/runs',
      name: 'job-runs',
      component: () => import('../views/JobRunsView.vue'),
      meta: {
        title: '任务详情',
        subtitle: '查看最近 20 次同步执行记录'
      }
    },
    {
      path: '/ai-task-console',
      name: 'ai-task-console',
      component: () => import('../views/AITaskConsoleView.vue'),
      meta: {
        title: 'AI任务控制台',
        subtitle: '和 DSH 对话，执行任务排查、FlinkSQL 修改、日志与资源扩容'
      }
    },
    {
      path: '/ai-diagnosis',
      redirect: '/ai-task-console'
    },
    {
      path: '/access',
      name: 'access',
      component: () => import('../views/AccessView.vue'),
      meta: {
        title: '租户与权限',
        subtitle: '管理租户空间、用户账号和成员分配',
        requiresAccessAdmin: true
      }
    },
    {
      path: '/audits',
      name: 'audits',
      component: () => import('../views/AuditView.vue'),
      meta: {
        title: '审计日志',
        subtitle: '查看平台操作记录、失败请求和风险动作',
        requiresSuperAdmin: true
      }
    }
  ]
})

router.beforeEach((to) => {
  if (to.meta.public) {
    if (to.path === '/login' && isAuthenticated()) {
      return '/'
    }
    return true
  }

  if (!isAuthenticated()) {
    return '/login'
  }

  if (to.meta.requiresAccessAdmin && !canManageAccess()) {
    return '/'
  }

  if (to.meta.requiresSourceAdmin && !canManageSources()) {
    return '/'
  }

  if (to.meta.requiresSuperAdmin && !isSuperAdmin()) {
    return '/'
  }

  return true
})

router.onError((error) => {
  if (isChunkLoadError(error)) {
    reloadOnceForChunkError()
  }
})

router.afterEach(() => {
  if (typeof window === 'undefined') {
    return
  }
  window.sessionStorage.removeItem(CHUNK_RELOAD_KEY)
})

export default router

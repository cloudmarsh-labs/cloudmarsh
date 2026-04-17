import { createRouter, createWebHistory } from 'vue-router'

import { isAuthenticated } from '../auth'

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
        subtitle: '维护连接、测试连通性并执行探表'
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
      path: '/monitoring',
      name: 'monitoring',
      component: () => import('../views/MonitoringView.vue'),
      meta: {
        title: '任务监控',
        subtitle: '切换任务实例并内嵌查看 Flink Dashboard'
      }
    },
    {
      path: '/monitoring/:jobId',
      name: 'monitoring-detail',
      component: () => import('../views/MonitoringView.vue'),
      meta: {
        title: '任务监控详情',
        subtitle: '切换任务实例并内嵌查看 Flink Dashboard'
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

  return true
})

export default router

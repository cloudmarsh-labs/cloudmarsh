import type { RouteRecordRaw } from 'vue-router';

import { $t } from '#/locales';

const routes: RouteRecordRaw[] = [
  {
    meta: {
      icon: 'lucide:layout-dashboard',
      order: -3,
      title: $t('page.lakehouse.workspace'),
    },
    name: 'LakehouseWorkspace',
    path: '/workspace',
    children: [
      {
        name: 'LakehouseOverview',
        path: '/lakehouse/overview',
        component: () => import('#/views/lakehouse/overview.vue'),
        meta: {
          affixTab: true,
          icon: 'lucide:gauge',
          title: $t('page.lakehouse.overview'),
        },
      },
      {
        name: 'LakehouseAIDiagnosis',
        path: '/lakehouse/ai-diagnosis',
        alias: ['/ai-diagnosis'],
        component: () => import('#/views/lakehouse/ai-diagnosis.vue'),
        meta: {
          hideInMenu: true,
          icon: 'lucide:stethoscope',
          title: $t('page.lakehouse.aiDiagnosis'),
        },
      },
      {
        // The access guard removes this route when the backend reports that
        // DSH is not configured. Keeping it in the source route table lets a
        // single frontend image work with either installation profile.
        name: 'LakehouseAIConsole',
        path: '/lakehouse/ai-console',
        component: () => import('#/views/lakehouse/ai-console.vue'),
        meta: {
          icon: 'lucide:bot',
          title: $t('page.lakehouse.aiConsole'),
        },
      },
    ],
  },
  {
    meta: {
      icon: 'lucide:database-zap',
      order: -2,
      title: $t('page.lakehouse.dataDev'),
    },
    name: 'LakehouseDataDev',
    path: '/data-dev',
    children: [
      {
        name: 'LakehouseSources',
        path: '/lakehouse/sources',
        component: () => import('#/views/lakehouse/sources.vue'),
        meta: {
          icon: 'lucide:database',
          title: $t('page.lakehouse.sources'),
        },
      },
      {
        name: 'LakehouseJobs',
        path: '/lakehouse/jobs',
        component: () => import('#/views/lakehouse/jobs.vue'),
        meta: {
          icon: 'lucide:repeat-2',
          title: $t('page.lakehouse.jobs'),
        },
      },
      {
        name: 'LakehouseDags',
        path: '/lakehouse/dags',
        alias: ['/dags'],
        component: () => import('#/views/lakehouse/dags.vue'),
        meta: {
          icon: 'lucide:workflow',
          title: $t('page.lakehouse.dags'),
        },
      },
      {
        name: 'LakehouseBackfill',
        path: '/lakehouse/backfill',
        alias: ['/backfill-sensors'],
        component: () => import('#/views/lakehouse/backfill.vue'),
        meta: {
          icon: 'lucide:history',
          title: $t('page.lakehouse.backfill'),
        },
      },
      {
        name: 'LakehouseSQL',
        path: '/lakehouse/sql',
        component: () => import('#/views/lakehouse/sql.vue'),
        meta: {
          icon: 'lucide:braces',
          title: $t('page.lakehouse.sql'),
        },
      },
    ],
  },
  {
    meta: {
      icon: 'lucide:table-2',
      order: -1,
      title: $t('page.lakehouse.dataAssets'),
    },
    name: 'LakehouseDataAssets',
    path: '/data-assets',
    children: [
      {
        name: 'LakehouseAssets',
        path: '/lakehouse/assets',
        component: () => import('#/views/lakehouse/assets.vue'),
        meta: {
          icon: 'lucide:layers',
          title: $t('page.lakehouse.assets'),
        },
      },
      {
        name: 'LakehouseLineage',
        path: '/lakehouse/lineage',
        alias: ['/lineage'],
        component: () => import('#/views/lakehouse/lineage-legacy.vue'),
        meta: {
          icon: 'lucide:share-2',
          title: $t('page.lakehouse.lineage'),
        },
      },
    ],
  },
  {
    meta: {
      icon: 'lucide:shield-check',
      order: 0,
      title: $t('page.lakehouse.governance'),
    },
    name: 'LakehouseGovernance',
    path: '/governance',
    children: [
      {
        name: 'LakehouseAccess',
        path: '/lakehouse/access',
        // Keep the legacy entry points working while the Vben routes are
        // rolled out. Existing bookmarks and the legacy shell use /access.
        alias: ['/access', '/permissions', '/lakehouse/permissions'],
        component: () => import('#/views/lakehouse/access.vue'),
        meta: {
          authority: ['super_admin', 'tenant_admin'],
          fullPathKey: false,
          icon: 'lucide:users-round',
          keepAlive: true,
          title: $t('page.lakehouse.access'),
        },
      },
      {
        name: 'LakehouseMasking',
        path: '/lakehouse/masking',
        redirect: (to) => ({
          path: '/lakehouse/access',
          query: {
            ...to.query,
            tab: 'groups',
          },
        }),
        meta: {
          authority: ['super_admin', 'tenant_admin'],
          hideInMenu: true,
          title: $t('page.lakehouse.masking'),
        },
      },
      {
        name: 'LakehouseAudit',
        path: '/lakehouse/audits',
        component: () => import('#/views/lakehouse/audit.vue'),
        meta: {
          authority: ['super_admin'],
          icon: 'lucide:scroll-text',
          title: $t('page.lakehouse.audit'),
        },
      },
      {
        name: 'LakehouseAmoro',
        path: '/lakehouse/amoro',
        component: () => import('#/views/lakehouse/amoro.vue'),
        meta: {
          authority: ['super_admin', 'tenant_admin'],
          icon: 'lucide:wand-sparkles',
          title: $t('page.lakehouse.amoro'),
        },
      },
    ],
  },
  {
    name: 'LakehouseDagDetail',
    path: '/lakehouse/dags/:dagId',
    alias: ['/dags/:dagId'],
    component: () => import('#/views/lakehouse/dag-detail.vue'),
    meta: {
      hideInMenu: true,
      title: $t('page.lakehouse.dagDetail'),
    },
  },
  {
    name: 'LakehouseJobDetail',
    path: '/lakehouse/jobs/:id',
    alias: ['/jobs/:id'],
    component: () => import('#/views/lakehouse/job-detail.vue'),
    meta: {
      hideInMenu: true,
      title: $t('page.lakehouse.jobDetail'),
    },
  },
  {
    name: 'LakehouseJobRuns',
    path: '/lakehouse/jobs/:id/runs',
    alias: ['/jobs/:id/runs'],
    redirect: (to) => ({
      path: `/lakehouse/jobs/${to.params.id}`,
      query: { ...to.query, tab: 'runs' },
    }),
    meta: {
      hideInMenu: true,
      title: $t('page.lakehouse.jobDetail'),
    },
  },
  {
    name: 'LakehouseJobConfig',
    path: '/lakehouse/jobs/:id/config',
    alias: ['/jobs/:id/config'],
    redirect: (to) => ({
      path: `/lakehouse/jobs/${to.params.id}`,
      query: { panel: 'config' },
    }),
    meta: {
      hideInMenu: true,
      title: $t('page.lakehouse.jobConfig'),
    },
  },
];

export default routes;

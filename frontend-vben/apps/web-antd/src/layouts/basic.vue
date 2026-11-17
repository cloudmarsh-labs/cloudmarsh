<script lang="ts" setup>
import type { NotificationItem } from '@vben/layouts';

import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import { AuthenticationLoginExpiredModal } from '@vben/common-ui';
import { VBEN_DOC_URL, VBEN_GITHUB_URL } from '@vben/constants';
import { useWatermark } from '@vben/hooks';
import { BookOpenText, CircleHelp, SvgGithubIcon } from '@vben/icons';
import {
  BasicLayout,
  LockScreen,
  Notification,
  UserDropdown,
} from '@vben/layouts';
import { preferences, usePreferences } from '@vben/preferences';
import { useAccessStore, useUserStore } from '@vben/stores';
import { openWindow } from '@vben/utils';

import { $t } from '#/locales';
import { useAuthStore } from '#/store';
import { api, type SyncJob } from '#/lakehouse-api';
import LoginForm from '#/views/_core/authentication/login.vue';
import TenantSwitcher from './widgets/tenant-switcher.vue';

const notifications = ref<NotificationItem[]>([]);
const readNotificationIds = new Set<string>();
const dismissedNotificationIds = new Set<string>();
let notificationTimer: number | undefined;

const router = useRouter();
const userStore = useUserStore();
const authStore = useAuthStore();
const accessStore = useAccessStore();
const { destroyWatermark, updateWatermark } = useWatermark();
const { isDark } = usePreferences();
const showDot = computed(() =>
  notifications.value.some((item) => !item.isRead),
);

function formatNotificationDate(value?: string) {
  if (!value) return '刚刚';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function failedJobNotification(job: SyncJob): NotificationItem | null {
  const run = job.lastRun;
  if (!run || run.status !== 'failed') return null;
  const id = `job-failed:${job.id}:${run.id}`;
  if (dismissedNotificationIds.has(id)) return null;
  return {
    id,
    avatar: preferences.app.defaultAvatar,
    date: formatNotificationDate(run.finishedAt ?? run.updatedAt ?? run.triggeredAt),
    isRead: readNotificationIds.has(id),
    link: `/lakehouse/jobs/${job.id}`,
    message: run.errorSummary || '最近一次运行失败，请查看运行记录和日志。',
    title: `任务失败：${job.name}`,
    occurredAt: run.finishedAt ?? run.updatedAt ?? run.triggeredAt ?? '',
  };
}

async function loadFailureNotifications() {
  try {
    const { items: jobList } = await api.getJobsPage(1, 20, {
      lastRunStatus: 'failed',
    });
    notifications.value = jobList
      .map(failedJobNotification)
      .filter((item): item is NotificationItem => item !== null)
      .sort(
        (left, right) =>
          new Date(String(right.occurredAt)).getTime() -
          new Date(String(left.occurredAt)).getTime(),
      )
      .slice(0, 20);
  } catch {
    // 通知组件不应阻断主页面，接口暂不可用时保留当前消息。
  }
}

const menus = computed(() => [
  {
    handler: () => {
      router.push({ name: 'Profile' });
    },
    icon: 'lucide:user',
    text: $t('page.auth.profile'),
  },
  {
    handler: () => {
      openWindow(VBEN_DOC_URL, {
        target: '_blank',
      });
    },
    icon: BookOpenText,
    text: $t('ui.widgets.document'),
  },
  {
    handler: () => {
      openWindow(VBEN_GITHUB_URL, {
        target: '_blank',
      });
    },
    icon: SvgGithubIcon,
    text: 'GitHub',
  },
  {
    handler: () => {
      openWindow(`${VBEN_GITHUB_URL}/issues`, {
        target: '_blank',
      });
    },
    icon: CircleHelp,
    text: $t('ui.widgets.qa'),
  },
]);

const avatar = computed(() => {
  return userStore.userInfo?.avatar ?? preferences.app.defaultAvatar;
});

async function handleLogout() {
  await authStore.logout(false);
}

function handleNoticeClear() {
  notifications.value.forEach((item) => dismissedNotificationIds.add(String(item.id)));
  notifications.value = [];
}

function markRead(id: number | string) {
  const item = notifications.value.find((item) => item.id === id);
  if (item) {
    readNotificationIds.add(String(id));
    item.isRead = true;
  }
}

function remove(id: number | string) {
  dismissedNotificationIds.add(String(id));
  notifications.value = notifications.value.filter((item) => item.id !== id);
}

function handleMakeAll() {
  notifications.value.forEach((item) => {
    readNotificationIds.add(String(item.id));
    item.isRead = true;
  });
}

const viewAll = () => {
  router.push('/lakehouse/jobs');
};

const handleClick = (item: NotificationItem) => {
  if (item.id) markRead(item.id);
  // 如果通知项有链接，点击时跳转
  if (item.link) {
    navigateTo(item.link, item.query, item.state);
  }
};

function navigateTo(
  link: string,
  query?: Record<string, any>,
  state?: Record<string, any>,
) {
  if (link.startsWith('http://') || link.startsWith('https://')) {
    // 外部链接，在新标签页打开
    window.open(link, '_blank');
  } else {
    // 内部路由链接，支持 query 参数和 state
    router.push({
      path: link,
      query: query || {},
      state,
    });
  }
}

watch(
  () => ({
    enable: preferences.app.watermark,
    content: preferences.app.watermarkContent,
    isDark: isDark.value,
  }),
  async ({ enable, content, isDark: isDarkValue }) => {
    if (enable) {
      const watermarkColor = isDarkValue
        ? 'rgba(255, 255, 255, 0.12)'
        : 'rgba(0, 0, 0, 0.12)';

      await updateWatermark({
        advancedStyle: {
          colorStops: [
            {
              color: watermarkColor,
              offset: 0,
            },
            {
              color: watermarkColor,
              offset: 1,
            },
          ],
          type: 'linear',
        },
        content:
          content ||
          `${userStore.userInfo?.username} - ${userStore.userInfo?.realName}`,
      });
    } else {
      destroyWatermark();
    }
  },
  {
    immediate: true,
  },
);

onMounted(() => {
  void loadFailureNotifications();
  notificationTimer = window.setInterval(loadFailureNotifications, 30_000);
});

onBeforeUnmount(() => {
  if (notificationTimer) window.clearInterval(notificationTimer);
});
</script>

<template>
  <BasicLayout @clear-preferences-and-logout="handleLogout">
    <template #header-right-40>
      <TenantSwitcher />
    </template>
    <template #user-dropdown>
      <UserDropdown
        :avatar
        :menus
        :text="userStore.userInfo?.realName"
        @logout="handleLogout"
        @clear-preferences-and-logout="handleLogout"
      />
    </template>
    <template #notification>
      <Notification
        :dot="showDot"
        :notifications="notifications"
        @clear="handleNoticeClear"
        @read="(item) => item.id && markRead(item.id)"
        @remove="(item) => item.id && remove(item.id)"
        @make-all="handleMakeAll"
        @on-click="handleClick"
        @view-all="viewAll"
      />
    </template>
    <template #extra>
      <AuthenticationLoginExpiredModal
        v-model:open="accessStore.loginExpired"
        :avatar
      >
        <LoginForm />
      </AuthenticationLoginExpiredModal>
    </template>
    <template #lock-screen>
      <LockScreen :avatar @to-login="handleLogout" />
    </template>
  </BasicLayout>
</template>

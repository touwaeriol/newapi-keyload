/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import {
  Activity,
  BookOpen,
  FileText,
  Radio,
  Server,
  Settings,
  User,
  Users,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { type SidebarData } from '@/components/layout/types'

/**
 * KeyDispatch navigation.
 * - supplier: 概括 / 渠道 / 使用日志 / 个人资料
 * - admin: + 用户管理 / 站点管理 / 系统设置 (group id 'admin' is filtered by role in use-sidebar-view)
 *   Admins are a superset of suppliers: they also own channels and see every user's channels.
 */
export function useSidebarData(): SidebarData {
  const { t } = useTranslation()

  return {
    navGroups: [
      {
        id: 'general',
        title: t('General'),
        items: [
          { title: '概括', url: '/dashboard/overview', activeUrls: ['/dashboard'], icon: Activity },
          { title: '渠道', url: '/channels', icon: Radio },
          { title: '使用日志', url: '/usage-logs/push', activeUrls: ['/usage-logs'], icon: FileText },
        ],
      },
      {
        id: 'personal',
        title: t('Personal'),
        items: [{ title: '个人资料', url: '/profile', icon: User }],
      },
      {
        id: 'admin',
        title: t('Admin'),
        items: [
          { title: '用户管理', url: '/users', icon: Users },
          { title: '站点管理', url: '/sites', activeUrls: ['/sites'], icon: Server },
          // the only new-api admin entry kept
          { title: '系统设置', url: '/system-settings/site', activeUrls: ['/system-settings'], icon: Settings },
        ],
      },
      {
        id: 'prototype',
        title: '原型',
        items: [{ title: '设计说明', url: '/design-notes', icon: BookOpen }],
      },
    ],
  }
}

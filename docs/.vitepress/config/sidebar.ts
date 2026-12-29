import type { DefaultTheme } from 'vitepress'
import { moduleSidebar } from './module-docs'

export const zhSidebar: DefaultTheme.Sidebar = {
  '/getting-started/': [
    {
      text: '快速开始',
      items: [
        { text: '概览', link: '/getting-started/' },
        { text: '安装与要求', link: '/getting-started/installation' },
        { text: '首次部署', link: '/getting-started/quick-start' }
      ]
    }
  ],
  '/guide/': [
    {
      text: '使用指南',
      items: [
        { text: '概览', link: '/guide/' },
        { text: '配置', link: '/guide/configuration' },
        { text: '服务生命周期', link: '/guide/service-lifecycle' },
        { text: '备份与恢复', link: '/guide/backup-and-restore' },
        { text: '迁移 identity-anchor OID', link: '/guide/migrate-identity-anchor-oid' },
        { text: '完整任务指南', link: '/guide/usage' }
      ]
    }
  ],
  '/operations/': [
    {
      text: '运维',
      items: [
        { text: '概览', link: '/operations/' },
        { text: '存储', link: '/operations/storage' },
        { text: '网络', link: '/operations/networking' },
        { text: '故障排查', link: '/operations/troubleshooting' },
        { text: 'Samba', link: '/operations/samba' },
        { text: 'Traefik', link: '/operations/traefik' }
      ]
    },
    {
      text: 'Runbook',
      collapsed: true,
      items: [
        { text: '挂载与格式化', link: '/operations/runbooks/mount' },
        { text: '特权 helper', link: '/operations/runbooks/privileged-helper' },
        { text: 'samba-tool 用户与组管理', link: '/operations/runbooks/samba-tool-user-management' },
        { text: 'Nextcloud 旧 LDAP UID 迁移', link: '/operations/runbooks/nextcloud-legacy-uid-migration' }
      ]
    }
  ],
  '/reference/': [
    {
      text: '参考',
      items: [
        { text: '概览', link: '/reference/' },
        { text: '配置结构', link: '/reference/configuration' },
        { text: '`anasd` 服务配置', link: '/reference/anasd-service-configuration' },
        { text: 'Module 目录', link: '/reference/modules' },
        { text: 'Module 专属命令', link: '/reference/module-commands' },
        { text: 'Module 时区与语言', link: '/reference/module-localization' },
        { text: '界面语言支持', link: '/reference/interface-languages' },
        { text: 'Module 环境变量', link: '/reference/module-environment-variables' },
        { text: 'Module IAM / OIDC 支持', link: '/reference/module-iam-support' },
        { text: 'CLI JSON 契约', link: '/reference/contracts/' },
        { text: 'mail_access Contract', link: '/reference/module-contracts/mail_access' },
        { text: 'file_access Contract', link: '/reference/module-contracts/file_access' },
        { text: 'object_storage Contract', link: '/reference/module-contracts/object_storage' },
        { text: 'relational_database Contract', link: '/reference/module-contracts/relational_database' },
        { text: 'identity Contract', link: '/reference/module-contracts/identity' },
        { text: 'certificate Contract', link: '/reference/module-contracts/certificate' },
        { text: 'compute Contract', link: '/reference/module-contracts/compute' }
      ]
    },
    {
      text: 'Module',
      collapsed: true,
      items: moduleSidebar(false)
    }
  ],
  '/developer/': [
    {
      text: '开发者指南',
      items: [
        { text: '概览', link: '/developer/' },
        { text: '仓库结构', link: '/developer/repository-layout' },
        { text: 'Module 开发', link: '/developer/module-development' },
        { text: 'Samba FS 文件接入规范', link: '/developer/samba-fs-file-access' },
        { text: 'Capability 开发标准', link: '/developer/capability-development' },
        { text: 'Module 设计检查表', link: '/developer/module-design-checklist' },
        { text: 'Module 文档规范', link: '/developer/module-documentation' },
        { text: 'Contract 文档规范', link: '/developer/contract-documentation' },
        { text: 'Module 升级 SOP', link: '/developer/module-upgrade-sop' },
        { text: 'Module 升级检查表', link: '/developer/module-upgrade-checklist' },
        { text: '与 Forgejo 互操作基线', link: '/developer/forgejo-interop' },
        { text: '测试', link: '/developer/testing' },
        { text: '镜像发布', link: '/developer/release' },
        { text: '中国大陆构建与发行', link: '/developer/china-mainland-build-and-distribution' },
        { text: '需求编写规范', link: '/developer/requirement-authoring' },
        { text: '应用研究文档规范', link: '/developer/research-document-standard' },
        { text: 'Changelog 规范', link: '/developer/changelog-standard' },
        { text: '文档写作标准', link: '/developer/documentation-standard' },
        { text: '文档站点', link: '/developer/documentation' }
      ]
    }
  ],
  '/architecture/': [
    {
      text: '架构与设计',
      items: [
        { text: '设计索引', link: '/architecture/' },
        { text: 'Module、Contract 与 Resource', link: '/architecture/module-contract-resource-design' },
        { text: '关系数据库扩展生命周期', link: '/architecture/relational-database-extension-lifecycle' },
        { text: 'Immich Module', link: '/architecture/immich-module-design' },
        { text: 'Module 专属命令能力设计', link: '/architecture/module-command-capability-design' },
        { text: '管理员账号系统', link: '/architecture/admin-account-system' },
        { text: 'Samba AD 用户与组规范', link: '/architecture/samba-ad-user-planning' },
        { text: 'Samba 身份锚点', link: '/architecture/samba-identity-anchor' },
        { text: 'IAM 能力', link: '/architecture/iam-capability-design' },
        { text: 'IAM 退出与撤权契约', link: '/architecture/iam-logout-revocation' },
        { text: '应用目录', link: '/architecture/app-catalog-design' },
        { text: 'anasd 服务 API', link: '/architecture/service-api' },
        { text: '独立用户门户', link: '/architecture/user-portal-design' },
        { text: '门户会话与临时反馈', link: '/architecture/portal-session-feedback' },
        { text: '用户通知与门户公告（提案）', link: '/architecture/portal-notifications' },
        { text: '门户账号、邮箱与域级管理', link: '/architecture/portal-account-mail-administration' },
        { text: '动态 DNS', link: '/architecture/dynamic-dns-capability-design' },
        { text: 'Object Storage 能力', link: '/architecture/object-storage-capability-design' },
        { text: 'userdata 统一文件接入（待实现）', link: '/architecture/userdata-file-access' },
        { text: '用户私有文件区（提案）', link: '/architecture/user-private-files' },
        { text: 'Gopeed 用户独立实例（提案）', link: '/architecture/gopeed-integration' },
        { text: '每用户实例框架（提案）', link: '/architecture/user-instances' },
        { text: 'Forgejo Module', link: '/architecture/forgejo-module-design' },
        { text: 'Immich Module 接入', link: '/architecture/immich-module-design' },
        { text: 'Module 资源运行方式（下一版本）', link: '/architecture/module-resource-profiles' },
        { text: 'Incus 宿主供给与镜像烘焙', link: '/architecture/incus-host-provisioning' },
        { text: '统一动作 ABI', link: '/architecture/action-abi' },
        { text: '远端备份与异地容灾', link: '/architecture/remote-backup-and-dr' },
        { text: '日志与可观测性', link: '/architecture/observability-and-logs' },
        { text: '宿主特权动作通道', link: '/architecture/host-action-channel' },
        { text: 'AI Agent 编排', link: '/architecture/ai-agent-orchestration-design' },
        { text: '凭据轮换', link: '/architecture/credential-rotation' },
        { text: '运行时与发布状态', link: '/architecture/runtime-release-state-design' },
        { text: '配置状态生命周期', link: '/architecture/config-state-lifecycle' },
        { text: '管理控制台界面改版（部分实施）', link: '/architecture/console-redesign' }
      ]
    }
  ],
  '/research/': [
    {
      text: '研究与选型',
      items: [{ text: '索引', link: '/research/' }]
    },
    {
      text: '应用与产品选型',
      items: [
        { text: '邮件 Module 免费与低成本托管', link: '/research/mail-low-cost-hosting' },
        { text: 'agentes.chat 功能与接入', link: '/research/agentes-chat-integration' },
        { text: '个人 AI Agent 与 ANAS 接入', link: '/research/personal-ai-agent-anas-integration' },
        { text: 'Web 下载器与用户隔离', link: '/research/web-downloader-anas-integration' },
        { text: '下载后端替代与 aria2', link: '/research/downloader-backend-alternatives' },
        { text: 'Mastodon 相关自部署服务', link: '/research/mastodon-related-self-hosted-services-research' },
        { text: '自部署 IAM 与 ANAS 适配', link: '/research/self-hosted-open-source-iam-research' },
        { text: 'BIND 9 Web 管理工具', link: '/research/bind9-open-source-web-management-research' },
        { text: '自部署邮件服务', link: '/research/self-hosted-open-source-mail-services-research' },
        { text: '邮件服务器与 ANAS 适配', link: '/research/mail-server-anas-integration-research' },
        { text: 'Webmail 界面与 DMS、ANAS 适配', link: '/research/self-hosted-webmail-ui-research' },
        { text: '自部署邮件转发', link: '/research/self-hosted-open-source-email-forwarding-research' },
        { text: '托管邮件转发服务比较', link: '/research/hosted-email-forwarding-services-research' },
        { text: 'S3 兼容存储', link: '/research/self-hosted-open-source-s3-compatible-storage-research' },
        { text: '自部署 Git 服务', link: '/research/self-hosted-open-source-git-services-research' },
        { text: 'Super Productivity 同类项目', link: '/research/super-productivity-alternatives-research' },
        { text: '自部署笔记应用', link: '/research/self-hosted-open-source-notes-research' },
        { text: '自部署 Kanban 应用', link: '/research/self-hosted-open-source-kanban-research' }
      ]
    },
    {
      text: '功能与集成可行性',
      items: [
        { text: '通知项目、免密与 Module 接入', link: '/research/portal-notifications-feasibility' },
        { text: 'Apprise 与每用户 IM 绑定', link: '/research/portal-apprise-integration' },
        { text: '邮件托管、别名与 Module 读取', link: '/research/mail-routing-alias-and-module-access' },
        { text: '邮件管理中间层与门户集成', link: '/research/mail-management-layer-feasibility' },
        { text: 'Docker / Podman 兼容性', link: '/research/docker-podman-compatibility' },
        { text: 'Casdoor 应用目录与权限过滤', link: '/research/casdoor-app-catalog' },
        { text: '用户门户身份与目录能力', link: '/research/user-portal-identity-capabilities' },
        { text: 'Casdoor 目录主体标识符', link: '/research/casdoor-directory-subject' },
        { text: 'Immich 接入可行性', link: '/research/immich-module-integration' },
        { text: 'Jellyfin 接入可行性', link: '/research/jellyfin-integration' },
        { text: 'LLNG Passkey 与 Samba 边界', link: '/research/llng-passkey-webauthn-samba-sharing' },
        { text: 'IAM 登出与会话同步', link: '/research/iam-logout-application-session-sync' },
        { text: 'Super Productivity Nextcloud SSO', link: '/research/super-productivity-nextcloud-sso-sync-research' },
        { text: 'Nextcloud 搜索方案', link: '/research/nextcloud-search-solution-research' },
        { text: '看板与 AI Agent', link: '/research/kanban-ai-agent-integration-research' }
      ]
    }
  ],
  '/governance/': [
    {
      text: '项目治理',
      items: [
        { text: '概览', link: '/governance/' },
        { text: 'IANA PEN 与 OID 管理', link: '/governance/iana-pen-application' },
        { text: 'OID 注册表', link: '/governance/oid-registry' }
      ]
    }
  ]
}

export const enSidebar: DefaultTheme.Sidebar = {
  '/en/getting-started/': [
    {
      text: 'Getting Started',
      items: [
        { text: 'Overview', link: '/en/getting-started/' },
        { text: 'Installation', link: '/en/getting-started/installation' },
        { text: 'First deployment', link: '/en/getting-started/quick-start' }
      ]
    }
  ],
  '/en/guide/': [
    {
      text: 'User Guide',
      items: [
        { text: 'Overview', link: '/en/guide/' },
        { text: 'Configuration', link: '/en/guide/configuration' },
        { text: 'Service lifecycle', link: '/en/guide/service-lifecycle' },
        { text: 'Backup and restore', link: '/en/guide/backup-and-restore' },
        { text: 'Migrate the identity-anchor OID', link: '/en/guide/migrate-identity-anchor-oid' },
        { text: 'Complete task guide', link: '/en/guide/usage' }
      ]
    }
  ],
  '/en/operations/': [
    {
      text: 'Operations',
      items: [
        { text: 'Overview', link: '/en/operations/' },
        { text: 'Storage', link: '/en/operations/storage' },
        { text: 'Networking', link: '/en/operations/networking' },
        { text: 'Troubleshooting', link: '/en/operations/troubleshooting' },
        { text: 'samba-tool user and group management', link: '/en/operations/runbooks/samba-tool-user-management' },
        { text: 'Migrate a legacy Nextcloud LDAP UID', link: '/en/operations/runbooks/nextcloud-legacy-uid-migration' },
        { text: 'Traefik', link: '/en/operations/traefik' }
      ]
    }
  ],
  '/en/reference/': [
    {
      text: 'Reference',
      items: [
        { text: 'Overview', link: '/en/reference/' },
        { text: 'Configuration structure', link: '/en/reference/configuration' },
        { text: '`anasd` service configuration', link: '/en/reference/anasd-service-configuration' },
        { text: 'CLI JSON contracts', link: '/en/reference/contracts/' },
        { text: 'Module catalog', link: '/en/reference/modules' },
        { text: 'Module-specific commands', link: '/en/reference/module-commands' },
        { text: 'Module environment variables', link: '/en/reference/module-environment-variables' },
        { text: 'Module timezone and language', link: '/en/reference/module-localization' },
        { text: 'Interface languages', link: '/en/reference/interface-languages' },
        { text: 'Module IAM and OIDC support', link: '/en/reference/module-iam-support' },
        { text: 'mail_access Contract', link: '/en/reference/module-contracts/mail_access' },
        { text: 'file_access Contract', link: '/en/reference/module-contracts/file_access' },
        { text: 'object_storage Contract', link: '/en/reference/module-contracts/object_storage' },
        { text: 'relational_database Contract', link: '/en/reference/module-contracts/relational_database' },
        { text: 'identity Contract', link: '/en/reference/module-contracts/identity' },
        { text: 'certificate Contract', link: '/en/reference/module-contracts/certificate' },
        { text: 'compute Contract', link: '/en/reference/module-contracts/compute' }
      ]
    },
    {
      text: 'Modules',
      collapsed: true,
      items: moduleSidebar(true)
    }
  ],
  '/en/developer/': [
    {
      text: 'Developer Guide',
      items: [
        { text: 'Overview', link: '/en/developer/' },
        { text: 'Repository layout', link: '/en/developer/repository-layout' },
        { text: 'Module development', link: '/en/developer/module-development' },
        { text: 'Samba FS file access', link: '/en/developer/samba-fs-file-access' },
        { text: 'Module design checklist', link: '/en/developer/module-design-checklist' },
        { text: 'Module documentation standard', link: '/en/developer/module-documentation' },
        { text: 'Contract documentation standard', link: '/en/developer/contract-documentation' },
        { text: 'Module upgrade SOP', link: '/en/developer/module-upgrade-sop' },
        { text: 'Module upgrade checklist', link: '/en/developer/module-upgrade-checklist' },
        { text: 'Testing', link: '/en/developer/testing' },
        { text: 'Image releases', link: '/en/developer/release' },
        { text: 'Changelog standard', link: '/en/developer/changelog-standard' },
        { text: 'Documentation standard', link: '/en/developer/documentation-standard' },
        { text: 'Documentation site', link: '/en/developer/documentation' }
      ]
    }
  ],
  '/en/architecture/': [
    {
      text: 'Architecture',
      items: [
        { text: 'Overview', link: '/en/architecture/' },
        { text: 'Immich integration (Chinese)', link: '/architecture/immich-module-design' },
        { text: 'Module resource modes: next release (Chinese)', link: '/architecture/module-resource-profiles' },
        { text: 'Core implementation standard', link: '/en/architecture/core-implementation-standard' },
        { text: 'Module, Contract, Resource', link: '/en/architecture/module-contract-resource-design' },
        { text: 'Database extension lifecycle (Chinese)', link: '/architecture/relational-database-extension-lifecycle' },
        { text: 'Immich Module (Chinese)', link: '/architecture/immich-module-design' },
        { text: 'IAM capability design', link: '/en/architecture/iam-capability-design' },
        { text: 'IAM logout and revocation contract', link: '/en/architecture/iam-logout-revocation' },
        { text: 'User portal design (Chinese)', link: '/architecture/user-portal-design' },
        { text: 'Admin console redesign: partial (Chinese)', link: '/architecture/console-redesign' },
        { text: 'anasd service APIs', link: '/en/architecture/service-api' },
        { text: 'Portal accounts, mail and domain administration (Chinese)', link: '/architecture/portal-account-mail-administration' },
        { text: 'Object storage capability design', link: '/en/architecture/object-storage-capability-design' },
        { text: 'Unified userdata access (Chinese)', link: '/architecture/userdata-file-access' },
        { text: 'User private files: proposal (Chinese)', link: '/architecture/user-private-files' },
        { text: 'Per-user instance framework: proposal (Chinese)', link: '/architecture/user-instances' },
        { text: 'Gopeed per-user integration: proposal (Chinese)', link: '/architecture/gopeed-integration' }
      ]
    }
  ],
  '/en/research/': [
    {
      text: 'Research',
      items: [
        { text: 'Overview', link: '/en/research/' },
        { text: 'Low-cost hosting for ANAS Mail (Chinese)', link: '/research/mail-low-cost-hosting' },
        { text: 'agentes.chat integration (Chinese)', link: '/research/agentes-chat-integration' },
        { text: 'Personal AI agents and ANAS integration (Chinese)', link: '/research/personal-ai-agent-anas-integration' },
        { text: 'Web downloaders and user isolation (Chinese)', link: '/research/web-downloader-anas-integration' },
        { text: 'Downloader backend alternatives (Chinese)', link: '/research/downloader-backend-alternatives' },
        { text: 'Notifications, passwordless login and Modules (Chinese)', link: '/research/portal-notifications-feasibility' },
        { text: 'Apprise and per-user IM binding (Chinese)', link: '/research/portal-apprise-integration' },
        { text: 'Docker / Podman compatibility (Chinese)', link: '/research/docker-podman-compatibility' },
        { text: 'Casdoor application catalog (Chinese)', link: '/research/casdoor-app-catalog' },
        { text: 'User portal identity capabilities (Chinese)', link: '/research/user-portal-identity-capabilities' },
        { text: 'Mail servers and ANAS integration (Chinese)', link: '/research/mail-server-anas-integration-research' },
        { text: 'Webmail UIs with DMS and ANAS (Chinese)', link: '/research/self-hosted-webmail-ui-research' },
        { text: 'Hosted email forwarding (Chinese)', link: '/research/hosted-email-forwarding-services-research' },
        { text: 'Mail aliases and Module access (Chinese)', link: '/research/mail-routing-alias-and-module-access' },
        { text: 'Mail management layer and portal (Chinese)', link: '/research/mail-management-layer-feasibility' },
        { text: 'Casdoor directory subject feasibility (Chinese)', link: '/research/casdoor-directory-subject' },
        { text: 'Immich integration feasibility (Chinese)', link: '/research/immich-module-integration' },
        { text: 'Jellyfin integration feasibility (Chinese)', link: '/research/jellyfin-integration' }
      ]
    }
  ],
  '/en/governance/': [
    {
      text: 'Project governance',
      items: [
        { text: 'Overview', link: '/en/governance/' },
        { text: 'IANA PEN and OID management', link: '/en/governance/iana-pen-application' },
        { text: 'OID registry', link: '/en/governance/oid-registry' }
      ]
    }
  ]
}

---
name: "ANAS · 私有云设计系统"
description: "ANAS 私有云 Web 工作台与管理控制台设计系统：浅色暖灰基底、墨蓝文本层级、深青绿主操作、细分隔线与克制圆角。"
---

## Overview

ANAS 是一套面向个人与家庭实验室（Home Lab）的私有云 Web 工作台与系统管理平台。整体视觉追求**冷静、克制、清晰、可信赖**的工程质感，避免一切营销装饰与视觉噪音。

- **品牌标识**：由简洁几何线条构成的 **A** 字形标识，在顶栏、初始化向导与管理控制台保持一致比例与深青绿/墨蓝双色表现。
- **设计风格**：现代实用主义（Modern Utilitarian），以浅色暖灰为纸面基底，墨蓝色构建清晰的中文信息层级，深青绿色专用于主行动按钮与关键激活态，配合 1px 细分隔线与极轻盈的表面层级。
- **使用原则**：所有页面严格遵循 8px 间距网格、克制的圆角（6px–12px）与极轻阴影，不出现营销横幅、装饰性图表或虚构状态。

## Colors

色彩系统以**浅色暖灰（Warm Gray）**为空间基底，**墨蓝（Ink Blue）**承担全部文本与结构重心，**深青绿（Deep Teal）**作为唯一主行动色，状态色仅用于系统健康、任务与告警语义。

- **Primary（深青绿）**：`#0F5C58`，用于主按钮、关键激活导航与选中态，搭配纯白文字确保对比度达标。
- **Ink Blue（墨蓝）**：用于标题、正文与次级说明，形成温和而锐利的可读性。
- **Warm Gray Surfaces（暖灰表面）**：从 `#F6F4EF` 页面底色到 `#FFFFFF` 卡片表面，通过微弱明度差与 1px 暖灰细线区分层级。

```yaml
colors:
  light:
    primary: "#0F5C58"
    on-primary: "#FFFFFF"
    primary-hover: "#0A4643"
    primary-container: "#E0EFED"
    on-primary-container: "#093B38"
    secondary: "#243B55"
    on-secondary: "#FFFFFF"
    secondary-container: "#E3EAF2"
    on-secondary-container: "#182B40"
    surface: "#F6F4EF"
    surface-dim: "#EAE6DD"
    surface-bright: "#FAF9F6"
    surface-container-lowest: "#FFFFFF"
    surface-container-low: "#F1EEE8"
    surface-container: "#EBE7DF"
    surface-container-high: "#E4DFD5"
    on-surface: "#182B40"
    on-surface-variant: "#4A5B70"
    outline: "#7D8896"
    outline-variant: "#DEDAD0"
    success: "#166534"
    on-success: "#FFFFFF"
    success-container: "#DCFCE7"
    on-success-container: "#14532D"
    warning: "#B45309"
    on-warning: "#FFFFFF"
    warning-container: "#FEF3C7"
    on-warning-container: "#78350F"
    error: "#B91C1C"
    on-error: "#FFFFFF"
    error-container: "#FEE2E2"
    on-error-container: "#7F1D1D"
  dark:
    primary: "#2DD4BF"
    on-primary: "#052925"
    primary-hover: "#5EEAD4"
    primary-container: "#113B3B"
    on-primary-container: "#86EAE0"
    secondary: "#93C5FD"
    on-secondary: "#0B2239"
    secondary-container: "#1E324B"
    on-secondary-container: "#DCE8F8"
    surface: "#0E1724"
    surface-dim: "#0A111B"
    surface-bright: "#162233"
    surface-container-lowest: "#131E2E"
    surface-container-low: "#192639"
    surface-container: "#1F2E44"
    surface-container-high: "#263750"
    on-surface: "#EEF2F7"
    on-surface-variant: "#9FB0C4"
    outline: "#6F8299"
    outline-variant: "#2A3B52"
    success: "#4ADE80"
    on-success: "#052E16"
    success-container: "#113825"
    on-success-container: "#BBF7D0"
    warning: "#FBBF24"
    on-warning: "#3B1D00"
    warning-container: "#3D2810"
    on-warning-container: "#FDE68A"
    error: "#F87171"
    on-error: "#450A0A"
    error-container: "#3F1519"
    on-error-container: "#FECACA"
```

## Typography

中文界面优先保证字重对比与行高呼吸感。**Noto Sans SC** 承担全部中文标题与正文排版，**Source Code Pro** 承担邮箱地址、命令、版本号、时间戳与路径等技术信息，配合 `tabular-nums` 对齐数值。

```yaml
typography:
  display-lg:
    fontFamily: "Noto Sans SC"
    fontSize: 36px
    fontWeight: 600
    lineHeight: 44px
    letterSpacing: -0.5px
  display-lg-mobile:
    fontFamily: "Noto Sans SC"
    fontSize: 28px
    fontWeight: 600
    lineHeight: 36px
    letterSpacing: -0.25px
  headline-lg:
    fontFamily: "Noto Sans SC"
    fontSize: 24px
    fontWeight: 600
    lineHeight: 32px
    letterSpacing: -0.25px
  headline-md:
    fontFamily: "Noto Sans SC"
    fontSize: 18px
    fontWeight: 600
    lineHeight: 26px
    letterSpacing: 0px
  title-md:
    fontFamily: "Noto Sans SC"
    fontSize: 15px
    fontWeight: 600
    lineHeight: 22px
    letterSpacing: 0px
  body-md:
    fontFamily: "Noto Sans SC"
    fontSize: 14px
    fontWeight: 400
    lineHeight: 22px
    letterSpacing: 0px
  body-sm:
    fontFamily: "Noto Sans SC"
    fontSize: 13px
    fontWeight: 400
    lineHeight: 20px
    letterSpacing: 0px
  label-lg:
    fontFamily: "Noto Sans SC"
    fontSize: 14px
    fontWeight: 500
    lineHeight: 20px
    letterSpacing: 0px
  label-sm:
    fontFamily: "Noto Sans SC"
    fontSize: 12px
    fontWeight: 500
    lineHeight: 16px
    letterSpacing: 0.1px
  mono-sm:
    fontFamily: "Source Code Pro"
    fontSize: 12px
    fontWeight: 500
    lineHeight: 18px
    letterSpacing: 0px
```

## Layout & Spacing

严格执行 **8px 间距体系**（含 4px 半步微调）。桌面端标准画布为 `1440×960`：
- **Portal 与邮箱选择页**：采用居中定宽容器（最大宽度 `1120px`–`1200px`），左右保留充足暖灰留白。
- **初始化向导**：独立居中单栏卡片（宽度 `680px`–`720px`），顶部无多余导航，聚焦三步流程。
- **管理控制台**：左侧固定宽度导航栏（`240px`），右侧弹性主内容区，内边距 `24px`–`32px`。

```yaml
spacing:
  xs: 4px
  sm: 8px
  md: 16px
  lg: 24px
  xl: 32px
  2xl: 48px
```

## Elevation & Depth

采用**低对比度细分隔线 + 极克制阴影**的扁平分层策略：
- 卡片与面板以 `surface-container-lowest`（`#FFFFFF`）置于 `surface`（`#F6F4EF`）之上，边缘使用 `1px solid outline-variant`（`#DEDAD0`）界定。
- 阴影仅用于可交互浮层或主工作区容器的微弱抬升（如 `0 1px 2px rgba(24, 43, 64, 0.04)`），绝不使用重阴影或玻璃模糊。

## Shapes

圆角克制、统一，避免过度圆润的消费级胶囊感。

```yaml
rounded:
  sm: 4px
  DEFAULT: 8px
  md: 8px
  lg: 12px
  full: 9999px
```

## Motion & Micro-interaction

动效干脆利落、无多余弹性。交互反馈在 `120ms` 内完成，仅对颜色、透明度与微位移进行过渡，不触发布局重排。

```yaml
motion:
  state-change:
    duration: 120ms
    delay: 0ms
    timingFunction: ease-out
  surface-enter:
    duration: 200ms
    delay: 0ms
    timingFunction: cubic-bezier(0.2, 0, 0, 1)
```

## Voice & Content Strategy

- **语气**：直接、客观、准确。使用简体中文工程术语（如“工作区”、“快照”、“别名”、“附加邮箱”、“待部署变更”），杜绝营销修辞。
- **按钮文案**：采用“动词 + 对象”结构，如“生成修复计划”、“重新检查”、“打开邮箱”、“立即部署”。
- **数值与时间**：时间、版本号、存储容量与倒计时统一使用等宽数字对齐。

## Components

Component implementations live as individual HTML sticker sheet files in
`components/`. Each file contains the canonical, styled HTML components with
`<!-- COMPONENT: name -->` comment markers. Read each file before use.

- **Badge** → `@components/badge.html` — `badge-numeric`, `badge-dot`
- **Button** → `@components/button.html` — `button-primary`, `button-icon`, `button-with-icon`
- **Card** → `@components/card.html` — `card-elevated`, `card-action`, `card-interactive`, `card-interactive-2`
- **Input Field** → `@components/input-field.html` — `input-field-text`, `input-field-icon`

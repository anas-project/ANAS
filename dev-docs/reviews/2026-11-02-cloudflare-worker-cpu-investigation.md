# Cloudflare Worker CPU 超限只读排查

日期：2026-11-02（Asia/Singapore）。仅查询，不部署、不修改或删除云资源。

## 已观察事实

通过已登录 Cloudflare 控制台核查账号 `aa7aa9753a4fffabb1d6536bcf62fb95`：

- Workers 和 Pages 全部显示，搜索为空，清单 `Showing 1-2 of 2`：仅 `sublink-worker`、`frosty-tooth-801c`。当前没有 mail 测试 Worker。
- 两个 Worker 的设置均显示「未配置 cron 触发器」「未配置队列消费者」「没有路由规则向此 Worker 发送电子邮件」。当前未观察到残留测试 Cron。
- `frosty-tooth-801c` 绑定 `bengbu.cc.cd`，当前部署 `4a0d755f`，控制台显示约六个月前部署，绑定 KV `benbu`；不是当前 mail Worker/R2 候选部署。
- 该 Worker 过去七天约 63.03k 次调用、6.78k 次错误，CPU 超限图例约 5k，另有约 2k Load Shed。图例为控制台取整显示，不能作为精确次数。
- 查询时过去 24 小时 CPU 超限为 2 次；其余约 662–666 次错误为 Load Shed，数量随滚动窗口变化，不能把总错误数视作 CPU 超限数。
- `sublink-worker` 过去七天显示调用 0、错误 0、CPU 超限 0（无数据）；部署约五个月前。
- 用户提供的告警邮件在 Gmail 显示发送于 2026-11-01 22:03。按新加坡时区查询 `2026-10-31 22:03` 至 `2026-11-01 22:03`，`frosty-tooth-801c` 为 11.42k 次调用、574 次 CPU 超限、679 次 Load Shed。
- 旧本地 mail 测试令牌的官方 verify 结果为 expired，到期 `2026-10-31T15:59:59Z`；Worker 列表 API 返回 401。随后使用控制台查询，没有创建或扩大 API 令牌权限。

## 结论和边界

现存 Worker 中，观察到的 CPU 超限来源是既有 `frosty-tooth-801c`；没有当前 mail 测试 Worker 或 Cron 残留证据。此前仅据每分钟调用次数推测 mail 定时任务，不能作为归因依据。

邮件的账号级「1,000+」与按发送时刻回推窗口的 574 次不一致，邮件未给出精确聚合起止时间。尚未获得对应告警批次及已删除 Worker 的历史逐项统计，因此不能宣称完全复原这封告警，也不能绝对排除已删除测试 Worker 在历史统计中的贡献。统计延迟或不同聚合窗口仅是待验证解释。

## 后续

如需精确归因邮件中的全部次数，须取得告警实际统计窗口及包含已删除 Worker 的账号历史指标。若处理当前已观察问题，应单独检查 `frosty-tooth-801c` 的 CPU 超限调用与 Load Shed；本轮未修改其代码或套餐。

控制台入口：[Worker 指标](https://dash.cloudflare.com/aa7aa9753a4fffabb1d6536bcf62fb95/workers/services/view/frosty-tooth-801c/production/metrics)、[全部 Worker](https://dash.cloudflare.com/aa7aa9753a4fffabb1d6536bcf62fb95/workers-and-pages)。未保存邮件正文、令牌或运行时变量到此报告。

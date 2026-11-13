# 固定 DMS 的应用只读与撤销验证设计

状态：本文保留2026-11-01固定后端原型设计；正式Webhook订阅、内容与撤销接口已另行实现并于2026-11-04验收，本页不作为当前应用IMAP接口。原型结果记录在[邮件访问专项计划](https://github.com/anas-project/ANAS/blob/master/dev-docs/plans/archived/mail-access.md)，不据此关闭记账邮件接入要求。
日期：2026-11-01

## 1. 本轮边界

继续[邮箱访问契约](mail-access-contract.md)的 M0：先验证已有邮件后端能否执行只读和按委托断开连接，暂不冻结应用登记、用户授权页面、后台授权期限、同步范围或 Contract schema。整个邮件接入仍涉及多个权限与恢复环节；本轮原型复杂度为中等，只有固定 DMS 内的 Dovecot、合成内省夹具和协议测试。没有增加正式服务或 Go 依赖。

复用 DMS 16.0.1 固定镜像 `sha256:d0fe7668defe157aad57ea31b1707ad1e2fb57d7a91bdf17cbdf876549946c86`；其中实际 Dovecot 版本由现场命令核对。原型通过覆盖配置启动真实 Dovecot，不使用生产邮箱、目录或协议秘密。合成内省只表达预设凭据状态，不替代真实 IAM、用户同意、签发、刷新和持久撤销。

## 2. 待验证的权限接线

保留当前单邮箱协议用户名，不增加共享主密码或一批虚拟邮箱。OAuth 内省继续验证当前请求的协议、邮箱与凭据；应用读取和正常 Webmail 使用不同凭据。服务端返回受控的权限组和连接标识，客户端不能自报这些字段。

验证接线使用 Dovecot ACL（邮箱操作权限），将普通 owner 的默认权限限制为 `lr`：允许列出和读取。只有正常 Webmail 凭据获得独立的读写权限组；字段缺失或未知组不能恢复完整 owner 权限。文件内 ACL 不作为提升应用权限的来源。正式接入若采用此方案，须只作用于相关 IMAP 路径，单独回归投递、管理命令及现有 Webmail 权限。

原型已实际验证该权限映射，不能据此声明正式 Module 支持只读。ACL 的读取、标记、插入、删除和权限管理分别有对应权利，见 [Dovecot 2.4.1 ACL 文档](https://doc.dovecot.org/2.4.1/core/plugins/acl.html)。协议测试必须绕过测试客户端自带的 READ-ONLY 保护，实际把写命令发送到服务器。

现有 `modules/mail/dms/runtime.go` 已把 `anas_sid` 和 `anas_context` 交给 Dovecot；`adapter.go` 按受控字段执行 `doveadm kick`。原型为每个应用委托及正常会话分配不同连接标识，检查按标识断开是否只影响对应连接。固定版本支持按 `user_*` 字段定位，见 [Dovecot 2.4.1 kick 文档](https://doc.dovecot.org/2.4.1/core/man/doveadm-kick.1.html)。

## 3. 实验输入与判定

准备同一邮箱上的应用 A、应用 B、正常读写会话，以及另一邮箱。通过真实 TLS 和 XOAUTH2 连接；测试证书为本轮自签 CA，客户端显式信任并验证，不关闭 TLS 检查。内省端点也使用 TLS；认证字段映射参考[固定版本 OAuth2 文档](https://doc.dovecot.org/2.4.1/core/config/auth/databases/oauth2.html)。

| 检查 | 观察 |
| --- | --- |
| 正常读取 | 通过 IMAP 保存并读取合成 MIME 与二进制附件，核对完整字节和摘要 |
| 邮箱范围 | 用 A 凭据替换目标为另一邮箱，必须拒绝登录 |
| 实际写命令 | 改 Seen／Flagged／Deleted、追加、复制、移动、建／删／改名文件夹、改 ACL、清除；分别保存状态响应与实际邮箱状态 |
| 读取副作用 | 即使发送非 PEEK 的正文读取，也核对正常用户看到的 Seen 状态 |
| 订阅操作 | 额外观察 SUBSCRIBE／UNSUBSCRIBE 是否仍修改用户订阅；不能把成功响应隐藏在只读结论中 |
| 选择性断开 | 模拟内省拒绝 A 的新登录，再按 A 标识断开已有连接；检查 A 后续命令失败，B 与正常连接继续成功 |
| 正常写入对照 | 限制及撤销之后，正常用户仍能改标记并创建文件夹 |

记录真实响应和前后状态，不以“连接成功”“scope=read”或测试客户端拒绝命令当成服务端通过。若服务器返回成功但实际未修改，分别记录协议响应和状态，不自行放宽既有拒写判据。原型缺少实际 SMTP、授权及持久撤权，相关整项验收继续未完成。

## 4. 已验证的补充配置和响应边界

仅设置默认 `lr` 不足：原型中仍能创建根文件夹。加入 `acl_defaults_from_inbox = yes` 后，根和子文件夹创建均被拒绝。只关闭命名空间的订阅功能会导致应用内容读取失败，固定版本要求保留可存储订阅的命名空间。改为按认证上下文设置 `userdb_mailbox_subscriptions_filename`：正常会话为 `subscriptions`，应用为空；应用 SUBSCRIBE 返回不支持，UNSUBSCRIBE 即使返回 OK 也不能移除正常用户已有订阅。

STORE Seen／Flagged／Deleted、EXPUNGE 等命令在服务端只读 SELECT 下可能返回 OK，但实际内容、标记和消息数不变；这些响应没有被伪造为 NO。追加、复制／移动、建删改名文件夹及修改 ACL 返回拒绝。完整 MIME 及附件字节回读一致；未知权限组不获得写权限，不受信任证书连接失败。按应用连接标识断开后，另一应用与正常连接仍可使用。

本轮没有接受真实用户委托、刷新、SMTP 或故障恢复要求。真实响应、失败配置、精确源码与逐 ID 范围均在专项计划和持久证据中；正式接线继续受其未完成条件约束。下一阶段具体选择见[应用登记与用户委托方案](mail-access-delegation.md)。

## 5. 环境与后续决定

继续使用用户指定的 finance。每轮独立目录、Docker socket/data root、containerd、网络命名空间、容器和端口；固定镜像仅从既有 daemon 只读导出，加载与执行均使用专用 daemon。无宿主发布端口、外发投递或生产内容。结束时保留脱敏日志、源码及摘要，删除本轮容器、服务、网络和密钥，证据归档在服务器持久目录。

若 ACL 路径满足要求，再形成正式委托存储和接线设计，并确认尚未决定的产品参数。若只能限制部分写操作，则保留缺口，先比较修补现有 IMAP 边界与现有邮件 Go 服务内只读 HTTPS 内容接口的成本；后者改变当前 IMAP 读取方向，必须先取得相应设计及需求变更确认，不能自行替换协议或缩减验收。


原型源码入口为 `test-env/scripts/server-mail-access-prototype.py`，仅使用 Python 标准库；需预先建立专用 Docker、对应 data root 和网络命名空间，并准备 `input/cert.pem`／`key.pem` 与空 evidence 目录。脚本校验目录名称、当前网络命名空间、Docker 根目录及固定镜像，再创建带本轮标签的临时容器；结束时仅清理这个容器及其匿名卷。外层运行器负责清理 daemon 和命名空间。直接在宿主默认网络或普通 Docker 上执行会拒绝。

本轮实际命令为 `sudo nsenter --net=/run/netns/ma-762b91 runuser -u whl -- python3 /home/whl/anas-mail-access-test-20261101-762b91/server-mail-access-prototype.py /home/whl/anas-mail-access-test-20261101-762b91 ma-762b91`。这是一轮已记录实验的入口，环境清理后不能直接重跑；准备脚本及版本信息随证据归档，不将它描述为正式的一键测试运行器。

2026-11-01 后续决定：用户已确认将统一 HTTPS Mail API 作为应用对外接口。本文固定 DMS ACL／断开实验保留为历史后端证据，消费者不再必须直连 IMAP；不把早期“待确认”文字当作重复审批要求。当前设计见[统一 Mail API](mail-access-contract.md)。

2026-11-02 后续边界：`mail_access` 明确为 Webhook API 及订阅取件／恢复。面向应用的 IMAP 和通用整箱主动读取独立延后，待有消费者再实施；本文仍只保留历史后端证据，当前设计见[Mail Access Webhook API](mail-access-contract.md)。

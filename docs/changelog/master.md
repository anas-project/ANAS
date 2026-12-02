# Unreleased

## Added

- `identity.iam.oidc_provider` 与 `identity.iam.saml_provider` 可按协议分别指定 IAM，也可继续用 `identity.iam.provider` 指定一个；IAM 允许只提供 OIDC 或 SAML 中的一种。锁文件和 plan 输出按协议记录 IAM，控制台选择页识别这种配置。

## Fixed

- 凭据就绪屏障按实际启动时间等待暂不可达的服务，避免快速探针过早耗尽重试；保留缺失凭据的短重试及取消处理。

- 用例追溯门禁识别 Perl `.t` 中的反向标记与实现摘要，覆盖 LLNG 原生策略撤权测试。

- 修复不含 PostgreSQL 的 workspace 在重复部署后，备份遗漏继承 Module 制品而导致空环境恢复无法启动的问题。

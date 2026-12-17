'use strict';
// Provider tokens are transient inputs; they are never saved in drafts or browser storage.
// Named keys only: add a key to every language; never index by position.
const words={
 "en":{"title": "Mail service setup", "intro": "Save a plan, then verify the real services before enabling mail.", "mailDomain": "Mail domain", "httpsOrigin": "HTTPS origin (no path)", "secretRef": "ANAS Secret reference", "provider": "Provider", "smtpHost": "SMTP host", "port": "Port", "smtpUsername": "SMTP username", "limitsTitle": "Explicit limits", "additionalPerPerson": "Additional mailboxes / person", "aliasesPerPerson": "Aliases / person", "mailboxBytes": "Mailbox capacity (bytes)", "messagesPerMinute": "Messages / mailbox / minute", "cloudBytes": "Total cloud capacity (bytes)", "deliveredDays": "Delivered copy retention (days)", "limitsConfirmed": "I have explicitly set these limits.", "notificationTitle": "Optional notification", "verifyTitle": "Verify and enable", "save": "Save draft", "reload": "Reload saved draft", "saved": "Draft saved. Verification is still required.", "loadFailed": "Unable to load or save. Retry.", "draftConflict": "Another administrator changed this draft. Reload before saving.", "enable": "Enable · verification required", "back": "Back to mailboxes", "revision": "Draft revision", "select": "Select…", "stateMissing": "Missing input", "statePending": "Pending verification", "stateUnknown": "Unknown", "statePassed": "Passed", "stateFailed": "Failed", "stateNotConfigured": "Not configured", "checkSource": "Cloud source", "checkLimits": "Limits", "checkCloudStorage": "Cloud storage and retrieval", "checkRouting": "Trusted recipient routing", "checkLocalDelivery": "Local DMS delivery", "checkOutbound": "Outbound delivery and replies", "checkNotification": "Notification receipt", "checkAccountQuota": "Actual account quota", "workerGuide": "Prepare a Cloudflare account, managed domain, Routing, Worker and private Standard R2 bucket. R2 requires a subscription; overages may be billed. NAS pulls over HTTPS every 60 seconds.", "vpsGuide": "Prepare Cloudflare, a dedicated VPS, inbound public port 25, SMTP destination subdomain, TLS, persistent disk and backups. VPS and disk may incur charges. NAS pulls from this server.", "secretGuide": "Create credentials in the provider console. Save them in the existing ANAS Secret manager, then enter only their references here. Deployment credentials and daily retrieval credentials must be separate.", "retentionGuide": "Undelivered mail must remain stored. When full, remove the oldest delivered copies first; if still full, reject new mail and alert. Retention never promises unlimited offline storage.", "notificationGuide": "Optional signed notification only wakes retrieval. Acknowledging it does not confirm DMS delivery. Without a public NAS HTTPS endpoint, use periodic retrieval.", "quotaGuide": "Public plan checked 2026-10-26. Limits are shared by the provider account; actual quota and remaining usage are unknown until verified. Workers and VPS costs are separate.", "resendGuide": "Verify your own sending domain and obtain a domain-limited sending key. smtp.resend.com:587 STARTTLS or :465 TLS; username resend. Free: 3,000 sent/received per month, 100 per day. Domain eligibility and acceptable-use rules apply.", "smtpGuide": "Obtain a verified domain and SMTP credentials from your provider. eusend: smtp.eusend.dev:465 TLS, user eusend, live sending key. Free: 3,000/month, 100/day, one domain/key/webhook. Test keys never deliver. Other SMTP plans and limits remain unknown.", "stepInbound": "Receiving method", "stepPrerequisites": "Domain and prerequisites", "stepLimits": "Limits and notification", "stepDeploy": "Deploy receiving", "stepOutbound": "Sending service", "stepVerify": "Verify and enable", "previous": "Previous", "next": "Next", "stepOf": "Step {n} of {total}", "checkedAt": "Status read at {time}", "stateNotApplicable": "Not applicable", "deployNotNeeded": "This receiving method has no cloud component to deploy. Continue with the sending service.", "deployUnavailable": "Installation from this page is unavailable for this receiving method; prepare the source outside ANAS and verify it in the last step.", "secretsKept": "Keys and tokens entered on this page stay only in this page until the final installation step succeeds or you leave the page. They are never saved, so the same installation does not ask for them again.", "clearSecrets": "Clear entered keys", "observedSource": "Observed source", "manualSource": "Enter the source manually (copy from the VPS installation output)", "chooseSource": "Select an observed source…", "stepNeedsSave": "Unsaved changes. Save the draft before running checks or installations.", "workerNote": "Save this draft first. Use separate deployment and routing tokens. The page creates the operation ID and keeps it with the tokens for retries. Preparing or saving configuration does not enable mail.", "vpsNote": "Save the inbound settings and limits first. Install the restricted bootstrap helper and SSH forced command on the VPS beforehand; verify its host key independently. Provide a trusted TLS certificate for the source URL and open TCP 25 and HTTPS. Run the four steps in order with the same inputs; the page keeps the operation ID and the keys entered once. Installation does not enable MX or prove delivery.", "relayNote": "This checks an already running source. It does not install the VPS or enable delivery. Choose an observed source when one is listed; the page keeps the operation ID and tokens for retries.", "flowInbound": "How mail is received", "flowOutbound": "How mail is sent", "flowCaption": "The diagram shows the mail path only; it does not mean this route is configured or verified.", "nodeSender": "Sender’s mail server", "nodeNas": "NAS mail service (DMS)", "nodeMailbox": "User mailbox (Webmail / client)", "nodeClient": "User (Webmail / client)", "nodeVps": "VPS relay (holds mail)", "nodeR2": "Private R2 bucket", "nodeRecipient": "Recipient’s mail server", "nodeProvider": "SMTP provider (e.g. eusend)", "edgeMxNas": "SMTP port 25 · MX points to NAS", "edgeMxCloudflare": "SMTP · MX points to Cloudflare", "edgeMxVps": "SMTP port 25 · MX points to VPS", "edgeInvoke": "Runs the Worker", "edgeStore": "Stores the original message", "edgeForward": "Forwards to delivery subdomain · SMTP 25", "edgePull": "NAS pulls over HTTPS (about every 60 s)", "edgeLocal": "Local delivery", "edgeSubmit": "Submits message", "edgeDirectOut": "SMTP port 25 directly · TLS when offered", "edgeRelayOut": "Authenticated SMTP submission · TLS", "edgeProviderOut": "Provider delivers"},
 "zh-CN":{"title": "邮件服务配置", "intro": "先保存方案，再核验实际服务。核验通过后才能启用。", "mailDomain": "邮件域名", "httpsOrigin": "HTTPS 源站（不含路径）", "secretRef": "ANAS Secret 引用", "provider": "服务商", "smtpHost": "SMTP 主机", "port": "端口", "smtpUsername": "SMTP 用户名", "limitsTitle": "显式设置限额", "additionalPerPerson": "每人附加箱数", "aliasesPerPerson": "每人别名数", "mailboxBytes": "每箱容量（字节）", "messagesPerMinute": "每箱每分钟发信数", "cloudBytes": "云暂存总容量（字节）", "deliveredDays": "已交付副本保留天数", "limitsConfirmed": "我已明确设置上述限额。", "notificationTitle": "可选通知", "verifyTitle": "核验与启用", "save": "保存草稿", "reload": "重新读取已保存草稿", "saved": "草稿已保存，仍需实际核验。", "loadFailed": "读取或保存失败，请重试。", "draftConflict": "其他管理员已修改草稿，请重新读取后再保存。", "enable": "启用 · 需要核验", "back": "返回邮箱", "revision": "草稿版本", "select": "请选择…", "stateMissing": "待提供", "statePending": "待验证", "stateUnknown": "未知", "statePassed": "通过", "stateFailed": "失败", "stateNotConfigured": "未配置", "checkSource": "云端来源", "checkLimits": "限额", "checkCloudStorage": "云端存取", "checkRouting": "可信目标分箱", "checkLocalDelivery": "本地 DMS 交付", "checkOutbound": "外发与回复", "checkNotification": "通知接收", "checkAccountQuota": "实际账号额度", "workerGuide": "准备 Cloudflare 账号、自有域、Routing、Worker 及私有 Standard R2 桶。R2 需开通订阅，超额可能收费；NAS 每 60 秒通过 HTTPS 取信。", "vpsGuide": "准备 Cloudflare、专用 VPS、公网入站 25、SMTP 投递子域、TLS、持久磁盘及备份。VPS 和磁盘可能收费；NAS 从该服务器取信。", "secretGuide": "在服务商控制台获取凭据，保存到现有 ANAS Secret 管理中，此处只填写引用。部署凭据与日常取信凭据必须分开。", "retentionGuide": "未交付邮件持续保管。容量满时先清理最老已交付副本，仍不足则拒收并告警。保留策略不代表可无限离线。", "notificationGuide": "签名通知只唤醒取信，通知确认不代表 DMS 已交付。NAS 没有公网 HTTPS 入口时使用定时拉取。", "quotaGuide": "公开套餐核查于 2026-10-26。额度由服务商账号共享；实际额度及剩余量在核验前为未知。Worker 与 VPS 费用另计。", "resendGuide": "验证自有发送域并取得仅发送、限定域的 Key。smtp.resend.com:587 STARTTLS 或 :465 TLS，用户名 resend。免费收发合计每月 3,000、每天 100；受域名资格及使用政策约束。", "smtpGuide": "向服务商取得验证域与 SMTP 凭据。eusend：smtp.eusend.dev:465 TLS，用户 eusend，使用真实发送 Key。免费每月 3,000、每天 100，一个域/Key/Webhook；测试 Key 不投递。其他 SMTP 套餐与额度未知。", "stepInbound": "收件方案", "stepPrerequisites": "域名与前置材料", "stepLimits": "限额与通知", "stepDeploy": "部署收件", "stepOutbound": "出站服务", "stepVerify": "核验与启用", "previous": "上一步", "next": "下一步", "stepOf": "第 {n} 步，共 {total} 步", "checkedAt": "状态读取时间：{time}", "stateNotApplicable": "不适用", "deployNotNeeded": "此收件方案无需部署云端组件，请继续配置出站服务。", "deployUnavailable": "此收件方案暂不能从本页安装；请在 ANAS 外准备来源，并在最后一步核验。", "secretsKept": "本页输入的密钥和令牌只保留在当前页面，直到最后一个安装步骤成功或离开页面；不会保存，同一次安装不会再次要求粘贴。", "clearSecrets": "清除已输入的密钥", "observedSource": "已观察到的来源", "manualSource": "手动输入来源（从 VPS 安装输出复制）", "chooseSource": "选择已观察到的来源…", "stepNeedsSave": "有未保存的修改。请先保存草稿，再执行检查或安装。", "workerNote": "请先保存草稿。使用独立的部署和路由 Token。操作 ID 由页面生成，并与 Token 一起保留以便重试。准备或保存配置不代表邮件已启用。", "vpsNote": "先保存收件设置并确认限额。需事先在 VPS 安装受限 bootstrap 助手和 SSH 强制命令，并独立核验主机公钥。提供来源地址对应的受信任 TLS 证书，开放 TCP 25 和 HTTPS。用相同参数依次执行四步；操作 ID 由页面保持，私钥只需输入一次。安装不代表 MX 已启用或收发验收通过。", "relayNote": "此步骤检查已运行的来源，不会安装 VPS 或启用收信。若列出了已观察到的来源，直接选择即可；操作 ID 和令牌由页面保留以便重试。", "flowInbound": "收件路径", "flowOutbound": "发件路径", "flowCaption": "图示只说明邮件流向，不代表该路径已配置或已验证。", "nodeSender": "发件方邮件服务器", "nodeNas": "NAS 邮件服务（DMS）", "nodeMailbox": "用户邮箱（Webmail / 客户端）", "nodeClient": "用户（Webmail / 客户端）", "nodeVps": "VPS 中转（暂存邮件）", "nodeR2": "R2 私有存储桶", "nodeRecipient": "收件方邮件服务器", "nodeProvider": "SMTP 服务商（如 eusend）", "edgeMxNas": "SMTP 25 端口 · MX 指向 NAS", "edgeMxCloudflare": "SMTP · MX 指向 Cloudflare", "edgeMxVps": "SMTP 25 端口 · MX 指向 VPS", "edgeInvoke": "触发 Worker", "edgeStore": "保存原始邮件", "edgeForward": "转发到投递子域 · SMTP 25", "edgePull": "NAS 通过 HTTPS 拉取（约每 60 秒）", "edgeLocal": "本地投递", "edgeSubmit": "提交邮件", "edgeDirectOut": "直连 SMTP 25 端口 · 对方支持时用 TLS", "edgeRelayOut": "带凭据的 SMTP 提交 · TLS", "edgeProviderOut": "服务商投递"},
 "zh-TW":{"title": "郵件服務設定", "intro": "先儲存方案，再驗證實際服務。通過後才能啟用。", "mailDomain": "郵件網域", "httpsOrigin": "HTTPS 來源（不含路徑）", "secretRef": "ANAS Secret 參照", "provider": "服務商", "smtpHost": "SMTP 主機", "port": "連接埠", "smtpUsername": "SMTP 使用者名稱", "limitsTitle": "明確設定限額", "additionalPerPerson": "每人附加信箱數", "aliasesPerPerson": "每人別名數", "mailboxBytes": "每箱容量（位元組）", "messagesPerMinute": "每箱每分鐘寄信數", "cloudBytes": "雲端暫存總容量（位元組）", "deliveredDays": "已交付副本保留天數", "limitsConfirmed": "我已明確設定上述限額。", "notificationTitle": "選用通知", "verifyTitle": "驗證與啟用", "save": "儲存草稿", "reload": "重新讀取已儲存草稿", "saved": "草稿已儲存，仍需實際驗證。", "loadFailed": "讀取或儲存失敗，請重試。", "draftConflict": "其他管理員已修改草稿，請重新讀取。", "enable": "啟用 · 需要驗證", "back": "返回信箱", "revision": "草稿版本", "select": "請選擇…", "stateMissing": "待提供", "statePending": "待驗證", "stateUnknown": "未知", "statePassed": "通過", "stateFailed": "失敗", "stateNotConfigured": "未設定", "checkSource": "雲端來源", "checkLimits": "限額", "checkCloudStorage": "雲端存取", "checkRouting": "可信目標分箱", "checkLocalDelivery": "本機 DMS 交付", "checkOutbound": "外寄與回覆", "checkNotification": "通知接收", "checkAccountQuota": "實際帳號額度", "workerGuide": "準備 Cloudflare 帳號、自有網域、Routing、Worker 及私有 Standard R2 儲存桶。R2 需訂閱，超額可能收費；NAS 每 60 秒透過 HTTPS 取信。", "vpsGuide": "準備 Cloudflare、專用 VPS、公網入站 25、SMTP 投遞子網域、TLS、持久磁碟及備份。VPS 和磁碟可能收費；NAS 從該伺服器取信。", "secretGuide": "在服務商控制台取得憑據，存到現有 ANAS Secret 管理，此處只填參照。部署憑據與日常取信憑據必須分開。", "retentionGuide": "未交付郵件持續保管。容量滿時先清理最舊已交付副本，仍不足則拒收並警示。保留策略不代表可無限離線。", "notificationGuide": "簽章通知只喚醒取信，通知確認不代表 DMS 已交付。NAS 沒有公網 HTTPS 入口時使用定時拉取。", "quotaGuide": "公開方案核查於 2026-10-26。額度由服務商帳號共用；實際額度及剩餘量驗證前為未知。Worker 與 VPS 另計費。", "resendGuide": "驗證自有寄件網域，取得僅傳送、限定網域的 Key。smtp.resend.com:587 STARTTLS 或 :465 TLS，使用者 resend。免費收發合計每月 3,000、每日 100；受網域資格及使用政策約束。", "smtpGuide": "取得驗證網域與 SMTP 憑據。eusend：smtp.eusend.dev:465 TLS，使用者 eusend，使用真實傳送 Key。免費每月 3,000、每日 100，一個網域/Key/Webhook；測試 Key 不投遞。其他方案額度未知。", "stepInbound": "收件方案", "stepPrerequisites": "網域與前置材料", "stepLimits": "限額與通知", "stepDeploy": "部署收件", "stepOutbound": "外寄服務", "stepVerify": "驗證與啟用", "previous": "上一步", "next": "下一步", "stepOf": "第 {n} 步，共 {total} 步", "checkedAt": "狀態讀取時間：{time}", "stateNotApplicable": "不適用", "deployNotNeeded": "此收件方案無需部署雲端元件，請繼續設定外寄服務。", "deployUnavailable": "此收件方案暫不能從本頁安裝；請在 ANAS 外準備來源，並在最後一步驗證。", "secretsKept": "本頁輸入的金鑰和權杖只保留在目前頁面，直到最後一個安裝步驟成功或離開頁面；不會儲存，同一次安裝不會再次要求貼上。", "clearSecrets": "清除已輸入的金鑰", "observedSource": "已觀測到的來源", "manualSource": "手動輸入來源（從 VPS 安裝輸出複製）", "chooseSource": "選擇已觀測到的來源…", "stepNeedsSave": "有未儲存的修改。請先儲存草稿，再執行檢查或安裝。", "workerNote": "請先儲存草稿。使用獨立的部署與路由 Token。操作 ID 由頁面產生，並與 Token 一起保留以便重試。準備或儲存設定不代表郵件已啟用。", "vpsNote": "先儲存收件設定並確認限額。需事先在 VPS 安裝受限 bootstrap 助手與 SSH 強制命令，並獨立核驗主機公鑰。提供來源位址對應的受信任 TLS 憑證，開放 TCP 25 與 HTTPS。以相同參數依序執行四步；操作 ID 由頁面保持，私鑰只需輸入一次。安裝不代表 MX 已啟用或收發驗收通過。", "relayNote": "此步驟檢查已執行的來源，不會安裝 VPS 或啟用收信。若列出已觀測到的來源，直接選擇即可；操作 ID 與權杖由頁面保留以便重試。", "flowInbound": "收件路徑", "flowOutbound": "寄件路徑", "flowCaption": "圖示只說明郵件流向，不代表該路徑已設定或已驗證。", "nodeSender": "寄件方郵件伺服器", "nodeNas": "NAS 郵件服務（DMS）", "nodeMailbox": "使用者信箱（Webmail / 用戶端）", "nodeClient": "使用者（Webmail / 用戶端）", "nodeVps": "VPS 中轉（暫存郵件）", "nodeR2": "R2 私有儲存桶", "nodeRecipient": "收件方郵件伺服器", "nodeProvider": "SMTP 服務商（如 eusend）", "edgeMxNas": "SMTP 25 連接埠 · MX 指向 NAS", "edgeMxCloudflare": "SMTP · MX 指向 Cloudflare", "edgeMxVps": "SMTP 25 連接埠 · MX 指向 VPS", "edgeInvoke": "觸發 Worker", "edgeStore": "儲存原始郵件", "edgeForward": "轉寄到投遞子網域 · SMTP 25", "edgePull": "NAS 透過 HTTPS 拉取（約每 60 秒）", "edgeLocal": "本機投遞", "edgeSubmit": "提交郵件", "edgeDirectOut": "直連 SMTP 25 連接埠 · 對方支援時用 TLS", "edgeRelayOut": "帶憑據的 SMTP 提交 · TLS", "edgeProviderOut": "服務商投遞"},
 "de":{"title": "Maildienst einrichten", "intro": "Plan speichern, dann die Dienste vor der Aktivierung prüfen.", "mailDomain": "Maildomain", "httpsOrigin": "HTTPS-Ursprung (ohne Pfad)", "secretRef": "ANAS-Secret-Referenz", "provider": "Anbieter", "smtpHost": "SMTP-Host", "port": "Port", "smtpUsername": "SMTP-Benutzername", "limitsTitle": "Grenzen festlegen", "additionalPerPerson": "Zusatzpostfächer / Person", "aliasesPerPerson": "Aliase / Person", "mailboxBytes": "Postfachgröße (Bytes)", "messagesPerMinute": "Nachrichten / Postfach / Minute", "cloudBytes": "Cloud-Gesamtkapazität (Bytes)", "deliveredDays": "Zugestellte Kopien (Tage)", "limitsConfirmed": "Ich habe diese Grenzen ausdrücklich festgelegt.", "notificationTitle": "Optionale Benachrichtigung", "verifyTitle": "Prüfen und aktivieren", "save": "Entwurf speichern", "reload": "Gespeicherten Entwurf laden", "saved": "Entwurf gespeichert. Prüfung steht aus.", "loadFailed": "Laden oder Speichern fehlgeschlagen.", "draftConflict": "Ein anderer Administrator hat den Entwurf geändert. Neu laden.", "enable": "Aktivieren · Prüfung erforderlich", "back": "Zurück zu Postfächern", "revision": "Entwurfsversion", "select": "Auswählen…", "stateMissing": "Angaben fehlen", "statePending": "Prüfung ausstehend", "stateUnknown": "Unbekannt", "statePassed": "Bestanden", "stateFailed": "Fehlgeschlagen", "stateNotConfigured": "Nicht konfiguriert", "checkSource": "Cloudquelle", "checkLimits": "Grenzen", "checkCloudStorage": "Cloudspeicherung und Abruf", "checkRouting": "Vertrauenswürdige Empfängerzuordnung", "checkLocalDelivery": "Lokale DMS-Zustellung", "checkOutbound": "Versand und Antworten", "checkNotification": "Benachrichtigungsempfang", "checkAccountQuota": "Tatsächliches Kontokontingent", "workerGuide": "Cloudflare-Konto, eigene Domain, Routing, Worker und privaten Standard-R2-Bucket vorbereiten. R2 erfordert ein Abonnement; Mehrverbrauch kann kostenpflichtig sein. NAS-Abruf alle 60 Sekunden per HTTPS.", "vpsGuide": "Cloudflare, dedizierten VPS, öffentlichen Port 25, SMTP-Subdomain, TLS, dauerhaften Speicher und Backups vorbereiten. VPS und Speicher können kostenpflichtig sein. NAS ruft vom Server ab.", "secretGuide": "Zugangsdaten beim Anbieter erstellen und im bestehenden ANAS-Secret-Manager speichern. Hier nur Referenzen eingeben. Bereitstellungs- und Abrufzugang trennen.", "retentionGuide": "Nicht zugestellte Nachrichten bleiben gespeichert. Bei Platzmangel zuerst älteste zugestellte Kopien löschen, sonst neue Nachrichten ablehnen und warnen. Keine unbegrenzte Offline-Aufbewahrung.", "notificationGuide": "Signierte Benachrichtigungen starten nur den Abruf. Bestätigung bedeutet keine DMS-Zustellung. Ohne öffentlichen NAS-HTTPS-Endpunkt regelmäßig abrufen.", "quotaGuide": "Öffentliche Tarife geprüft am 2026-10-26. Kontingente gelten kontoweit; tatsächliche Restwerte bis zur Prüfung unbekannt. Worker/VPS separat.", "resendGuide": "Eigene Versanddomain bestätigen; auf die Domain beschränkten Sendeschlüssel erstellen. smtp.resend.com:587 STARTTLS oder :465 TLS, Benutzer resend. Kostenlos 3.000 gesendet/empfangen pro Monat, 100/Tag. Domain- und Nutzungsregeln beachten.", "smtpGuide": "Bestätigte Domain und SMTP-Zugang beschaffen. eusend: smtp.eusend.dev:465 TLS, Benutzer eusend, Live-Schlüssel. Kostenlos 3.000/Monat, 100/Tag, je eine Domain/ein Schlüssel/Webhook. Testschlüssel stellen nicht zu. Andere Tarife unbekannt.", "stepInbound": "Empfangsweg", "stepPrerequisites": "Domain und Voraussetzungen", "stepLimits": "Grenzen und Benachrichtigung", "stepDeploy": "Empfang bereitstellen", "stepOutbound": "Versanddienst", "stepVerify": "Prüfen und aktivieren", "previous": "Zurück", "next": "Weiter", "stepOf": "Schritt {n} von {total}", "checkedAt": "Status gelesen um {time}", "stateNotApplicable": "Nicht zutreffend", "deployNotNeeded": "Für diesen Empfangsweg ist keine Cloudkomponente bereitzustellen. Weiter mit dem Versanddienst.", "deployUnavailable": "Für diesen Empfangsweg ist keine Installation über diese Seite verfügbar; Quelle außerhalb von ANAS vorbereiten und im letzten Schritt prüfen.", "secretsKept": "Hier eingegebene Schlüssel und Token bleiben nur in dieser Seite, bis der letzte Installationsschritt gelingt oder Sie die Seite verlassen. Sie werden nie gespeichert; dieselbe Installation fragt nicht erneut danach.", "clearSecrets": "Eingegebene Schlüssel löschen", "observedSource": "Beobachtete Quelle", "manualSource": "Quelle manuell eingeben (aus der VPS-Installationsausgabe kopieren)", "chooseSource": "Beobachtete Quelle wählen…", "stepNeedsSave": "Ungespeicherte Änderungen. Entwurf vor Prüfungen oder Installationen speichern.", "workerNote": "Zuerst diesen Entwurf speichern. Getrennte Bereitstellungs- und Routing-Token verwenden. Die Seite erzeugt die Vorgangs-ID und behält sie mit den Token für Wiederholungen. Vorbereiten oder Speichern aktiviert Mail nicht.", "vpsNote": "Zuerst Empfangseinstellungen und Grenzen speichern. Vorab den eingeschränkten Bootstrap-Helfer und den erzwungenen SSH-Befehl auf dem VPS installieren und den Hostschlüssel unabhängig prüfen. Vertrauenswürdiges TLS-Zertifikat für die Quell-URL bereitstellen, TCP 25 und HTTPS öffnen. Die vier Schritte mit denselben Eingaben nacheinander ausführen; die Seite behält Vorgangs-ID und einmal eingegebene Schlüssel. Die Installation aktiviert kein MX und belegt keine Zustellung.", "relayNote": "Prüft eine bereits laufende Quelle. Installiert keinen VPS und aktiviert keine Zustellung. Eine beobachtete Quelle auswählen, falls aufgeführt; die Seite behält Vorgangs-ID und Token für Wiederholungen.", "flowInbound": "So wird Mail empfangen", "flowOutbound": "So wird Mail gesendet", "flowCaption": "Das Diagramm zeigt nur den Mailweg; es bedeutet nicht, dass dieser Weg eingerichtet oder geprüft ist.", "nodeSender": "Mailserver des Absenders", "nodeNas": "NAS-Maildienst (DMS)", "nodeMailbox": "Postfach (Webmail / Client)", "nodeClient": "Benutzer (Webmail / Client)", "nodeVps": "VPS-Relay (hält Mails)", "nodeR2": "Privater R2-Bucket", "nodeRecipient": "Mailserver des Empfängers", "nodeProvider": "SMTP-Anbieter (z. B. eusend)", "edgeMxNas": "SMTP Port 25 · MX zeigt auf NAS", "edgeMxCloudflare": "SMTP · MX zeigt auf Cloudflare", "edgeMxVps": "SMTP Port 25 · MX zeigt auf VPS", "edgeInvoke": "Startet den Worker", "edgeStore": "Speichert die Originalnachricht", "edgeForward": "Weiterleitung an Zustell-Subdomain · SMTP 25", "edgePull": "NAS ruft per HTTPS ab (etwa alle 60 s)", "edgeLocal": "Lokale Zustellung", "edgeSubmit": "Übergibt Nachricht", "edgeDirectOut": "Direkt SMTP Port 25 · TLS, falls angeboten", "edgeRelayOut": "Authentifizierte SMTP-Übergabe · TLS", "edgeProviderOut": "Anbieter stellt zu"},
 "es":{"title": "Configurar correo", "intro": "Guarda el plan y verifica los servicios antes de activarlos.", "mailDomain": "Dominio de correo", "httpsOrigin": "Origen HTTPS (sin ruta)", "secretRef": "Referencia de ANAS Secret", "provider": "Proveedor", "smtpHost": "Servidor SMTP", "port": "Puerto", "smtpUsername": "Usuario SMTP", "limitsTitle": "Límites explícitos", "additionalPerPerson": "Buzones adicionales / persona", "aliasesPerPerson": "Alias / persona", "mailboxBytes": "Capacidad por buzón (bytes)", "messagesPerMinute": "Mensajes / buzón / minuto", "cloudBytes": "Capacidad total en la nube (bytes)", "deliveredDays": "Copias entregadas (días)", "limitsConfirmed": "He establecido estos límites explícitamente.", "notificationTitle": "Notificación opcional", "verifyTitle": "Verificar y activar", "save": "Guardar borrador", "reload": "Recargar borrador guardado", "saved": "Borrador guardado. Falta verificar.", "loadFailed": "No se pudo cargar o guardar. Reintenta.", "draftConflict": "Otro administrador modificó el borrador. Recárgalo.", "enable": "Activar · requiere verificación", "back": "Volver a los buzones", "revision": "Versión del borrador", "select": "Selecciona…", "stateMissing": "Faltan datos", "statePending": "Pendiente de verificación", "stateUnknown": "Desconocido", "statePassed": "Correcto", "stateFailed": "Fallido", "stateNotConfigured": "Sin configurar", "checkSource": "Origen en la nube", "checkLimits": "Límites", "checkCloudStorage": "Almacenamiento y descarga", "checkRouting": "Asignación fiable de destinatarios", "checkLocalDelivery": "Entrega local en DMS", "checkOutbound": "Envío y respuestas", "checkNotification": "Recepción de notificaciones", "checkAccountQuota": "Cuota real de la cuenta", "workerGuide": "Prepara Cloudflare, dominio propio, Routing, Worker y un bucket R2 Standard privado. R2 exige suscripción; el exceso puede tener coste. NAS consulta cada 60 segundos por HTTPS.", "vpsGuide": "Prepara Cloudflare, VPS dedicado, puerto público 25, subdominio SMTP, TLS, disco persistente y copias. VPS y disco pueden tener coste. NAS descarga del servidor.", "secretGuide": "Crea las credenciales en el proveedor y guárdalas en ANAS Secret. Aquí introduce solo referencias. Separa las credenciales de despliegue y descarga.", "retentionGuide": "Conserva el correo sin entregar. Si se llena, elimina primero las copias entregadas más antiguas; si no basta, rechaza correo nuevo y alerta. No hay almacenamiento ilimitado.", "notificationGuide": "La notificación firmada solo inicia la descarga. Su confirmación no prueba entrega en DMS. Sin HTTPS público en NAS, usa consultas periódicas.", "quotaGuide": "Planes públicos comprobados el 2026-10-26. Cuotas compartidas por cuenta; cuota real y restante desconocidas hasta verificar. Worker/VPS aparte.", "resendGuide": "Verifica tu dominio y crea una clave de envío limitada al dominio. smtp.resend.com:587 STARTTLS o :465 TLS, usuario resend. Gratis: 3.000 envíos/recepciones al mes, 100/día. Se aplican requisitos de dominio y uso.", "smtpGuide": "Obtén dominio verificado y credenciales SMTP. eusend: smtp.eusend.dev:465 TLS, usuario eusend, clave real. Gratis: 3.000/mes, 100/día, un dominio/clave/webhook. Las claves de prueba no entregan. Otros planes desconocidos.", "stepInbound": "Método de recepción", "stepPrerequisites": "Dominio y requisitos", "stepLimits": "Límites y notificación", "stepDeploy": "Desplegar recepción", "stepOutbound": "Servicio de envío", "stepVerify": "Verificar y activar", "previous": "Anterior", "next": "Siguiente", "stepOf": "Paso {n} de {total}", "checkedAt": "Estado leído a las {time}", "stateNotApplicable": "No aplicable", "deployNotNeeded": "Este método de recepción no requiere desplegar componentes en la nube. Continúa con el servicio de envío.", "deployUnavailable": "No es posible instalar este método desde esta página; prepara el origen fuera de ANAS y verifícalo en el último paso.", "secretsKept": "Las claves y tokens introducidos aquí solo permanecen en esta página hasta que el último paso de instalación tenga éxito o salgas. Nunca se guardan; la misma instalación no los vuelve a pedir.", "clearSecrets": "Borrar claves introducidas", "observedSource": "Origen observado", "manualSource": "Introducir el origen manualmente (copiar de la salida de instalación del VPS)", "chooseSource": "Selecciona un origen observado…", "stepNeedsSave": "Hay cambios sin guardar. Guarda el borrador antes de comprobar o instalar.", "workerNote": "Guarda primero el borrador. Usa tokens separados de despliegue y enrutamiento. La página crea el ID de operación y lo conserva con los tokens para reintentos. Preparar o guardar no activa el correo.", "vpsNote": "Guarda primero la recepción y los límites. Instala antes en el VPS el asistente bootstrap restringido y el comando SSH forzado; verifica la clave del host por separado. Aporta un certificado TLS de confianza para la URL de origen y abre TCP 25 y HTTPS. Ejecuta los cuatro pasos en orden con los mismos datos; la página conserva el ID de operación y las claves introducidas una vez. La instalación no activa MX ni demuestra la entrega.", "relayNote": "Comprueba un origen ya en marcha. No instala el VPS ni activa la entrega. Elige un origen observado si aparece; la página conserva el ID de operación y los tokens para reintentos.", "flowInbound": "Cómo se recibe el correo", "flowOutbound": "Cómo se envía el correo", "flowCaption": "El diagrama solo muestra el recorrido; no indica que la ruta esté configurada o verificada.", "nodeSender": "Servidor del remitente", "nodeNas": "Servicio de correo del NAS (DMS)", "nodeMailbox": "Buzón del usuario (Webmail / cliente)", "nodeClient": "Usuario (Webmail / cliente)", "nodeVps": "Relé VPS (retiene el correo)", "nodeR2": "Bucket R2 privado", "nodeRecipient": "Servidor del destinatario", "nodeProvider": "Proveedor SMTP (p. ej. eusend)", "edgeMxNas": "SMTP puerto 25 · MX apunta al NAS", "edgeMxCloudflare": "SMTP · MX apunta a Cloudflare", "edgeMxVps": "SMTP puerto 25 · MX apunta al VPS", "edgeInvoke": "Ejecuta el Worker", "edgeStore": "Guarda el mensaje original", "edgeForward": "Reenvía al subdominio de entrega · SMTP 25", "edgePull": "El NAS descarga por HTTPS (cada 60 s aprox.)", "edgeLocal": "Entrega local", "edgeSubmit": "Envía el mensaje", "edgeDirectOut": "SMTP puerto 25 directo · TLS si se ofrece", "edgeRelayOut": "Envío SMTP autenticado · TLS", "edgeProviderOut": "El proveedor entrega"},
 "fr":{"title": "Configurer la messagerie", "intro": "Enregistrez le plan puis vérifiez les services avant activation.", "mailDomain": "Domaine mail", "httpsOrigin": "Origine HTTPS (sans chemin)", "secretRef": "Référence ANAS Secret", "provider": "Fournisseur", "smtpHost": "Hôte SMTP", "port": "Port", "smtpUsername": "Utilisateur SMTP", "limitsTitle": "Limites explicites", "additionalPerPerson": "Boîtes supplémentaires / personne", "aliasesPerPerson": "Alias / personne", "mailboxBytes": "Capacité par boîte (octets)", "messagesPerMinute": "Messages / boîte / minute", "cloudBytes": "Capacité cloud totale (octets)", "deliveredDays": "Copies livrées (jours)", "limitsConfirmed": "J’ai explicitement défini ces limites.", "notificationTitle": "Notification facultative", "verifyTitle": "Vérifier et activer", "save": "Enregistrer le brouillon", "reload": "Recharger le brouillon enregistré", "saved": "Brouillon enregistré. Vérification requise.", "loadFailed": "Échec du chargement ou de l’enregistrement.", "draftConflict": "Un autre administrateur a modifié le brouillon. Rechargez-le.", "enable": "Activer · vérification requise", "back": "Retour aux boîtes", "revision": "Version du brouillon", "select": "Choisir…", "stateMissing": "Données manquantes", "statePending": "À vérifier", "stateUnknown": "Inconnu", "statePassed": "Réussi", "stateFailed": "Échec", "stateNotConfigured": "Non configuré", "checkSource": "Source cloud", "checkLimits": "Limites", "checkCloudStorage": "Stockage et récupération cloud", "checkRouting": "Routage fiable des destinataires", "checkLocalDelivery": "Livraison locale DMS", "checkOutbound": "Envoi et réponses", "checkNotification": "Réception des notifications", "checkAccountQuota": "Quota réel du compte", "workerGuide": "Préparez Cloudflare, domaine propre, Routing, Worker et bucket R2 Standard privé. R2 exige un abonnement; dépassements facturables. Le NAS récupère en HTTPS toutes les 60 secondes.", "vpsGuide": "Préparez Cloudflare, VPS dédié, port public 25, sous-domaine SMTP, TLS, disque persistant et sauvegardes. VPS et disque peuvent être payants. Le NAS récupère sur ce serveur.", "secretGuide": "Créez les identifiants chez le fournisseur puis stockez-les dans ANAS Secret. Saisissez uniquement leurs références ici. Séparez déploiement et récupération quotidienne.", "retentionGuide": "Conservez les messages non livrés. Si plein, supprimez les plus anciennes copies livrées; sinon refusez les nouveaux messages et alertez. Stockage hors ligne non illimité.", "notificationGuide": "La notification signée déclenche seulement la récupération. Son accusé ne prouve pas la livraison DMS. Sans HTTPS public du NAS, utilisez la récupération périodique.", "quotaGuide": "Tarifs publics vérifiés le 2026-10-26. Quotas partagés par compte; quota réel et restant inconnus avant vérification. Worker/VPS séparés.", "resendGuide": "Vérifiez votre domaine et créez une clé d’envoi limitée au domaine. smtp.resend.com:587 STARTTLS ou :465 TLS, utilisateur resend. Gratuit: 3 000 envois/réceptions par mois, 100/jour. Conditions de domaine et d’usage applicables.", "smtpGuide": "Obtenez domaine vérifié et identifiants SMTP. eusend: smtp.eusend.dev:465 TLS, utilisateur eusend, clé réelle. Gratuit: 3 000/mois, 100/jour, un domaine/clé/webhook. Les clés de test ne livrent pas. Autres tarifs inconnus.", "stepInbound": "Mode de réception", "stepPrerequisites": "Domaine et prérequis", "stepLimits": "Limites et notification", "stepDeploy": "Déployer la réception", "stepOutbound": "Service d’envoi", "stepVerify": "Vérifier et activer", "previous": "Précédent", "next": "Suivant", "stepOf": "Étape {n} sur {total}", "checkedAt": "État lu à {time}", "stateNotApplicable": "Sans objet", "deployNotNeeded": "Ce mode de réception n’a aucun composant cloud à déployer. Passez au service d’envoi.", "deployUnavailable": "L’installation depuis cette page n’est pas disponible pour ce mode ; préparez la source hors d’ANAS et vérifiez-la à la dernière étape.", "secretsKept": "Les clés et jetons saisis ici restent uniquement dans cette page jusqu’à la réussite de la dernière étape d’installation ou votre départ. Ils ne sont jamais enregistrés ; la même installation ne les redemande pas.", "clearSecrets": "Effacer les clés saisies", "observedSource": "Source observée", "manualSource": "Saisir la source manuellement (copier depuis la sortie d’installation du VPS)", "chooseSource": "Choisir une source observée…", "stepNeedsSave": "Modifications non enregistrées. Enregistrez le brouillon avant les vérifications ou installations.", "workerNote": "Enregistrez d’abord ce brouillon. Utilisez des jetons de déploiement et de routage distincts. La page crée l’ID d’opération et le conserve avec les jetons pour les reprises. Préparer ou enregistrer n’active pas la messagerie.", "vpsNote": "Enregistrez d’abord la réception et les limites. Installez au préalable sur le VPS l’assistant bootstrap restreint et la commande SSH forcée ; vérifiez la clé d’hôte séparément. Fournissez un certificat TLS de confiance pour l’URL source et ouvrez TCP 25 et HTTPS. Exécutez les quatre étapes dans l’ordre avec les mêmes saisies ; la page conserve l’ID d’opération et les clés saisies une fois. L’installation n’active pas le MX et ne prouve pas la livraison.", "relayNote": "Vérifie une source déjà en service, sans installer le VPS ni activer la livraison. Choisissez une source observée si elle est listée ; la page conserve l’ID d’opération et les jetons pour les reprises.", "flowInbound": "Parcours de réception", "flowOutbound": "Parcours d’envoi", "flowCaption": "Le schéma montre seulement le parcours ; il ne signifie pas que la route est configurée ou vérifiée.", "nodeSender": "Serveur de l’expéditeur", "nodeNas": "Service mail du NAS (DMS)", "nodeMailbox": "Boîte de l’utilisateur (Webmail / client)", "nodeClient": "Utilisateur (Webmail / client)", "nodeVps": "Relais VPS (conserve le courrier)", "nodeR2": "Bucket R2 privé", "nodeRecipient": "Serveur du destinataire", "nodeProvider": "Fournisseur SMTP (ex. eusend)", "edgeMxNas": "SMTP port 25 · MX vers le NAS", "edgeMxCloudflare": "SMTP · MX vers Cloudflare", "edgeMxVps": "SMTP port 25 · MX vers le VPS", "edgeInvoke": "Exécute le Worker", "edgeStore": "Stocke le message original", "edgeForward": "Transfert vers le sous-domaine de livraison · SMTP 25", "edgePull": "Le NAS récupère en HTTPS (environ toutes les 60 s)", "edgeLocal": "Livraison locale", "edgeSubmit": "Soumet le message", "edgeDirectOut": "SMTP port 25 direct · TLS si proposé", "edgeRelayOut": "Soumission SMTP authentifiée · TLS", "edgeProviderOut": "Le fournisseur livre"},
 "ja":{"title": "メールサービス設定", "intro": "設定案を保存し、実際のサービスを検証してから有効にします。", "mailDomain": "メールドメイン", "httpsOrigin": "HTTPS オリジン（パスなし）", "secretRef": "ANAS Secret 参照", "provider": "プロバイダー", "smtpHost": "SMTP ホスト", "port": "ポート", "smtpUsername": "SMTP ユーザー名", "limitsTitle": "制限を明示", "additionalPerPerson": "1人あたり追加ボックス数", "aliasesPerPerson": "1人あたり別名数", "mailboxBytes": "ボックス容量（バイト）", "messagesPerMinute": "1ボックスの毎分送信数", "cloudBytes": "クラウド総容量（バイト）", "deliveredDays": "配信済みコピーの保存日数", "limitsConfirmed": "上記の制限を明示的に設定しました。", "notificationTitle": "任意の通知", "verifyTitle": "検証して有効化", "save": "下書きを保存", "reload": "保存済み設定を再読込", "saved": "保存しました。実際の検証が必要です。", "loadFailed": "読込または保存に失敗しました。", "draftConflict": "他の管理者が変更しました。再読込してください。", "enable": "有効化 · 検証が必要", "back": "ボックスに戻る", "revision": "下書きの版", "select": "選択…", "stateMissing": "入力が必要", "statePending": "検証待ち", "stateUnknown": "不明", "statePassed": "合格", "stateFailed": "失敗", "stateNotConfigured": "未設定", "checkSource": "クラウドの種類", "checkLimits": "制限", "checkCloudStorage": "クラウド保存と取得", "checkRouting": "信頼できる宛先の振り分け", "checkLocalDelivery": "ローカル DMS 配信", "checkOutbound": "送信と返信", "checkNotification": "通知の受信", "checkAccountQuota": "実際のアカウント上限", "workerGuide": "Cloudflare、自分のドメイン、Routing、Worker、非公開 Standard R2 バケットを準備します。R2 は契約が必要で超過料金が発生する場合があります。NAS は HTTPS で60秒ごとに取得します。", "vpsGuide": "Cloudflare、専用 VPS、公開受信ポート25、SMTP サブドメイン、TLS、永続ディスク、バックアップを準備します。VPS とディスクは有料の場合があります。NAS はサーバーから取得します。", "secretGuide": "プロバイダーで認証情報を作り、既存の ANAS Secret に保存します。ここには参照だけを入力します。配備用と日常取得用の認証情報を分けます。", "retentionGuide": "未配信メールは保持します。満杯なら最も古い配信済みコピーから削除し、不足する場合は新規受信を拒否して警告します。無期限のオフライン保存ではありません。", "notificationGuide": "署名付き通知は取得を開始するだけです。通知確認は DMS 配信完了ではありません。NAS に公開 HTTPS がなければ定期取得を使います。", "quotaGuide": "公開プラン確認日 2026-10-26。上限はアカウント共有で、実際の上限と残量は検証前には不明です。Worker/VPS は別料金です。", "resendGuide": "自分の送信ドメインを検証し、ドメイン限定の送信キーを作ります。smtp.resend.com:587 STARTTLS または :465 TLS、ユーザー resend。無料枠は送受信合計月3,000、日100。ドメイン資格と利用規約が適用されます。", "smtpGuide": "検証済みドメインと SMTP 認証情報を取得します。eusend: smtp.eusend.dev:465 TLS、ユーザー eusend、本番キー。無料枠は月3,000、日100、ドメイン/キー/Webhook各1。テストキーは配信しません。他のプランは不明です。", "stepInbound": "受信方式", "stepPrerequisites": "ドメインと事前準備", "stepLimits": "制限と通知", "stepDeploy": "受信の配置", "stepOutbound": "送信サービス", "stepVerify": "検証と有効化", "previous": "前へ", "next": "次へ", "stepOf": "ステップ {n} / {total}", "checkedAt": "状態の読み取り時刻：{time}", "stateNotApplicable": "対象外", "deployNotNeeded": "この受信方式では配置するクラウド部品はありません。送信サービスへ進んでください。", "deployUnavailable": "この受信方式はこのページからインストールできません。ANAS の外で受信元を準備し、最後のステップで検証してください。", "secretsKept": "このページで入力した鍵とトークンは、最後のインストール手順が成功するかページを離れるまでこのページ内だけに保持されます。保存されず、同じインストールで再入力を求めません。", "clearSecrets": "入力した鍵を消去", "observedSource": "確認済みの受信元", "manualSource": "受信元を手動入力（VPS インストール出力からコピー）", "chooseSource": "確認済みの受信元を選択…", "stepNeedsSave": "未保存の変更があります。検査やインストールの前に下書きを保存してください。", "workerNote": "先に下書きを保存してください。デプロイ用とルーティング用のトークンは分けてください。操作 ID はページが生成し、再試行のためトークンと共に保持します。準備や設定保存ではメールは有効になりません。", "vpsNote": "先に受信設定と制限を保存してください。VPS に制限付き bootstrap ヘルパーと SSH 強制コマンドを事前に導入し、ホスト鍵を別途検証します。受信元 URL 用の信頼できる TLS 証明書を用意し、TCP 25 と HTTPS を開放します。同じ入力で4つの手順を順に実行します。操作 ID はページが保持し、鍵の入力は一度で済みます。インストールは MX の有効化や配信の証明ではありません。", "relayNote": "稼働中の受信元を確認します。VPS のインストールや受信の有効化は行いません。確認済みの受信元が表示されていれば選択してください。操作 ID とトークンは再試行のためページが保持します。", "flowInbound": "受信の流れ", "flowOutbound": "送信の流れ", "flowCaption": "図はメールの流れを示すだけで、この経路が設定済みまたは検証済みという意味ではありません。", "nodeSender": "送信元メールサーバー", "nodeNas": "NAS メールサービス（DMS）", "nodeMailbox": "ユーザーのメールボックス（Webmail / クライアント）", "nodeClient": "ユーザー（Webmail / クライアント）", "nodeVps": "VPS 中継（メールを保持）", "nodeR2": "非公開 R2 バケット", "nodeRecipient": "受信先メールサーバー", "nodeProvider": "SMTP プロバイダー（例：eusend）", "edgeMxNas": "SMTP ポート25 · MX は NAS", "edgeMxCloudflare": "SMTP · MX は Cloudflare", "edgeMxVps": "SMTP ポート25 · MX は VPS", "edgeInvoke": "Worker を実行", "edgeStore": "元のメッセージを保存", "edgeForward": "配信用サブドメインへ転送 · SMTP 25", "edgePull": "NAS が HTTPS で取得（約60秒ごと）", "edgeLocal": "ローカル配信", "edgeSubmit": "メッセージを送信", "edgeDirectOut": "SMTP ポート25へ直接 · 対応時は TLS", "edgeRelayOut": "認証付き SMTP 送信 · TLS", "edgeProviderOut": "プロバイダーが配信"},
 "ko":{"title": "메일 서비스 설정", "intro": "계획을 저장한 뒤 실제 서비스를 검증하고 활성화하세요.", "mailDomain": "메일 도메인", "httpsOrigin": "HTTPS 출처 (경로 없음)", "secretRef": "ANAS Secret 참조", "provider": "공급자", "smtpHost": "SMTP 호스트", "port": "포트", "smtpUsername": "SMTP 사용자 이름", "limitsTitle": "한도 명시", "additionalPerPerson": "1인당 추가 메일함", "aliasesPerPerson": "1인당 별칭", "mailboxBytes": "메일함 용량 (바이트)", "messagesPerMinute": "메일함당 분당 발신 수", "cloudBytes": "클라우드 총용량 (바이트)", "deliveredDays": "전달 완료 사본 보관 일수", "limitsConfirmed": "이 한도를 명시적으로 설정했습니다.", "notificationTitle": "선택적 알림", "verifyTitle": "검증 및 활성화", "save": "초안 저장", "reload": "저장된 초안 다시 읽기", "saved": "저장했습니다. 실제 검증이 필요합니다.", "loadFailed": "읽기 또는 저장 실패. 다시 시도하세요.", "draftConflict": "다른 관리자가 변경했습니다. 다시 읽으세요.", "enable": "활성화 · 검증 필요", "back": "메일함으로 돌아가기", "revision": "초안 버전", "select": "선택…", "stateMissing": "입력 필요", "statePending": "검증 대기", "stateUnknown": "알 수 없음", "statePassed": "통과", "stateFailed": "실패", "stateNotConfigured": "설정 안 됨", "checkSource": "클라우드 소스", "checkLimits": "한도", "checkCloudStorage": "클라우드 저장 및 가져오기", "checkRouting": "신뢰할 수 있는 수신자 분류", "checkLocalDelivery": "로컬 DMS 전달", "checkOutbound": "발신 및 답장", "checkNotification": "알림 수신", "checkAccountQuota": "실제 계정 한도", "workerGuide": "Cloudflare 계정, 자체 도메인, Routing, Worker, 비공개 Standard R2 버킷을 준비하세요. R2 구독이 필요하며 초과 요금이 발생할 수 있습니다. NAS는 HTTPS로 60초마다 가져옵니다.", "vpsGuide": "Cloudflare, 전용 VPS, 공인 수신 포트 25, SMTP 하위 도메인, TLS, 영구 디스크와 백업을 준비하세요. VPS와 디스크는 유료일 수 있습니다. NAS는 이 서버에서 가져옵니다.", "secretGuide": "공급자에서 자격 증명을 만들고 기존 ANAS Secret에 저장하세요. 여기에는 참조만 입력합니다. 배포용과 일상 가져오기용 자격 증명을 분리하세요.", "retentionGuide": "미전달 메일은 보관합니다. 가득 차면 가장 오래된 전달 완료 사본부터 지우고, 여전히 부족하면 새 메일을 거부하고 경고합니다. 무제한 오프라인 보관을 보장하지 않습니다.", "notificationGuide": "서명된 알림은 가져오기만 시작합니다. 알림 확인은 DMS 전달 완료가 아닙니다. NAS에 공인 HTTPS가 없으면 주기적 가져오기를 사용하세요.", "quotaGuide": "공개 요금제 확인일 2026-10-26. 한도는 계정이 공유하며 실제 한도와 잔량은 검증 전까지 알 수 없습니다. Worker/VPS 요금은 별도입니다.", "resendGuide": "자체 발신 도메인을 검증하고 도메인 제한 발신 키를 만드세요. smtp.resend.com:587 STARTTLS 또는 :465 TLS, 사용자 resend. 무료 송수신 합계 월 3,000, 일 100. 도메인 자격과 이용 정책이 적용됩니다.", "smtpGuide": "검증된 도메인과 SMTP 자격 증명을 받으세요. eusend: smtp.eusend.dev:465 TLS, 사용자 eusend, 실제 발신 키. 무료 월 3,000, 일 100, 도메인/키/Webhook 각 1개. 테스트 키는 전달하지 않습니다. 다른 요금제 한도는 알 수 없습니다.", "stepInbound": "수신 방식", "stepPrerequisites": "도메인과 사전 준비", "stepLimits": "한도와 알림", "stepDeploy": "수신 배포", "stepOutbound": "발신 서비스", "stepVerify": "검증 및 활성화", "previous": "이전", "next": "다음", "stepOf": "{total}단계 중 {n}단계", "checkedAt": "상태 확인 시각: {time}", "stateNotApplicable": "해당 없음", "deployNotNeeded": "이 수신 방식은 배포할 클라우드 구성 요소가 없습니다. 발신 서비스로 진행하세요.", "deployUnavailable": "이 수신 방식은 이 페이지에서 설치할 수 없습니다. ANAS 밖에서 소스를 준비하고 마지막 단계에서 검증하세요.", "secretsKept": "이 페이지에 입력한 키와 토큰은 마지막 설치 단계가 성공하거나 페이지를 떠날 때까지 이 페이지에만 유지됩니다. 저장되지 않으며 같은 설치에서 다시 요구하지 않습니다.", "clearSecrets": "입력한 키 지우기", "observedSource": "관측된 소스", "manualSource": "소스를 직접 입력 (VPS 설치 출력에서 복사)", "chooseSource": "관측된 소스 선택…", "stepNeedsSave": "저장하지 않은 변경이 있습니다. 검사나 설치 전에 초안을 저장하세요.", "workerNote": "먼저 초안을 저장하세요. 배포 토큰과 라우팅 토큰은 따로 사용하세요. 작업 ID는 페이지가 만들고 재시도를 위해 토큰과 함께 유지합니다. 준비나 설정 저장으로 메일이 활성화되지는 않습니다.", "vpsNote": "먼저 수신 설정과 한도를 저장하세요. VPS에 제한된 bootstrap 도우미와 SSH 강제 명령을 미리 설치하고 호스트 키를 별도로 검증하세요. 소스 URL용 신뢰할 수 있는 TLS 인증서를 준비하고 TCP 25와 HTTPS를 여세요. 같은 입력으로 네 단계를 순서대로 실행하세요. 작업 ID는 페이지가 유지하며 키는 한 번만 입력하면 됩니다. 설치가 MX 활성화나 전달 검증을 뜻하지는 않습니다.", "relayNote": "이미 실행 중인 소스를 확인합니다. VPS를 설치하거나 수신을 활성화하지 않습니다. 관측된 소스가 표시되면 선택하세요. 작업 ID와 토큰은 재시도를 위해 페이지가 유지합니다.", "flowInbound": "메일 수신 경로", "flowOutbound": "메일 발신 경로", "flowCaption": "그림은 메일 흐름만 보여 주며, 이 경로가 설정되었거나 검증되었다는 뜻은 아닙니다.", "nodeSender": "발신자 메일 서버", "nodeNas": "NAS 메일 서비스 (DMS)", "nodeMailbox": "사용자 메일함 (Webmail / 클라이언트)", "nodeClient": "사용자 (Webmail / 클라이언트)", "nodeVps": "VPS 중계 (메일 보관)", "nodeR2": "비공개 R2 버킷", "nodeRecipient": "수신자 메일 서버", "nodeProvider": "SMTP 공급자 (예: eusend)", "edgeMxNas": "SMTP 포트 25 · MX가 NAS를 가리킴", "edgeMxCloudflare": "SMTP · MX가 Cloudflare를 가리킴", "edgeMxVps": "SMTP 포트 25 · MX가 VPS를 가리킴", "edgeInvoke": "Worker 실행", "edgeStore": "원본 메시지 저장", "edgeForward": "전달용 하위 도메인으로 전달 · SMTP 25", "edgePull": "NAS가 HTTPS로 가져옴 (약 60초마다)", "edgeLocal": "로컬 전달", "edgeSubmit": "메시지 제출", "edgeDirectOut": "SMTP 포트 25 직접 연결 · 지원 시 TLS", "edgeRelayOut": "인증된 SMTP 제출 · TLS", "edgeProviderOut": "공급자가 전달"}
};
const $=id=>document.getElementById(id), create=(tag,text)=>{const e=document.createElement(tag);if(text!==undefined)e.textContent=text;return e;};
let language='en',revision=0,checks={},busy=false,generation=0,statusKey=null,outboundRuntime='unknown',draftUnconfirmed=false;
let verification=null,verificationBusy=false,verificationState=null,verificationGeneration=0;
const draftUnknownWords={en:'Save result unconfirmed. Reload the saved draft before continuing.','zh-CN':'保存结果未确认，请重新读取已保存草稿后再继续。','zh-TW':'儲存結果未確認，請重新讀取已儲存草稿後再繼續。',de:'Speicherergebnis unbestätigt. Gespeicherten Entwurf vor dem Fortfahren neu laden.',es:'Resultado del guardado no confirmado. Recarga el borrador guardado antes de continuar.',fr:'Résultat de l’enregistrement non confirmé. Rechargez le brouillon avant de continuer.',ja:'保存結果を確認できません。保存済みの下書きを再読込してから続行してください。',ko:'저장 결과를 확인할 수 없습니다. 저장된 초안을 다시 불러온 후 계속하세요.'};
const draftChangedWords={en:'The submitted draft was saved, but these fields changed during saving. Copy your unsaved edits, then reload before continuing.','zh-CN':'提交的草稿已保存，但保存期间字段发生变化。请先复制未保存的修改，再重新读取后继续。','zh-TW':'提交的草稿已儲存，但儲存期間欄位發生變化。請先複製未儲存的修改，再重新讀取後繼續。',de:'Der übermittelte Entwurf wurde gespeichert, aber die Felder wurden währenddessen geändert. Ungespeicherte Änderungen kopieren und neu laden.',es:'Se guardó el borrador enviado, pero los campos cambiaron durante el guardado. Copia los cambios sin guardar y recarga.',fr:'Le brouillon envoyé a été enregistré, mais les champs ont changé entre-temps. Copiez les modifications non enregistrées puis rechargez.',ja:'送信した下書きは保存されましたが、保存中に入力が変更されました。未保存の変更をコピーしてから再読込してください。',ko:'제출한 초안은 저장되었지만 저장 중 입력이 변경되었습니다. 저장되지 않은 내용을 복사한 뒤 다시 불러오세요.'};
const t=(key,args={})=>{let text=(words[language]||words.en)[key]??words.en[key];for(const [name,value]of Object.entries(args))text=text.replaceAll('{'+name+'}',value);return text;}, guide=t;
const directGuide={
 en:['Direct sending','DMS sends to the recipient’s mail server on outbound TCP 25. Check IP, reverse DNS, SPF, DKIM and DMARC; actual delivery must be verified. TLS is used when available; otherwise delivery may be unencrypted, without mandatory certificate verification.'],
 'zh-CN':['直接发送','DMS 通过出站 TCP 25 连接收件服务器。请检查公网 IP、反向解析、SPF、DKIM 和 DMARC，并验证实际投递。优先使用 TLS；对方不支持时可能明文传输，且不强制验证对方证书。'],
 'zh-TW':['直接傳送','DMS 使用輸出 TCP 25 連接收件伺服器。請檢查公網 IP、反向解析、SPF、DKIM 和 DMARC，並驗證實際投遞。優先使用 TLS；對方不支援時可能明文傳輸，且不強制驗證對方憑證。'],
 de:['Direktversand','DMS verbindet sich über ausgehendes TCP 25 mit dem Empfängerserver. IP, Reverse DNS, SPF, DKIM, DMARC und Zustellung prüfen. TLS wird bevorzugt; sonst ist Klartext möglich. Zertifikate werden nicht zwingend geprüft.'],
 es:['Envío directo','DMS conecta con el servidor receptor mediante TCP 25 saliente. Comprueba IP, DNS inverso, SPF, DKIM, DMARC y entrega real. Se prefiere TLS; de no estar disponible puede usarse texto plano, sin verificación obligatoria del certificado.'],
 fr:['Envoi direct','DMS utilise le port TCP 25 sortant vers le serveur destinataire. Vérifiez IP, DNS inverse, SPF, DKIM, DMARC et livraison réelle. TLS est privilégié ; sinon le transfert peut être en clair, sans validation obligatoire du certificat.'],
 ja:['直接送信','DMS は送信 TCP 25 で受信サーバーに接続します。IP、逆引き DNS、SPF、DKIM、DMARC と実配信を確認します。TLS を優先しますが、非対応時は平文となる場合があり、証明書の検証は必須ではありません。'],
 ko:['직접 발송','DMS는 송신 TCP 25로 수신 서버에 연결합니다. IP, 역방향 DNS, SPF, DKIM, DMARC 및 실제 전달을 확인하세요. TLS를 우선하지만 미지원 시 평문으로 전송될 수 있고 인증서 검증은 필수가 아닙니다.']
};
const directInbound={
 en:['Direct receiving','Mail servers connect to NAS on public TCP 25. Verify MX, IP addresses, TLS and actual delivery. While NAS is offline, senders may retry only for a limited time; delivery and retention are not guaranteed.'],
 'zh-CN':['直接收件','发件服务器通过公网 TCP 25 连接 NAS。请检查 MX、IP、TLS 和实际投递。NAS 离线时依赖发件方有限重试，不能保证邮件保留或最终送达。'],
 'zh-TW':['直接收信','寄件伺服器透過公網 TCP 25 連接 NAS。請檢查 MX、IP、TLS 和實際投遞。NAS 離線時仰賴寄件方有限重試，不能保證郵件保留或最終送達。'],
 de:['Direktempfang','Mailserver verbinden sich über öffentliches TCP 25 mit dem NAS. MX, IP, TLS und Zustellung prüfen. Bei Ausfall hängt die begrenzte Wiederholung vom Absender ab; Aufbewahrung und Zustellung sind nicht garantiert.'],
 es:['Recepción directa','Los servidores conectan con el NAS por TCP 25 público. Verifica MX, IP, TLS y entrega. Si el NAS está desconectado, los reintentos dependen del remitente; no se garantiza la conservación ni la entrega.'],
 fr:['Réception directe','Les serveurs contactent le NAS par TCP 25 public. Vérifiez MX, IP, TLS et livraison. Hors ligne, les tentatives dépendent de l’expéditeur ; conservation et livraison ne sont pas garanties.'],
 ja:['直接受信','メールサーバーは公開 TCP 25 で NAS に接続します。MX、IP、TLS と実配信を確認してください。NAS がオフラインの間は送信側の有限の再試行に依存し、保存や配信は保証されません。'],
 ko:['직접 수신','메일 서버가 공개 TCP 25로 NAS에 연결합니다. MX, IP, TLS와 실제 배달을 확인하세요. NAS가 오프라인이면 발신자의 제한된 재시도에 의존하며 보관이나 배달을 보장하지 않습니다.']
};
const deliveryRisk={
 en:'A direct-sending IP may be untrusted, causing rejection or spam placement. Third-party services also cannot guarantee inbox placement.',
 'zh-CN':'直接发送时，发信 IP 的信誉可能导致拒收或进入垃圾邮件；使用第三方服务也不能保证进入收件箱。',
 'zh-TW':'直接傳送時，寄件 IP 的信譽可能導致拒收或進入垃圾郵件；第三方服務也不能保證進入收件匣。',
 de:'Die Reputation der direkten Versand-IP kann zu Ablehnung oder Spam führen. Auch Drittanbieter garantieren keinen Posteingang.',
 es:'La reputación de la IP directa puede causar rechazo o spam. Los servicios externos tampoco garantizan la bandeja de entrada.',
 fr:'La réputation de l’IP directe peut entraîner un rejet ou un classement en indésirable. Un prestataire ne garantit pas non plus la boîte de réception.',
 ja:'直接送信の IP の評価により拒否や迷惑メールになる場合があります。外部サービスでも受信トレイへの配信は保証されません。',
 ko:'직접 발송 IP의 평판에 따라 거부되거나 스팸으로 분류될 수 있습니다. 외부 서비스도 받은편지함 도착을 보장하지 않습니다.'
};
const outboundRuntimeWords={
 en:['Live sending route: not configured.','Live sending route observed; delivery is unverified.','Live sending route: unknown.'],
 'zh-CN':['当前发信路由：未配置。','已观察到当前发信路由；实际投递尚未验证。','当前发信路由：未知。'],
 'zh-TW':['目前寄信路由：未設定。','已觀測目前寄信路由；實際投遞尚未驗證。','目前寄信路由：未知。'],
 de:['Aktuelle Senderoute: nicht eingerichtet.','Senderoute beobachtet; Zustellung ungeprüft.','Aktuelle Senderoute: unbekannt.'],
 es:['Ruta de envío actual: sin configurar.','Ruta de envío observada; entrega sin verificar.','Ruta de envío actual: desconocida.'],
 fr:['Route d’envoi actuelle : non configurée.','Route d’envoi observée ; livraison non vérifiée.','Route d’envoi actuelle : inconnue.'],
 ja:['現在の送信経路：未設定。','送信経路を確認しました。実際の配信は未検証です。','現在の送信経路：不明。'],
 ko:['현재 발송 경로: 설정되지 않음.','발송 경로가 관측되었으나 실제 배달은 미확인입니다.','현재 발송 경로: 알 수 없음.']
};
const outboundRefreshWords={en:'Refresh sending status','zh-CN':'刷新发信状态','zh-TW':'重新整理寄信狀態',de:'Versandstatus aktualisieren',es:'Actualizar estado de envío',fr:'Actualiser l’état d’envoi',ja:'送信状態を更新',ko:'발송 상태 새로고침'};
const queueWords={
 en:['Check Postfix queue','Checking queue…','Queued mail observed','No queued mail observed','Queue status unknown','This includes incoming mail. A changing queue can be missed; this observation does not authorize a route change or guarantee an empty queue.'],
 'zh-CN':['检查 Postfix 队列','正在检查队列…','观察到队列邮件','未观察到队列邮件','队列状态未知','此检查也包含入站邮件。队列变化时可能漏项；本次观察不能授权切换路由，也不能保证队列为空。'],
 'zh-TW':['檢查 Postfix 佇列','正在檢查佇列…','觀察到佇列郵件','未觀察到佇列郵件','佇列狀態未知','此檢查也包含入站郵件。佇列變動時可能漏項；本次觀察不能授權切換路由，也不能保證佇列為空。'],
 de:['Postfix-Warteschlange prüfen','Warteschlange wird geprüft…','E-Mails in Warteschlange beobachtet','Keine E-Mail beobachtet','Warteschlangenstatus unbekannt','Auch eingehende E-Mails sind enthalten. Bei Änderungen können Einträge fehlen; diese Beobachtung erlaubt keinen Routenwechsel und garantiert keine leere Warteschlange.'],
 es:['Comprobar cola de Postfix','Comprobando cola…','Correo en cola observado','No se observó correo en cola','Estado de cola desconocido','Incluye correo entrante. Una cola cambiante puede omitir mensajes; esta observación no autoriza cambiar la ruta ni garantiza una cola vacía.'],
 fr:['Vérifier la file Postfix','Vérification de la file…','Messages en file observés','Aucun message en file observé','État de la file inconnu','Le courrier entrant est inclus. Une file changeante peut omettre des messages ; cette observation n’autorise pas un changement de route et ne garantit pas une file vide.'],
 ja:['Postfix キューを確認','キューを確認中…','キュー内のメールを確認','キュー内のメールは確認されませんでした','キューの状態は不明です','受信メールも含みます。キューの変動中は一部が表示されない場合があり、この確認は経路変更の許可や空の保証にはなりません。'],
 ko:['Postfix 대기열 확인','대기열 확인 중…','대기 중인 메일 확인됨','대기 중인 메일이 관측되지 않음','대기열 상태 알 수 없음','수신 메일도 포함됩니다. 대기열이 변경되는 동안 일부가 누락될 수 있으며, 이 결과는 경로 변경 승인이나 빈 대기열을 보장하지 않습니다.']
};
let queueResult=null,queueBusy=false;
function renderQueue(){const w=queueWords[language]||queueWords.en;$('queue-check').textContent=w[0];$('queue-check').disabled=busy||queueBusy;$('queue-note').textContent=w[5];let result=queueBusy?w[1]:'';if(!queueBusy&&queueResult){result=w[{'queued-observed':2,'none-observed':3,unknown:4}[queueResult.status]??4];if(queueResult.checked_at)result+=' · '+new Date(queueResult.checked_at).toLocaleString(language);}$('queue-result').textContent=result;}
const outboundResultWords={
 title:{en:'Observed sending results','zh-CN':'已观察到的发信结果','zh-TW':'已觀察到的寄信結果',de:'Beobachtete Versandergebnisse',es:'Resultados de envío observados',fr:'Résultats d’envoi observés',ja:'観測した送信結果',ko:'관찰된 발송 결과'},
 refresh:{en:'Refresh saved results','zh-CN':'刷新已保存的结果','zh-TW':'重新整理已儲存的結果',de:'Gespeicherte Ergebnisse aktualisieren',es:'Actualizar resultados guardados',fr:'Actualiser les résultats enregistrés',ja:'保存済みの結果を更新',ko:'저장된 결과 새로고침'},
 notRead:{en:'Saved results have not been read.','zh-CN':'尚未读取已保存的结果。','zh-TW':'尚未讀取已儲存的結果。',de:'Gespeicherte Ergebnisse wurden noch nicht gelesen.',es:'Aún no se han leído los resultados guardados.',fr:'Les résultats enregistrés n’ont pas encore été lus.',ja:'保存済みの結果はまだ読み取っていません。',ko:'저장된 결과를 아직 읽지 않았습니다.'},
 reading:{en:'Reading saved results…','zh-CN':'正在读取已保存的结果…','zh-TW':'正在讀取已儲存的結果…',de:'Gespeicherte Ergebnisse werden gelesen…',es:'Leyendo resultados guardados…',fr:'Lecture des résultats enregistrés…',ja:'保存済みの結果を読み取り中…',ko:'저장된 결과 읽는 중…'},
 unavailable:{en:'Saved results are unavailable. The observation is unknown.','zh-CN':'无法读取已保存的结果；观察状态未知。','zh-TW':'無法讀取已儲存的結果；觀察狀態未知。',de:'Gespeicherte Ergebnisse sind nicht verfügbar. Die Beobachtung ist unbekannt.',es:'Los resultados guardados no están disponibles. La observación es desconocida.',fr:'Les résultats enregistrés sont indisponibles. L’observation est inconnue.',ja:'保存済みの結果を読み取れません。観測状態は不明です。',ko:'저장된 결과를 읽을 수 없습니다. 관찰 상태를 알 수 없습니다.'},
 scope:{en:'These counts are native SMTP result records in the displayed time window, not unique messages or recipients. Retries and rereading a different log segment can count a result again.','zh-CN':'统计单位为所示时间窗内的原生 SMTP 结果记录，不是去重后的邮件数或收件人数。重试或重新读取不同日志分段可能重复计入结果。','zh-TW':'統計單位為所示時間範圍內的原生 SMTP 結果記錄，不是去重後的郵件數或收件人數。重試或重新讀取不同日誌分段可能重複計入結果。',de:'Gezählt werden native SMTP-Ergebnisdatensätze im angezeigten Zeitraum, keine eindeutigen Nachrichten oder Empfänger. Wiederholungen und erneutes Lesen eines anderen Protokollsegments können ein Ergebnis erneut zählen.',es:'Se cuentan registros de resultados SMTP nativos en el intervalo mostrado, no mensajes ni destinatarios únicos. Los reintentos y la relectura de otro segmento del registro pueden volver a contar un resultado.',fr:'Ces nombres comptent les enregistrements de résultats SMTP natifs sur la période affichée, pas les messages ni les destinataires uniques. Les nouvelles tentatives et la relecture d’un autre segment du journal peuvent recompter un résultat.',ja:'表示期間内のネイティブ SMTP 結果レコード数です。一意なメッセージ数や宛先数ではありません。再試行や別のログ区間の再読み取りで同じ結果を再度数える場合があります。',ko:'표시된 기간의 네이티브 SMTP 결과 레코드 수이며 고유 메시지나 수신자 수가 아닙니다. 재시도와 다른 로그 구간의 재읽기로 같은 결과가 다시 집계될 수 있습니다.'},
 meaning:{en:'Upstream acceptance does not prove recipient inbox delivery. Native failures do not always include a remote SMTP refusal. Rate or quota reports do not reveal an account balance or reset time. Refresh reads saved observations; retries remain managed by Postfix.','zh-CN':'上游接受不代表已进入收件箱。原生失败不一定包含远端 SMTP 拒绝。限速或额度报告不能证明账户余额或重置时间。刷新仅读取已保存的观察，重试仍由 Postfix 管理。','zh-TW':'上游接受不代表已進入收件匣。原生失敗不一定包含遠端 SMTP 拒絕。限速或額度報告不能證明帳戶餘額或重設時間。重新整理僅讀取已儲存的觀察，重試仍由 Postfix 管理。',de:'Annahme durch den nächsten Server belegt keine Zustellung im Posteingang. Native Fehler enthalten nicht immer eine entfernte SMTP-Ablehnung. Raten- oder Kontingentmeldungen belegen weder Restkontingent noch Rücksetzzeit. Aktualisieren liest gespeicherte Beobachtungen; Postfix verwaltet weiterhin Wiederholungen.',es:'La aceptación del servidor siguiente no demuestra entrega en la bandeja de entrada. Los fallos nativos no siempre incluyen un rechazo SMTP remoto. Los avisos de límites o cuotas no revelan saldo ni reinicio. Actualizar lee observaciones guardadas; Postfix sigue gestionando los reintentos.',fr:'L’acceptation par le serveur suivant ne prouve pas la remise en boîte de réception. Les échecs natifs n’incluent pas toujours un refus SMTP distant. Les signalements de limite ou de quota ne donnent ni solde ni date de réinitialisation. L’actualisation lit les observations enregistrées ; Postfix gère les nouvelles tentatives.',ja:'上流の受理は受信トレイへの配信を証明しません。ネイティブの失敗に遠隔 SMTP 拒否が含まれるとは限りません。制限や容量の報告から残量やリセット時刻は分かりません。更新は保存済みの観測を読むだけで、再試行は引き続き Postfix が管理します。',ko:'상위 서버의 수락은 받은편지함 배달을 증명하지 않습니다. 네이티브 실패에 원격 SMTP 거부가 항상 포함되지는 않습니다. 속도나 할당량 보고로 잔여량과 초기화 시각을 알 수 없습니다. 새로고침은 저장된 관찰만 읽으며 재시도는 Postfix가 관리합니다.'},
 freshness:{en:'Observation freshness','zh-CN':'观察时效','zh-TW':'觀察時效',de:'Aktualität der Beobachtung',es:'Vigencia de la observación',fr:'Actualité de l’observation',ja:'観測の鮮度',ko:'관찰 최신성'},
 fresh:{en:'Fresh','zh-CN':'近期','zh-TW':'近期',de:'Aktuell',es:'Reciente',fr:'Récente',ja:'最新',ko:'최신'},
 stale:{en:'Stale or incomplete','zh-CN':'过期或尚未完整','zh-TW':'過期或尚未完整',de:'Veraltet oder unvollständig',es:'Antigua o incompleta',fr:'Ancienne ou incomplète',ja:'古い、または未完了',ko:'오래되었거나 불완전'},
 checkedAt:{en:'Results read at','zh-CN':'结果读取时间','zh-TW':'結果讀取時間',de:'Ergebnisse gelesen am',es:'Resultados leídos a las',fr:'Résultats lus à',ja:'結果の読み取り時刻',ko:'결과 읽기 시각'},
 lastAttempt:{en:'Last observation attempt','zh-CN':'最近一次观察尝试','zh-TW':'最近一次觀察嘗試',de:'Letzter Beobachtungsversuch',es:'Último intento de observación',fr:'Dernière tentative d’observation',ja:'最後の観測試行',ko:'마지막 관찰 시도'},
 lastSuccess:{en:'Last successful observation','zh-CN':'最近一次成功观察','zh-TW':'最近一次成功觀察',de:'Letzte erfolgreiche Beobachtung',es:'Última observación correcta',fr:'Dernière observation réussie',ja:'最後に成功した観測',ko:'마지막 성공한 관찰'},
 sourceStarted:{en:'Current observation source started','zh-CN':'当前观察来源启动时间','zh-TW':'目前觀察來源啟動時間',de:'Beginn der aktuellen Beobachtungsquelle',es:'Inicio del origen de observación actual',fr:'Démarrage de la source d’observation actuelle',ja:'現在の観測元の開始時刻',ko:'현재 관찰 소스 시작 시각'},
 coverage:{en:'History coverage','zh-CN':'历史覆盖范围','zh-TW':'歷史涵蓋範圍',de:'Verlaufsabdeckung',es:'Cobertura del historial',fr:'Couverture de l’historique',ja:'履歴の対象範囲',ko:'이력 범위'},
 continuous:{en:'Continuous in this window','zh-CN':'此时间窗内连续','zh-TW':'此時間範圍內連續',de:'In diesem Zeitraum durchgehend',es:'Continua en este intervalo',fr:'Continue sur cette période',ja:'この期間内で連続',ko:'이 기간 내 연속'},
 partial:{en:'Partial','zh-CN':'部分','zh-TW':'部分',de:'Teilweise',es:'Parcial',fr:'Partielle',ja:'一部のみ',ko:'부분적'},
 from:{en:'Window starts','zh-CN':'时间窗开始','zh-TW':'時間範圍開始',de:'Beginn des Zeitraums',es:'Inicio del intervalo',fr:'Début de la période',ja:'対象期間の開始',ko:'기간 시작'},
 through:{en:'Observed through','zh-CN':'已观察至','zh-TW':'已觀察至',de:'Beobachtet bis',es:'Observado hasta',fr:'Observé jusqu’à',ja:'観測済みの終了時刻',ko:'관찰 완료 시각'},
 gap:{en:'Coverage gap','zh-CN':'覆盖缺口','zh-TW':'涵蓋缺口',de:'Abdeckungslücke',es:'Brecha de cobertura',fr:'Lacune de couverture',ja:'対象範囲の欠落',ko:'범위 공백'},
 retentionLimited:{en:'Retained history limit reached','zh-CN':'已达到历史保留上限','zh-TW':'已達歷史保留上限',de:'Grenze des gespeicherten Verlaufs erreicht',es:'Límite del historial conservado alcanzado',fr:'Limite de l’historique conservé atteinte',ja:'履歴保持の上限に到達',ko:'보관 이력 한도 도달'},
 hasMore:{en:'More observations pending','zh-CN':'仍有观察待处理','zh-TW':'仍有觀察待處理',de:'Weitere Beobachtungen ausstehend',es:'Hay más observaciones pendientes',fr:'Autres observations en attente',ja:'未処理の観測あり',ko:'추가 관찰 처리 대기'},
 yes:{en:'Yes','zh-CN':'是','zh-TW':'是',de:'Ja',es:'Sí',fr:'Oui',ja:'はい',ko:'예'},
 no:{en:'No','zh-CN':'否','zh-TW':'否',de:'Nein',es:'No',fr:'Non',ja:'いいえ',ko:'아니요'},
 none:{en:'None recorded','zh-CN':'无已记录项','zh-TW':'無已記錄項',de:'Keine aufgezeichnet',es:'Ninguno registrado',fr:'Aucun enregistré',ja:'記録なし',ko:'기록 없음'},
 records:{en:'Native SMTP result records','zh-CN':'原生 SMTP 结果记录数','zh-TW':'原生 SMTP 結果記錄數',de:'Native SMTP-Ergebnisdatensätze',es:'Registros de resultados SMTP nativos',fr:'Enregistrements de résultats SMTP natifs',ja:'ネイティブ SMTP 結果レコード数',ko:'네이티브 SMTP 결과 레코드 수'},
 accepted:{en:'Upstream acceptance records','zh-CN':'上游接受记录数','zh-TW':'上游接受記錄數',de:'Annahmedatensätze des nächsten Servers',es:'Registros de aceptación del servidor siguiente',fr:'Enregistrements d’acceptation du serveur suivant',ja:'上流で受理されたレコード数',ko:'상위 서버 수락 레코드 수'},
 temporary:{en:'Native temporary-failure records','zh-CN':'原生暂时失败记录数','zh-TW':'原生暫時失敗記錄數',de:'Native Datensätze vorübergehender Fehler',es:'Registros de fallos temporales nativos',fr:'Enregistrements d’échecs temporaires natifs',ja:'ネイティブの一時的失敗レコード数',ko:'네이티브 일시적 실패 레코드 수'},
 permanent:{en:'Native permanent-failure records','zh-CN':'原生永久失败记录数','zh-TW':'原生永久失敗記錄數',de:'Native Datensätze dauerhafter Fehler',es:'Registros de fallos permanentes nativos',fr:'Enregistrements d’échecs permanents natifs',ja:'ネイティブの恒久的失敗レコード数',ko:'네이티브 영구 실패 레코드 수'},
 unknownOutcome:{en:'Records with unknown outcome','zh-CN':'结果未知的记录数','zh-TW':'結果未知的記錄數',de:'Datensätze mit unbekanntem Ergebnis',es:'Registros con resultado desconocido',fr:'Enregistrements au résultat inconnu',ja:'結果が不明なレコード数',ko:'결과를 알 수 없는 레코드 수'},
 categories:{en:'Observed failure categories','zh-CN':'已观察到的失败分类','zh-TW':'已觀察到的失敗分類',de:'Beobachtete Fehlerkategorien',es:'Categorías de fallos observados',fr:'Catégories d’échecs observés',ja:'観測した失敗分類',ko:'관찰된 실패 분류'},
 lastError:{en:'Last observation error','zh-CN':'最近一次观察错误','zh-TW':'最近一次觀察錯誤',de:'Letzter Beobachtungsfehler',es:'Último error de observación',fr:'Dernière erreur d’observation',ja:'最後の観測エラー',ko:'마지막 관찰 오류'},
 quotaRemaining:{en:'Account quota remaining','zh-CN':'账户剩余额度','zh-TW':'帳戶剩餘額度',de:'Verbleibendes Kontokontingent',es:'Cuota restante de la cuenta',fr:'Quota restant du compte',ja:'アカウントの残り割当量',ko:'계정 잔여 할당량'},
 quotaReset:{en:'Account quota reset time','zh-CN':'账户额度重置时间','zh-TW':'帳戶額度重設時間',de:'Rücksetzzeit des Kontokontingents',es:'Reinicio de la cuota de la cuenta',fr:'Réinitialisation du quota du compte',ja:'アカウント割当量のリセット時刻',ko:'계정 할당량 초기화 시각'},
 connection:{en:'Native connection failure','zh-CN':'原生连接失败','zh-TW':'原生連線失敗',de:'Nativer Verbindungsfehler',es:'Fallo de conexión nativo',fr:'Échec de connexion natif',ja:'ネイティブ接続の失敗',ko:'네이티브 연결 실패'},
 rate:{en:'Rate limit reported by upstream','zh-CN':'上游报告限速','zh-TW':'上游回報限速',de:'Vom nächsten Server gemeldetes Ratenlimit',es:'Límite de frecuencia informado por el servidor siguiente',fr:'Limite de débit signalée par le serveur suivant',ja:'上流が報告したレート制限',ko:'상위 서버에서 보고한 속도 제한'},
 quota:{en:'Account quota exhaustion reported by upstream','zh-CN':'上游报告账户额度耗尽','zh-TW':'上游回報帳戶額度耗盡',de:'Vom nächsten Server gemeldetes erschöpftes Kontokontingent',es:'Cuota de cuenta agotada informada por el servidor siguiente',fr:'Épuisement du quota de compte signalé par le serveur suivant',ja:'上流が報告したアカウント割当量の超過',ko:'상위 서버에서 보고한 계정 할당량 소진'},
 inconsistent:{en:'Inconsistent native result','zh-CN':'原生结果不一致','zh-TW':'原生結果不一致',de:'Widersprüchliches natives Ergebnis',es:'Resultado nativo incoherente',fr:'Résultat natif incohérent',ja:'ネイティブ結果の不整合',ko:'일관되지 않은 네이티브 결과'},
 observerStarted:{en:'Observation began here','zh-CN':'观察从此处开始','zh-TW':'觀察從此處開始',de:'Beobachtung begann hier',es:'La observación comenzó aquí',fr:'L’observation a commencé ici',ja:'ここから観測を開始',ko:'이 지점에서 관찰 시작'},
 observerRestarted:{en:'Observation restarted','zh-CN':'观察已重新启动','zh-TW':'觀察已重新啟動',de:'Beobachtung neu gestartet',es:'La observación se reinició',fr:'L’observation a redémarré',ja:'観測を再開始',ko:'관찰 다시 시작'},
 sourceChanged:{en:'Observation source changed','zh-CN':'观察来源已变化','zh-TW':'觀察來源已變更',de:'Beobachtungsquelle geändert',es:'El origen de observación cambió',fr:'La source d’observation a changé',ja:'観測元が変更されました',ko:'관찰 소스 변경'},
 logReplaced:{en:'Native log replaced','zh-CN':'原生日志已替换','zh-TW':'原生日誌已替換',de:'Natives Protokoll ersetzt',es:'Se reemplazó el registro nativo',fr:'Journal natif remplacé',ja:'ネイティブログが置換されました',ko:'네이티브 로그 교체'},
 logTruncated:{en:'Native log truncated','zh-CN':'原生日志已截断','zh-TW':'原生日誌已截斷',de:'Natives Protokoll gekürzt',es:'Se truncó el registro nativo',fr:'Journal natif tronqué',ja:'ネイティブログが切り詰められました',ko:'네이티브 로그 잘림'},
 logRewritten:{en:'Native log rewritten','zh-CN':'原生日志已改写','zh-TW':'原生日誌已改寫',de:'Natives Protokoll umgeschrieben',es:'Se reescribió el registro nativo',fr:'Journal natif réécrit',ja:'ネイティブログが書き換えられました',ko:'네이티브 로그 다시 쓰임'},
 segmentUnavailable:{en:'Previous log segment unavailable','zh-CN':'上一日志分段不可用','zh-TW':'上一日誌分段無法使用',de:'Vorheriges Protokollsegment nicht verfügbar',es:'El segmento anterior del registro no está disponible',fr:'Segment précédent du journal indisponible',ja:'以前のログ区間を利用できません',ko:'이전 로그 구간을 사용할 수 없음'},
 layoutUnsupported:{en:'Native log layout unsupported','zh-CN':'原生日志布局不受支持','zh-TW':'原生日誌配置不受支援',de:'Natives Protokollformat nicht unterstützt',es:'El formato del registro nativo no es compatible',fr:'Format du journal natif non pris en charge',ja:'ネイティブログの形式は未対応です',ko:'지원되지 않는 네이티브 로그 형식'},
 multipleGaps:{en:'Multiple coverage gaps','zh-CN':'存在多个覆盖缺口','zh-TW':'存在多個涵蓋缺口',de:'Mehrere Abdeckungslücken',es:'Varias brechas de cobertura',fr:'Plusieurs lacunes de couverture',ja:'複数の対象範囲の欠落',ko:'여러 범위 공백'},
 readUnavailable:{en:'Native observation read unavailable','zh-CN':'原生观察读取不可用','zh-TW':'原生觀察讀取無法使用',de:'Native Beobachtung nicht lesbar',es:'La lectura de observaciones nativas no está disponible',fr:'Lecture des observations natives indisponible',ja:'ネイティブ観測を読み取れません',ko:'네이티브 관찰을 읽을 수 없음'},
 responseInvalid:{en:'Native observation response invalid','zh-CN':'原生观察响应无效','zh-TW':'原生觀察回應無效',de:'Ungültige native Beobachtungsantwort',es:'La respuesta de observación nativa no es válida',fr:'Réponse d’observation native invalide',ja:'ネイティブ観測の応答が無効です',ko:'잘못된 네이티브 관찰 응답'},
 conflict:{en:'Saved observation conflicts','zh-CN':'已保存的观察存在冲突','zh-TW':'已儲存的觀察存在衝突',de:'Gespeicherte Beobachtung widerspricht',es:'La observación guardada entra en conflicto',fr:'Conflit dans l’observation enregistrée',ja:'保存済みの観測に競合があります',ko:'저장된 관찰 충돌'},
 storeUnavailable:{en:'Observation storage unavailable','zh-CN':'观察记录存储不可用','zh-TW':'觀察記錄儲存無法使用',de:'Beobachtungsspeicher nicht verfügbar',es:'El almacenamiento de observaciones no está disponible',fr:'Stockage des observations indisponible',ja:'観測の保存先を利用できません',ko:'관찰 저장소를 사용할 수 없음'}
};
const outboundResultWord=key=>outboundResultWords[key]?.[language]??outboundResultWords[key]?.en??t('stateUnknown');
const outboundResultCategories={'temporary-rejection':'temporary','permanent-rejection':'permanent','connection-failed':'connection','rate-limit-reported':'rate','account-quota-exhausted-reported':'quota','native-result-inconsistent':'inconsistent'};
const outboundResultGaps={'observer-started':'observerStarted','observer-restarted':'observerRestarted','observer-source-changed':'sourceChanged','native-log-replaced':'logReplaced','native-log-truncated':'logTruncated','native-log-rewritten':'logRewritten','cursor-segment-unavailable':'segmentUnavailable','native-layout-unsupported':'layoutUnsupported','multiple-gaps':'multipleGaps','retained-history-limit':'retentionLimited'};
const outboundResultErrors={'native-read-unavailable':'readUnavailable','native-response-invalid':'responseInvalid','observation-conflict':'conflict','observation-store-unavailable':'storeUnavailable','unknown-error':'unknown'};
let outboundResults=null,outboundResultsRead=false,outboundResultsBusy=false,outboundResultsError=false;
function cleanOutboundResults(value){
 const object=x=>x!==null&&typeof x==='object'&&!Array.isArray(x),number=x=>Number.isSafeInteger(x)&&x>=0&&x<=100000;
 const time=x=>typeof x==='string'&&/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?(?:Z|[+-]\d\d:\d\d)$/.test(x)&&Number.isFinite(Date.parse(x))?x:null;
 if(!object(value)||value.schema!=='anas.mail-outbound-results/v1'||!object(value.observation)||!object(value.account_quota))throw Error('results');
 const v=value.observation,q=value.account_quota;
 if(v.scope!=='native-smtp-egress-attempt-events'||v.retry_owner!=='postfix'||v.recipient_inbox_arrival!=='unverified'||q.state!=='unknown'||q.remaining!==null||q.reset_at!==null||!object(v.coverage)||typeof v.has_more!=='boolean'||typeof v.coverage.retention_limited!=='boolean')throw Error('results');
 const freshness=['fresh','stale','unknown'].includes(v.freshness)?v.freshness:'unknown';
 const coverage=['continuous','partial','unknown'].includes(v.coverage.state)?v.coverage.state:'unknown';
 const result={freshness,coverage,checked_at:time(v.checked_at),last_attempt:time(v.last_attempt),last_success:time(v.last_success),source_started_at:time(v.source_started_at),
  from:time(v.coverage.from),through:time(v.coverage.through),gap:v.coverage.gap_reason===''?'none':Object.hasOwn(outboundResultGaps,v.coverage.gap_reason)?outboundResultGaps[v.coverage.gap_reason]:'unknown',
  retention_limited:v.coverage.retention_limited,has_more:v.has_more,last_error:v.last_error===''?'none':Object.hasOwn(outboundResultErrors,v.last_error)?outboundResultErrors[v.last_error]:'unknown',counts:null,error_counts:null};
 if(v.counts!==null&&v.counts!==undefined){
  if(!object(v.counts))throw Error('results');
  const keys=['native_result_records','upstream_accepted','temporary_failure','permanent_failure','unknown_outcome'];
  if(!keys.every(k=>number(v.counts[k]))||v.counts.native_result_records!==keys.slice(1).reduce((n,k)=>n+v.counts[k],0))throw Error('results');
  if(!object(v.error_counts)||Object.keys(v.error_counts).length>16)throw Error('results');
  const errors={};let total=0;
  for(const [key,count]of Object.entries(v.error_counts)){
   if(!number(count))throw Error('results');total+=count;
   const label=Object.hasOwn(outboundResultCategories,key)?outboundResultCategories[key]:'unknown';errors[label]=(errors[label]||0)+count;
  }
  if(total!==v.counts.temporary_failure+v.counts.permanent_failure+v.counts.unknown_outcome)throw Error('results');
   if(freshness!=='unknown'&&coverage!=='unknown'&&!v.has_more&&(v.counts.native_result_records>0||freshness==='fresh'&&coverage==='continuous')){
   if(!result.checked_at||!result.from||!result.through||Date.parse(result.from)>Date.parse(result.through)||Date.parse(result.through)>Date.parse(result.checked_at))throw Error('results');
   result.counts=Object.fromEntries(keys.map(k=>[k,v.counts[k]]));result.error_counts=errors;
  }
 }
 return result;
}
function renderOutboundResults(){
 let root=$('outbound-results');if(!root){root=create('section');root.id='outbound-results';root.className='guide';$('queue-result').after(root);}
 root.replaceChildren(create('h3',outboundResultWord('title')),create('p',outboundResultWord('scope')),create('p',outboundResultWord('meaning')));
 const button=create('button',outboundResultWord('refresh'));button.id='outbound-results-refresh';button.type='button';button.disabled=busy||outboundResultsBusy;button.addEventListener('click',()=>void loadOutboundResults());root.append(button);
 const status=create('p',outboundResultsBusy?outboundResultWord('reading'):outboundResultsError?outboundResultWord('unavailable'):!outboundResultsRead?outboundResultWord('notRead'):'');
 status.id='outbound-results-status';status.setAttribute('role','status');status.setAttribute('aria-live','polite');root.append(status);
 const data=outboundResults,details=create('dl'),unknown=t('stateUnknown');
 const row=(key,label,value)=>{const dt=create('dt',label),dd=create('dd',String(value));dd.dataset.outboundResultField=key;details.append(dt,dd);};
 row('freshness',outboundResultWord('freshness'),data?outboundResultWord(data.freshness):unknown);
 for(const [key,label]of [['checked_at','checkedAt'],['last_attempt','lastAttempt'],['last_success','lastSuccess'],['source_started_at','sourceStarted']])row(key,outboundResultWord(label),runtimeTime(data?.[key]));
 row('coverage',outboundResultWord('coverage'),data?outboundResultWord(data.coverage):unknown);
 row('from',outboundResultWord('from'),runtimeTime(data?.from));row('through',outboundResultWord('through'),runtimeTime(data?.through));
 row('gap',outboundResultWord('gap'),data?outboundResultWord(data.gap):unknown);
 for(const [key,label]of [['retention_limited','retentionLimited'],['has_more','hasMore']])row(key,outboundResultWord(label),data?outboundResultWord(data[key]?'yes':'no'):unknown);
 for(const [key,label]of [['native_result_records','records'],['upstream_accepted','accepted'],['temporary_failure','temporary'],['permanent_failure','permanent'],['unknown_outcome','unknownOutcome']])row(key,outboundResultWord(label),data?.counts?data.counts[key]:unknown);
 const errors=data?.error_counts?Object.entries(data.error_counts).filter(([,n])=>n>0).map(([key,n])=>outboundResultWord(key)+': '+n).join('; '):null;
 row('error_counts',outboundResultWord('categories'),errors===null?unknown:errors||outboundResultWord('none'));
 row('last_error',outboundResultWord('lastError'),data?outboundResultWord(data.last_error):unknown);
 row('quota_remaining',outboundResultWord('quotaRemaining'),unknown);row('quota_reset_at',outboundResultWord('quotaReset'),unknown);root.append(details);
}
async function loadOutboundResults(){
 if(busy||outboundResultsBusy)return;outboundResultsBusy=true;outboundResultsError=false;renderOutboundResults();
 try{
  const response=await fetch('/api/setup/outbound-results',{method:'POST',credentials:'same-origin',cache:'no-store',signal:AbortSignal.timeout(10000)});
  if(response.status===401){location.assign('/login');throw Error('session');}if(!response.ok)throw Error('results');
  outboundResults=cleanOutboundResults(await response.json());outboundResultsRead=true;
 }catch{outboundResults=null;outboundResultsRead=true;outboundResultsError=true;}
 finally{outboundResultsBusy=false;renderOutboundResults();}
}

const inboundNames={en:'Receiving method','zh-CN':'收件方案','zh-TW':'收件方案',de:'Empfangsweg',es:'Método de recepción',fr:'Mode de réception',ja:'受信方式',ko:'수신 방식'};
const notificationAddressWords={
 en:['Notification HTTPS origin','The notification endpoint is this origin plus /api/ingress/notify. It must accept the ANAS signed notification protocol; this field does not activate the service.'],
 'zh-CN':['通知服务 HTTPS 地址','通知实际发送到该地址下的 /api/ingress/notify。接收端必须支持 ANAS 签名通知协议；填写地址不会启用服务。'],
 'zh-TW':['通知服務 HTTPS 位址','通知實際傳送至此位址下的 /api/ingress/notify。接收端必須支援 ANAS 簽章通知協定；填寫位址不會啟用服務。'],
 de:['HTTPS-Ursprung für Benachrichtigungen','Der Endpunkt ist dieser Ursprung mit /api/ingress/notify. Der Empfänger muss das signierte ANAS-Protokoll unterstützen; die Eingabe aktiviert den Dienst nicht.'],
 es:['Origen HTTPS de notificación','El destino es este origen más /api/ingress/notify. El receptor debe admitir el protocolo firmado de ANAS; rellenar el campo no activa el servicio.'],
 fr:['Origine HTTPS de notification','La destination est cette origine suivie de /api/ingress/notify. Le destinataire doit prendre en charge le protocole signé ANAS ; cette saisie n’active pas le service.'],
 ja:['通知先 HTTPS オリジン','通知先はこのオリジンの /api/ingress/notify です。受信側は ANAS 署名通知に対応する必要があります。入力だけでは有効になりません。'],
 ko:['알림 HTTPS 출처','알림 주소는 이 출처의 /api/ingress/notify입니다. 수신 측은 ANAS 서명 알림을 지원해야 하며, 입력만으로 서비스가 활성화되지는 않습니다.']
};
const dnsWords={
 en:['Check MX records','Checking DNS…','MX observed','No MX record found','DNS unavailable or result incomplete','MX observation alone does not confirm the selected route or delivery.','Enter a valid domain first.'],
 'zh-CN':['检查 MX 记录','正在查询 DNS…','已观察到 MX','未查到 MX 记录','DNS 不可用或结果不完整','观察到 MX 不代表指向所选方案，也不代表邮件投递成功。','请先填写有效的域名。'],
 'zh-TW':['檢查 MX 記錄','正在查詢 DNS…','已觀察到 MX','未查到 MX 記錄','DNS 無法使用或結果不完整','觀察到 MX 不代表指向所選方案，也不代表郵件投遞成功。','請先填寫有效網域。'],
 de:['MX-Einträge prüfen','DNS wird abgefragt…','MX gefunden','Kein MX-Eintrag gefunden','DNS nicht verfügbar oder Ergebnis unvollständig','Ein MX-Eintrag bestätigt weder Ziel noch Zustellung.','Zuerst eine gültige Domain eingeben.'],
 es:['Comprobar registros MX','Consultando DNS…','MX observado','No se encontró un registro MX','DNS no disponible o resultado incompleto','Observar MX no confirma la ruta ni la entrega.','Introduce primero un dominio válido.'],
 fr:['Vérifier les enregistrements MX','Interrogation DNS…','MX observé','Aucun enregistrement MX trouvé','DNS indisponible ou résultat incomplet','Un MX ne confirme ni la route choisie ni la livraison.','Saisissez d’abord un domaine valide.'],
 ja:['MX レコードを確認','DNS を確認中…','MX を確認','MX レコードが見つかりません','DNS を利用できないか結果が不完全です','MX の確認だけでは経路や配信の成功は確認できません。','先に有効なドメインを入力してください。'],
 ko:['MX 레코드 확인','DNS 조회 중…','MX 확인됨','MX 레코드를 찾지 못했습니다','DNS를 사용할 수 없거나 결과가 불완전합니다','MX 확인만으로 선택한 경로나 배달 성공을 보장할 수 없습니다.','먼저 유효한 도메인을 입력하세요.']
};
const dnsExpectedWords={
 en:['Expected MX host (optional)','Expected MX is present','Expected MX not found','Expected MX could not be checked'],
 'zh-CN':['预期 MX 主机（可选）','已观察到预期 MX','未观察到预期 MX','无法核验预期 MX'],
 'zh-TW':['預期 MX 主機（可選）','已觀察到預期 MX','未觀察到預期 MX','無法驗證預期 MX'],
 de:['Erwarteter MX-Host (optional)','Erwarteter MX vorhanden','Erwarteter MX nicht gefunden','Erwarteter MX nicht prüfbar'],
 es:['Servidor MX esperado (opcional)','MX esperado presente','MX esperado no encontrado','No se pudo comprobar el MX esperado'],
 fr:['Hôte MX attendu (facultatif)','MX attendu présent','MX attendu introuvable','Impossible de vérifier le MX attendu'],
 ja:['確認する MX ホスト（任意）','指定した MX を確認','指定した MX が見つかりません','指定した MX を確認できません'],
 ko:['예상 MX 호스트 (선택)','예상 MX 확인됨','예상 MX를 찾지 못했습니다','예상 MX를 확인할 수 없습니다']
};
const dnsNullWords={
 en:['Domain explicitly does not accept mail (Null MX)','Invalid MX set: Null MX must be the only record and have preference 0'],
 'zh-CN':['域名明确声明不接收邮件（Null MX）','MX 配置无效：Null MX 必须是唯一记录且优先级为 0'],
 'zh-TW':['網域明確宣告不接收郵件（Null MX）','MX 設定無效：Null MX 必須是唯一記錄且優先順序為 0'],
 de:['Domain nimmt ausdrücklich keine E-Mails an (Null MX)','Ungültige MX-Konfiguration: Null MX muss der einzige Eintrag mit Priorität 0 sein'],
 es:['El dominio declara que no acepta correo (Null MX)','Conjunto MX inválido: Null MX debe ser el único registro y tener prioridad 0'],
 fr:['Le domaine déclare ne pas accepter de courrier (Null MX)','Ensemble MX invalide : Null MX doit être le seul enregistrement et avoir la priorité 0'],
 ja:['ドメインはメールを受信しないと明示しています（Null MX）','MX 設定が無効です。Null MX は優先度 0 の唯一のレコードである必要があります'],
 ko:['도메인이 메일을 받지 않는다고 명시합니다 (Null MX)','MX 구성이 잘못되었습니다. Null MX는 우선순위 0인 유일한 레코드여야 합니다']
};
const dnsAddressWords={
 en:['A/AAAA','No A/AAAA records found','A/AAAA lookup unavailable or incomplete'],
 'zh-CN':['A/AAAA','未查到 A/AAAA 记录','A/AAAA 查询不可用或结果不完整'],
 'zh-TW':['A/AAAA','未查到 A/AAAA 記錄','A/AAAA 查詢無法使用或結果不完整'],
 de:['A/AAAA','Keine A/AAAA-Einträge gefunden','A/AAAA-Abfrage nicht verfügbar oder unvollständig'],
 es:['A/AAAA','No se encontraron registros A/AAAA','Consulta A/AAAA no disponible o incompleta'],
 fr:['A/AAAA','Aucun enregistrement A/AAAA trouvé','Recherche A/AAAA indisponible ou incomplète'],
 ja:['A/AAAA','A/AAAA レコードが見つかりません','A/AAAA の照会が利用できないか不完全です'],
 ko:['A/AAAA','A/AAAA 레코드를 찾지 못했습니다','A/AAAA 조회를 사용할 수 없거나 결과가 불완전합니다']
};
const sendingDNSWords={
 en:['Sending domain','DKIM selector (optional)','Check sending DNS','Checking DNS…','Record observed','No matching record','Multiple records','DNS unavailable or incomplete','Enter a valid domain and selector.','Only the exact names are checked. SPF may use a different envelope domain; DMARC can be inherited. Presence does not verify policy, signatures or delivery.'],
 'zh-CN':['发件域名','DKIM 选择器（可选）','检查发件 DNS','正在查询 DNS…','已观察到记录','未找到匹配记录','存在多条记录','DNS 不可用或结果不完整','请输入有效的域名和选择器。','仅检查输入的确切域名。SPF 可能使用其他信封域，DMARC 可能继承上级域；记录存在不代表策略、签名或投递通过。'],
 'zh-TW':['寄件網域','DKIM 選擇器（選填）','檢查寄件 DNS','正在查詢 DNS…','已觀察到記錄','未找到相符記錄','存在多筆記錄','DNS 無法使用或結果不完整','請輸入有效的網域與選擇器。','僅檢查輸入的確切網域。SPF 可能使用其他信封網域，DMARC 可能繼承上層網域；記錄存在不代表策略、簽章或投遞通過。'],
 de:['Absenderdomain','DKIM-Selektor (optional)','Versand-DNS prüfen','DNS wird abgefragt…','Eintrag beobachtet','Kein passender Eintrag','Mehrere Einträge','DNS nicht verfügbar oder unvollständig','Gültige Domain und Selektor eingeben.','Nur die angegebenen Namen werden geprüft. SPF kann eine andere Envelope-Domain verwenden; DMARC kann vererbt werden. Einträge bestätigen weder Richtlinie, Signatur noch Zustellung.'],
 es:['Dominio de envío','Selector DKIM (opcional)','Comprobar DNS de envío','Consultando DNS…','Registro observado','Sin registro coincidente','Varios registros','DNS no disponible o incompleto','Introduce un dominio y selector válidos.','Solo se consultan los nombres indicados. SPF puede usar otro dominio de sobre y DMARC puede heredarse. Los registros no verifican la política, la firma ni la entrega.'],
 fr:['Domaine d’envoi','Sélecteur DKIM (facultatif)','Vérifier le DNS d’envoi','Interrogation DNS…','Enregistrement observé','Aucun enregistrement correspondant','Plusieurs enregistrements','DNS indisponible ou incomplet','Saisissez un domaine et un sélecteur valides.','Seuls les noms indiqués sont vérifiés. SPF peut utiliser un autre domaine d’enveloppe et DMARC peut être hérité. La présence ne vérifie ni la politique, ni la signature, ni la livraison.'],
 ja:['送信ドメイン','DKIM セレクター（任意）','送信 DNS を確認','DNS を確認中…','レコードを確認','該当レコードなし','複数のレコード','DNS が利用できないか不完全です','有効なドメインとセレクターを入力してください。','入力された名前のみを確認します。SPF は別のエンベロープドメインを使い、DMARC は上位から継承される場合があります。存在だけではポリシー、署名、配信を確認できません。'],
 ko:['발신 도메인','DKIM 선택자 (선택)','발신 DNS 확인','DNS 조회 중…','레코드 확인됨','일치하는 레코드 없음','여러 레코드','DNS를 사용할 수 없거나 불완전합니다','유효한 도메인과 선택자를 입력하세요.','입력한 이름만 확인합니다. SPF는 다른 엔벌로프 도메인을 쓸 수 있고 DMARC는 상위 도메인에서 상속될 수 있습니다. 레코드 존재는 정책, 서명 또는 배달 확인이 아닙니다.']
};
let sendingDNSResult=null,sendingDNSBusy=false,sendingDNSGeneration=0;
function renderSendingDNS(){const w=sendingDNSWords[language]||sendingDNSWords.en;$('sending-domain-label').textContent=w[0];$('sending-selector-label').textContent=w[1];$('sending-dns-check').textContent=w[2];$('sending-dns-check').disabled=sendingDNSBusy||busy;$('sending-dns-note').textContent=w[9];let result='';
 if(sendingDNSBusy)result=w[3];else if(sendingDNSResult){if(sendingDNSResult.invalid)result=w[8];else{for(const key of ['spf','dmarc','dkim']){const status=sendingDNSResult[key];if(key==='dkim'&&status==='not-configured')continue;const index={observed:4,'not-found':5,multiple:6,unknown:7}[status]??7;result+=(result?' · ':'')+key.toUpperCase()+': '+w[index];}if(sendingDNSResult.checked_at)result+=' · '+new Date(sendingDNSResult.checked_at).toLocaleString(language);}}
 $('sending-dns-result').textContent=result;}
let dnsResult=null,dnsBusy=false,dnsGeneration=0;
function renderDNS(){const w=dnsWords[language]||dnsWords.en,x=dnsExpectedWords[language]||dnsExpectedWords.en;$('dns-expected-label').textContent=x[0];$('dns-check').textContent=w[0];$('dns-check').disabled=dnsBusy||busy;let result='';
 if(dnsBusy)result=w[1];else if(dnsResult){const index={observed:2,'not-found':3,unknown:4,invalid:6}[dnsResult.status]??4;const nullWords=dnsNullWords[language]||dnsNullWords.en;result=dnsResult.status==='null-mx'?nullWords[0]:dnsResult.status==='invalid-mx'?nullWords[1]:w[index];
  if(['observed','null-mx','invalid-mx'].includes(dnsResult.status)){const a=dnsAddressWords[language]||dnsAddressWords.en;result+=': '+dnsResult.records.map(v=>{let value=`${v.preference} ${v.host}`;for(const [key,label] of [['a','A'],['aaaa','AAAA']]){const status=v[key+'_status'];if(status==='observed')value+=` (${label}: ${(v[key]||[]).join(', ')})`;else if(status==='not-found')value+=` (${label}: ${a[1]})`;else if(status)value+=` (${label}: ${a[2]})`;}return value;}).join(', ');}
  if(dnsResult.expected_mx){const index={observed:1,'not-observed':2,unknown:3}[dnsResult.expected_status]??3;result+=' · '+x[index]+': '+dnsResult.expected_mx;}
  if(dnsResult.checked_at)result+=' · '+new Date(dnsResult.checked_at).toLocaleString(language);
  if(dnsResult.status!=='invalid')result+=' · '+w[5];}
 $('dns-result').textContent=result;}
const vpsProbeWords={
 en:['VPS SMTP hostname','Check TCP 25 and SMTP greeting','Checking…','Enter a valid public hostname.','Unknown or unavailable','No address found','SMTP greeting observed','Connection refused','Unexpected greeting','Non-public address; not probed','This check runs from the mail server network and sends no email. It does not prove Cloudflare or all senders can connect, verify TLS, or confirm delivery.'],
 'zh-CN':['VPS SMTP 主机名','检查 25 端口和 SMTP 问候','正在检查…','请填写有效的公网主机名。','未知或暂不可用','未查到地址','已观察到 SMTP 问候','连接被拒绝','问候不符合预期','非公网地址，未连接','检查从邮件服务器所在网络发起，不发送邮件。结果不能证明 Cloudflare 或所有发件方均可连接，也不验证 TLS 或实际投递。'],
 'zh-TW':['VPS SMTP 主機名稱','檢查 25 埠與 SMTP 問候','正在檢查…','請填寫有效的公網主機名稱。','未知或暫時無法使用','未查到位址','已觀察到 SMTP 問候','連線被拒絕','問候不符合預期','非公網位址，未連線','檢查由郵件伺服器所在網路發起，不傳送郵件。結果不能證明 Cloudflare 或所有寄件方均可連線，也不驗證 TLS 或實際投遞。'],
 de:['VPS-SMTP-Hostname','Port 25 und SMTP-Begrüßung prüfen','Prüfung läuft…','Gültigen öffentlichen Hostnamen eingeben.','Unbekannt oder nicht verfügbar','Keine Adresse gefunden','SMTP-Begrüßung beobachtet','Verbindung abgelehnt','Unerwartete Begrüßung','Keine öffentliche Adresse; nicht geprüft','Die Prüfung erfolgt aus dem Netzwerk des Mailservers und versendet keine E-Mail. Sie bestätigt weder die Erreichbarkeit für Cloudflare oder alle Absender noch TLS oder die Zustellung.'],
 es:['Nombre SMTP del VPS','Comprobar puerto 25 y saludo SMTP','Comprobando…','Introduce un nombre público válido.','Desconocido o no disponible','No se encontró ninguna dirección','Saludo SMTP observado','Conexión rechazada','Saludo inesperado','Dirección no pública; no comprobada','La comprobación se realiza desde la red del servidor de correo y no envía mensajes. No confirma la conexión desde Cloudflare o todos los remitentes, TLS ni la entrega.'],
 fr:['Nom SMTP du VPS','Vérifier le port 25 et le message SMTP','Vérification…','Saisissez un nom public valide.','Inconnu ou indisponible','Aucune adresse trouvée','Message SMTP observé','Connexion refusée','Message inattendu','Adresse non publique ; non vérifiée','La vérification part du réseau du serveur mail et n’envoie aucun message. Elle ne confirme ni la connexion depuis Cloudflare ou tous les expéditeurs, ni TLS ou la livraison.'],
 ja:['VPS の SMTP ホスト名','ポート 25 と SMTP 応答を確認','確認中…','有効な公開ホスト名を入力してください。','不明または利用不可','アドレスが見つかりません','SMTP 応答を確認','接続が拒否されました','予期しない応答','非公開アドレスのため未接続','メールサーバーのネットワークから確認し、メールは送信しません。Cloudflare やすべての送信元からの接続、TLS、実際の配信は確認できません。'],
 ko:['VPS SMTP 호스트 이름','포트 25 및 SMTP 응답 확인','확인 중…','유효한 공용 호스트 이름을 입력하세요.','알 수 없거나 사용 불가','주소를 찾지 못했습니다','SMTP 응답 확인됨','연결이 거부됨','예상하지 못한 응답','공용 주소가 아니므로 확인하지 않음','메일 서버 네트워크에서 확인하며 메일을 보내지 않습니다. Cloudflare나 모든 발신자의 연결, TLS 또는 실제 배달은 확인하지 않습니다.']
};
const smtpProbeGuide={
 en:['Inbound SMTP hostname','Check TCP 25 and TLS','This check runs from the mail server network and sends no email. A verified certificate only confirms this connection; it does not prove public reachability or delivery.','TLS certificate verified','STARTTLS not advertised','TLS certificate invalid','TLS unknown'],
 'zh-CN':['收件 SMTP 主机名','检查 25 端口和 TLS','检查从邮件服务器所在网络发起，不发送邮件。证书验证仅适用于本次连接，不能证明公网可达或实际投递。','TLS 证书验证通过','未提供 STARTTLS','TLS 证书无效','TLS 未知'],
 'zh-TW':['收件 SMTP 主機名稱','檢查 25 埠與 TLS','檢查由郵件伺服器所在網路發起，不傳送郵件。憑證驗證僅適用於本次連線，不能證明公網可達或實際投遞。','TLS 憑證驗證通過','未提供 STARTTLS','TLS 憑證無效','TLS 未知'],
 de:['SMTP-Hostname für Empfang','Port 25 und TLS prüfen','Die Prüfung erfolgt im Netzwerk des Mailservers und versendet keine E-Mail. Die Zertifikatsprüfung gilt nur für diese Verbindung und beweist weder öffentliche Erreichbarkeit noch Zustellung.','TLS-Zertifikat geprüft','STARTTLS nicht angeboten','TLS-Zertifikat ungültig','TLS unbekannt'],
 es:['Servidor SMTP de entrada','Comprobar puerto 25 y TLS','La comprobación se hace desde la red del servidor y no envía mensajes. El certificado solo se verifica para esta conexión; no confirma acceso público ni entrega.','Certificado TLS verificado','STARTTLS no anunciado','Certificado TLS inválido','TLS desconocido'],
 fr:['Serveur SMTP de réception','Vérifier le port 25 et TLS','La vérification part du réseau du serveur et n’envoie aucun message. Le certificat est vérifié pour cette connexion uniquement ; cela ne confirme ni l’accès public ni la livraison.','Certificat TLS vérifié','STARTTLS non annoncé','Certificat TLS invalide','TLS inconnu'],
 ja:['受信 SMTP ホスト名','ポート 25 と TLS を確認','メールサーバーのネットワークから確認し、メールは送信しません。証明書の確認はこの接続のみで、公開到達性や配信を保証しません。','TLS 証明書を確認','STARTTLS の通知なし','TLS 証明書が無効','TLS は不明'],
 ko:['수신 SMTP 호스트 이름','포트 25 및 TLS 확인','메일 서버 네트워크에서 확인하며 메일을 보내지 않습니다. 인증서 확인은 이 연결에만 적용되며 외부 접근이나 배달을 보장하지 않습니다.','TLS 인증서 확인됨','STARTTLS 미제공','TLS 인증서가 유효하지 않음','TLS 알 수 없음']
};
const smtpProbeReasonWords={
 "en": [
  "Timed out",
  "Canceled",
  "Network unreachable",
  "Host unreachable",
  "Connection failed",
  "DNS lookup failed",
  "DNS result incomplete",
  "SMTP response incomplete",
  "TLS handshake incomplete"
 ],
 "zh-CN": [
  "检查超时",
  "检查已取消",
  "网络不可达",
  "主机不可达",
  "连接失败",
  "DNS 查询失败",
  "DNS 结果不完整",
  "SMTP 响应未完成",
  "TLS 握手未完成"
 ],
 "zh-TW": [
  "檢查逾時",
  "檢查已取消",
  "網路無法連線",
  "主機無法連線",
  "連線失敗",
  "DNS 查詢失敗",
  "DNS 結果不完整",
  "SMTP 回應未完成",
  "TLS 交握未完成"
 ],
 "de": [
  "Zeitüberschreitung",
  "Abgebrochen",
  "Netzwerk nicht erreichbar",
  "Host nicht erreichbar",
  "Verbindung fehlgeschlagen",
  "DNS-Abfrage fehlgeschlagen",
  "DNS-Ergebnis unvollständig",
  "SMTP-Antwort unvollständig",
  "TLS-Handshake unvollständig"
 ],
 "es": [
  "Tiempo de espera agotado",
  "Cancelado",
  "Red inaccesible",
  "Servidor inaccesible",
  "Error de conexión",
  "Error de consulta DNS",
  "Resultado DNS incompleto",
  "Respuesta SMTP incompleta",
  "Negociación TLS incompleta"
 ],
 "fr": [
  "Délai dépassé",
  "Annulé",
  "Réseau inaccessible",
  "Hôte inaccessible",
  "Échec de connexion",
  "Échec de résolution DNS",
  "Résultat DNS incomplet",
  "Réponse SMTP incomplète",
  "Négociation TLS incomplète"
 ],
 "ja": [
  "タイムアウト",
  "キャンセル済み",
  "ネットワークに到達できません",
  "ホストに到達できません",
  "接続失敗",
  "DNS 検索失敗",
  "DNS 結果が不完全",
  "SMTP 応答が未完了",
  "TLS ハンドシェイクが未完了"
 ],
 "ko": [
  "시간 초과",
  "취소됨",
  "네트워크에 연결할 수 없음",
  "호스트에 연결할 수 없음",
  "연결 실패",
  "DNS 조회 실패",
  "DNS 결과 불완전",
  "SMTP 응답 미완료",
  "TLS 핸드셰이크 미완료"
 ]
};
const smtpProbeReasonCodes=['timeout','canceled','network-unreachable','host-unreachable','connect-failed','dns-error','dns-incomplete','smtp-response-incomplete','tls-handshake-incomplete'];
function smtpProbeReasonLabel(reason){const index=smtpProbeReasonCodes.indexOf(reason);return index<0?'':' / '+(smtpProbeReasonWords[language]||smtpProbeReasonWords.en)[index];}
function smtpProbeClientReason(error){return error?.name==='TimeoutError'?'timeout':error?.name==='AbortError'?'canceled':'';}
let vpsProbeResult=null,vpsProbeBusy=false,vpsProbeGeneration=0;
const outboundProbeWords={
 en:['Check SMTP connection and TLS','Checks the entered server from the mail service network. No password or mail is sent; this does not verify authentication, saved configuration or delivery.'],
 'zh-CN':['检查 SMTP 连接和 TLS','从邮件服务所在网络检查当前填写的服务器，不发送密码或邮件；不能证明认证、已保存配置或实际投递。'],
 'zh-TW':['檢查 SMTP 連線和 TLS','從郵件服務所在網路檢查目前填寫的伺服器，不傳送密碼或郵件；不能證明驗證、已儲存設定或實際投遞。'],
 de:['SMTP-Verbindung und TLS prüfen','Prüft den eingegebenen Server aus dem Mailnetz ohne Passwort oder E-Mail; Authentifizierung, gespeicherte Konfiguration und Zustellung bleiben ungeprüft.'],
 es:['Comprobar conexión SMTP y TLS','Comprueba el servidor introducido desde la red de correo sin enviar contraseña ni mensajes; no verifica autenticación, configuración guardada ni entrega.'],
 fr:['Vérifier la connexion SMTP et TLS','Vérifie le serveur saisi depuis le réseau de messagerie sans envoyer de mot de passe ni de message ; cela ne vérifie ni l’authentification, ni la configuration enregistrée, ni la livraison.'],
 ja:['SMTP 接続と TLS を確認','メールサービスのネットワークから入力したサーバーを確認します。パスワードやメールは送らず、認証、保存済み設定、配信は確認しません。'],
 ko:['SMTP 연결 및 TLS 확인','메일 서비스 네트워크에서 입력한 서버를 확인합니다. 비밀번호나 메일을 보내지 않으며 인증, 저장된 설정 및 배달은 확인하지 않습니다.']
};
let outboundProbeResult=null,outboundProbeBusy=false,outboundProbeGeneration=0;
function clearOutboundProbe(){outboundProbeGeneration++;outboundProbeBusy=false;outboundProbeResult=null;}
function renderOutboundProbe(){const labels=outboundProbeWords[language]||outboundProbeWords.en,w=vpsProbeWords[language]||vpsProbeWords.en,p=smtpProbeGuide[language]||smtpProbeGuide.en;
 $('outbound-probe').hidden=!['smtp','resend'].includes($('provider').value);$('outbound-probe-check').textContent=labels[0];$('outbound-probe-check').disabled=busy||outboundProbeBusy;$('outbound-probe-note').textContent=labels[1];let output='';
 if(outboundProbeBusy)output=w[2];else if(outboundProbeResult){if(outboundProbeResult.invalid)output=w[3];else if(outboundProbeResult.error)output=w[4]+smtpProbeReasonLabel(outboundProbeResult.reason);else{const statuses={'smtp-greeting':6,refused:7,'unexpected-banner':8,'non-public':9,unknown:4},tls={verified:3,'not-advertised':4,'invalid-certificate':5,unknown:6};output=['ipv4','ipv6'].map(family=>{const v=outboundProbeResult[family];return `${family==='ipv4'?'IPv4':'IPv6'}: `+(v?.status==='not-found'?w[5]:v?.status!=='observed'?w[4]+smtpProbeReasonLabel(v?.reason):(v.addresses||[]).map(a=>`${a.address}: ${w[statuses[a.status]??4]}${a.tls?' / '+p[tls[a.tls]??6]:''}${smtpProbeReasonLabel(a.reason)}`).join(', '));}).join(' · ');if(outboundProbeResult.checked_at)output+=' · '+new Date(outboundProbeResult.checked_at).toLocaleString(language);}}
 $('outbound-probe-result').textContent=output;
}
function renderVPSProbe(){const w=vpsProbeWords[language]||vpsProbeWords.en,p=smtpProbeGuide[language]||smtpProbeGuide.en,visible=['cloud-relay','vps-direct','direct'].includes($('inbound').value);$('vps-probe').hidden=!visible;$('vps-probe-label').textContent=p[0];$('vps-probe-check').textContent=p[1];$('vps-probe-check').disabled=vpsProbeBusy||busy;$('vps-probe-note').textContent=p[2];let output='';
 if(vpsProbeBusy)output=w[2];else if(vpsProbeResult){if(vpsProbeResult.invalid)output=w[3];else if(vpsProbeResult.error)output=w[4]+smtpProbeReasonLabel(vpsProbeResult.reason);else {const statuses={'smtp-greeting':6,refused:7,'unexpected-banner':8,'non-public':9,unknown:4},tls={verified:3,'not-advertised':4,'invalid-certificate':5,unknown:6};output=['ipv4','ipv6'].map(family=>{const v=vpsProbeResult[family];return `${family==='ipv4'?'IPv4':'IPv6'}: `+(v?.status==='not-found'?w[5]:v?.status!=='observed'?w[4]+smtpProbeReasonLabel(v?.reason):(v.addresses||[]).map(a=>`${a.address}: ${w[statuses[a.status]??4]}${a.status==='smtp-greeting'?' / '+p[tls[a.tls]??6]:''}${smtpProbeReasonLabel(a.reason)}`).join(', '));}).join(' · ');if(vpsProbeResult.checked_at)output+=' · '+new Date(vpsProbeResult.checked_at).toLocaleString(language);}}
 $('vps-probe-result').textContent=output;}
// A saved selection is only a draft; installation and each live checkpoint
// must still be implemented and verified independently.
const vpsDirect={
 en:['VPS direct reception (no Cloudflare)','Prepare a VPS with a public IP, inbound TCP 25, persistent disk, TLS and backup. Set your domain MX to the VPS only after the relay is installed and verified. The VPS stores mail while NAS is offline; NAS retrieves it over authenticated HTTPS. Check provider port restrictions, DNS, disk capacity, recipient authorization, retrieval and local delivery. VPS costs and offline capacity depend on your provider. This draft does not install or enable the service.'],
 'zh-CN':['VPS 直接收件（无需 Cloudflare）','准备有公网 IP、入站 TCP 25、持久磁盘、TLS 和备份的 VPS。中转安装并核验后，再将域名 MX 指向 VPS。NAS 离线时邮件暂存在 VPS，NAS 通过受认证 HTTPS 拉取。依次检查服务商端口限制、DNS、磁盘容量、收件地址授权、取信及本地投递。VPS 费用和离线容量取决于服务商。保存草稿不会安装或启用服务。'],
 'zh-TW':['VPS 直接收信（不需 Cloudflare）','準備有公網 IP、入站 TCP 25、持久磁碟、TLS 和備份的 VPS。中轉安裝並驗證後，再將網域 MX 指向 VPS。NAS 離線時郵件暫存在 VPS，NAS 透過認證 HTTPS 取信。依次檢查服務商連接埠限制、DNS、磁碟容量、收件地址授權、取信和本機投遞。費用與離線容量取決於服務商；儲存草稿不會安裝或啟用服務。'],
 de:['Direkter VPS-Empfang (ohne Cloudflare)','VPS mit öffentlicher IP, eingehendem TCP-Port 25, dauerhaftem Speicher, TLS und Sicherung vorbereiten. MX erst nach Installation und Prüfung auf den VPS setzen. Der VPS speichert Mail bei offline NAS; das NAS ruft sie authentifiziert über HTTPS ab. Port, DNS, Speicher, Empfängerberechtigung und Zustellung prüfen. Kosten und Kapazität hängen vom Anbieter ab. Der Entwurf installiert nichts.'],
 es:['Recepción directa por VPS (sin Cloudflare)','Prepara un VPS con IP pública, TCP 25 entrante, disco persistente, TLS y copias. Apunta el MX al VPS solo después de instalar y verificar el intermediario. El VPS guarda mensajes mientras el NAS está desconectado; el NAS los recupera por HTTPS autenticado. Comprueba puerto, DNS, capacidad, destinatarios y entrega. El coste depende del proveedor. Guardar no instala el servicio.'],
 fr:['Réception directe sur VPS (sans Cloudflare)','Préparez un VPS avec IP publique, TCP 25 entrant, disque persistant, TLS et sauvegarde. Orientez le MX vers le VPS seulement après installation et vérification du relais. Le VPS conserve les messages pendant les coupures du NAS, qui les récupère par HTTPS authentifié. Vérifiez port, DNS, capacité, destinataires et livraison. Les coûts dépendent du fournisseur. Le brouillon n’installe rien.'],
 ja:['VPS 直接受信（Cloudflare 不要）','公開 IP、受信 TCP 25、永続ディスク、TLS とバックアップを備えた VPS を準備します。中継を設置・確認してから MX を VPS に向けます。NAS オフライン中は VPS に保存し、認証付き HTTPS で取得します。ポート、DNS、容量、宛先、取得と配信を確認してください。費用は事業者によります。下書き保存では設置されません。'],
 ko:['VPS 직접 수신 (Cloudflare 불필요)','공인 IP, 수신 TCP 25, 영구 디스크, TLS와 백업이 있는 VPS를 준비하세요. 중계 설치와 검증 후 MX를 VPS로 지정합니다. NAS가 오프라인이면 VPS가 보관하고 NAS는 인증된 HTTPS로 가져옵니다. 포트, DNS, 용량, 수신자 권한과 전달을 확인하세요. 비용은 공급자에 따라 다릅니다. 초안 저장은 설치가 아닙니다.']
};
const notApplicable={en:'Not applicable','zh-CN':'不适用','zh-TW':'不適用',de:'Nicht zutreffend',es:'No aplicable',fr:'Sans objet',ja:'対象外',ko:'해당 없음'};
function link(parent,label,href){const a=create('a',label);a.href=href;a.target='_blank';a.rel='noopener noreferrer';parent.append(a,create('span',' · '));}
const runtimeWords={
 en:['Receiving status','Read actual storage and local tasks. These observations do not confirm public mail delivery.','Refresh status','No receiving source is bound.','Status unavailable. Retry.','Last successful retrieval','Local pending / errors','Cloud used / capacity (bytes)','Route revision / error','Notifications','Provider account quota','Active','Draining','Observed','Unavailable','Configuration changed','Authentication failed','Source identity changed','Configured; receipt checked separately','Not configured','Configuration error','Unknown','Loading…','Expired notifications'],
 'zh-CN':['收件运行状态','读取实际云空间和本地待办。这些观测不代表公网收发已通过。','刷新状态','尚未绑定收件源。','状态读取失败，请重试。','最近成功取信','本地待办 / 错误','云已用 / 容量（字节）','路由版本 / 错误','通知','服务商账号额度','使用中','排空旧邮件','已观测','不可用','配置已改变','认证失败','来源身份已改变','已配置，接收结果另验','未配置','配置错误','未知','读取中…','已过期通知'],
 'zh-TW':['收件執行狀態','讀取實際雲端空間與本地待辦。觀測不代表公網收發已通過。','重新整理狀態','尚未繫結收件來源。','讀取失敗，請重試。','最近成功取信','本地待辦 / 錯誤','雲端已用 / 容量（位元組）','路由版本 / 錯誤','通知','服務商帳號額度','使用中','排空舊郵件','已觀測','無法使用','設定已變更','驗證失敗','來源身分已變更','已設定，接收結果另驗','未設定','設定錯誤','未知','讀取中…','已過期通知'],
 de:['Empfangsstatus','Tatsächlicher Speicher und lokale Aufgaben bestätigen noch keine öffentliche Zustellung.','Status aktualisieren','Keine Empfangsquelle eingebunden.','Status nicht verfügbar.','Letzter erfolgreicher Abruf','Offen / Fehler','Cloud belegt / Kapazität (Bytes)','Routenversion / Fehler','Benachrichtigungen','Anbieterkontingent','Aktiv','Alte Post abholen','Beobachtet','Nicht verfügbar','Konfiguration geändert','Anmeldung fehlgeschlagen','Quellidentität geändert','Konfiguriert; Empfang separat prüfen','Nicht konfiguriert','Konfigurationsfehler','Unbekannt','Laden…','Abgelaufene Hinweise'],
 es:['Estado de recepción','El almacenamiento y las tareas observados no confirman la entrega pública.','Actualizar estado','No hay origen vinculado.','Estado no disponible.','Última descarga correcta','Pendientes / errores','Nube usada / capacidad (bytes)','Versión de rutas / error','Notificaciones','Cuota del proveedor','Activo','Vaciando correo antiguo','Observado','No disponible','Configuración modificada','Autenticación fallida','Identidad del origen modificada','Configurado; recepción por verificar','Sin configurar','Error de configuración','Desconocido','Cargando…','Notificaciones caducadas'],
 fr:['État de réception','Le stockage et les tâches observés ne confirment pas la livraison publique.','Actualiser','Aucune source liée.','État indisponible.','Dernière relève réussie','En attente / erreurs','Cloud utilisé / capacité (octets)','Version des routes / erreur','Notifications','Quota du fournisseur','Actif','Relève des anciens messages','Observé','Indisponible','Configuration modifiée','Échec de connexion','Identité de source modifiée','Configuré ; réception à vérifier','Non configuré','Erreur de configuration','Inconnu','Chargement…','Notifications expirées'],
 ja:['受信稼働状況','実際の保存容量とローカル処理を表示します。公開メール配信の確認とは別です。','状態を更新','受信元は未設定です。','状態を取得できません。','最終取得成功','未処理 / エラー','クラウド使用量 / 容量（バイト）','ルート版 / エラー','通知','サービスアカウント割当','使用中','旧メールを取得中','観測済み','利用不可','設定変更あり','認証失敗','送信元識別情報の変更','設定済み・受信結果は別途確認','未設定','設定エラー','不明','読み込み中…','期限切れ通知'],
 ko:['수신 실행 상태','실제 저장 공간과 로컬 작업을 표시합니다. 공개 메일 배달 확인과는 별개입니다.','상태 새로고침','연결된 수신 원본이 없습니다.','상태를 읽을 수 없습니다.','최근 가져오기 성공','대기 / 오류','클라우드 사용 / 용량(바이트)','경로 버전 / 오류','알림','서비스 계정 할당량','사용 중','이전 메일 비우기','관측됨','사용 불가','설정 변경됨','인증 실패','원본 식별 정보 변경','설정됨・수신 결과 별도 확인','설정 안 됨','설정 오류','알 수 없음','읽는 중…','만료된 알림']
};
let runtimeSources=[],runtimeBusy=false,runtimeError=false;
let workerAvailable=false,workerBusy=false,workerResult='',workerUnknownOperation='',relayAvailable=false,relayBusy=false,relayResult='',relayUnknownOperation='',vpsAvailable=false,vpsBusy=false,vpsResult='',vpsUnknownOperation='',savedDraft='';
let outboundAvailable=false,outboundDone=false,outboundBlocked=false,outboundApplyResult=0;
const outboundApplyWords={
 en:['Save sending configuration','Save the draft first. This only saves the default route; existing domain overrides stay unchanged. Deployment, queued mail and actual delivery still need separate checks. The password is cleared after submission.','Operation ID','SMTP password or API key','Save sending configuration','Saving…','Configuration saved; deployment and actual delivery remain unverified.','Conflict: check the draft and existing configuration.','Outcome unknown. Do not retry blindly; check the configuration before reloading.','Save the current draft first.'],
 'zh-CN':['保存发信配置','请先保存草稿。此操作只保存默认发信路径，保留已有域覆盖；部署、待发邮件和实际送达仍需单独检查。提交后清除密码。','操作 ID','SMTP 密码或 API Key','保存发信配置','正在保存…','配置已保存；部署和实际送达仍未验证。','发生冲突，请检查草稿和现有配置。','结果未知，请勿盲目重试；核对配置后再重新载入。','请先保存当前草稿。'],
 'zh-TW':['儲存寄信設定','請先儲存草稿。此操作只儲存預設寄信路徑，保留既有網域覆寫；部署、待寄郵件及實際送達仍須另行檢查。送出後清除密碼。','操作 ID','SMTP 密碼或 API Key','儲存寄信設定','儲存中…','設定已儲存；部署及實際送達尚未驗證。','發生衝突，請檢查草稿與現有設定。','結果未知，請勿盲目重試；核對設定後再重新載入。','請先儲存目前草稿。'],
 de:['Versandkonfiguration speichern','Zuerst den Entwurf speichern. Nur die Standardroute wird gespeichert; Domain-Ausnahmen bleiben bestehen. Bereitstellung, Warteschlange und Zustellung separat prüfen. Das Passwort wird nach dem Senden gelöscht.','Vorgangs-ID','SMTP-Passwort oder API-Schlüssel','Versandkonfiguration speichern','Wird gespeichert…','Gespeichert; Bereitstellung und Zustellung sind noch nicht geprüft.','Konflikt: Entwurf und Konfiguration prüfen.','Ergebnis unbekannt. Nicht blind wiederholen; Konfiguration vor dem Neuladen prüfen.','Zuerst den Entwurf speichern.'],
 es:['Guardar configuración de envío','Guarda primero el borrador. Solo se guarda la ruta predeterminada; se conservan las excepciones por dominio. Verifica despliegue, cola y entrega por separado. La contraseña se borra al enviar.','ID de operación','Contraseña SMTP o clave API','Guardar configuración de envío','Guardando…','Configuración guardada; despliegue y entrega sin verificar.','Conflicto: revisa el borrador y la configuración.','Resultado desconocido. No repitas a ciegas; comprueba la configuración antes de recargar.','Guarda primero el borrador.'],
 fr:['Enregistrer la configuration d’envoi','Enregistrez d’abord le brouillon. Seule la route par défaut est enregistrée ; les exceptions par domaine restent inchangées. Vérifiez séparément le déploiement, la file et la livraison. Le mot de passe est effacé après l’envoi.','Identifiant','Mot de passe SMTP ou clé API','Enregistrer la configuration','Enregistrement…','Configuration enregistrée ; déploiement et livraison non vérifiés.','Conflit : vérifiez le brouillon et la configuration.','Résultat inconnu. Ne réessayez pas aveuglément ; vérifiez avant de recharger.','Enregistrez d’abord le brouillon.'],
 ja:['送信設定を保存','先に下書きを保存してください。既定の送信経路だけを保存し、ドメイン別設定は維持します。デプロイ、送信待ち、実際の配信は別途確認が必要です。パスワードは送信後に消去されます。','操作 ID','SMTP パスワードまたは API キー','送信設定を保存','保存中…','設定を保存しました。デプロイと配信は未確認です。','競合。下書きと現在の設定を確認してください。','結果不明。むやみに再試行せず、設定を確認してから再読込してください。','先に下書きを保存してください。'],
 ko:['발송 설정 저장','먼저 초안을 저장하세요. 기본 발송 경로만 저장하며 도메인별 설정은 유지합니다. 배포, 대기 메일, 실제 전달은 별도 확인이 필요합니다. 비밀번호는 제출 후 지워집니다.','작업 ID','SMTP 비밀번호 또는 API 키','발송 설정 저장','저장 중…','설정이 저장되었습니다. 배포와 실제 전달은 확인되지 않았습니다.','충돌: 초안과 현재 설정을 확인하세요.','결과 미확인. 무작정 재시도하지 말고 설정을 확인한 후 새로고침하세요.','먼저 현재 초안을 저장하세요.']
};
const outboundPermissionWords={en:'The host rejected the service credential or sending grant. Ask the host administrator to check mail.outbound.configure and verify the configuration before retrying.', 'zh-CN':'宿主拒绝了服务凭据或发信配置授权，请联系宿主管理员检查 mail.outbound.configure，并核对配置后再重试。','zh-TW':'宿主拒絕了服務憑據或寄信授權，請聯絡管理員檢查 mail.outbound.configure 並核對設定。',de:'Der Host hat die Versandkonfiguration nicht freigegeben. Bitten Sie die Hostverwaltung um mail.outbound.configure.',es:'El servidor no ha autorizado la configuración de envío. Solicita mail.outbound.configure al administrador.',fr:'L’hôte n’a pas autorisé la configuration d’envoi. Demandez mail.outbound.configure à son administrateur.',ja:'ホストで送信設定が許可されていません。管理者に mail.outbound.configure の付与を依頼してください。',ko:'호스트에서 발송 설정을 허용하지 않았습니다. 관리자에게 mail.outbound.configure 권한을 요청하세요.'};
function renderOutboundApply(){const w=outboundApplyWords[language]||outboundApplyWords.en,active=outboundAvailable&&!!$('provider').value;
 $('outbound-apply-box').hidden=!active;for(const [id,i]of Object.entries({'outbound-apply-title':0,'outbound-apply-note':1,'outbound-password-label':3,'outbound-apply':4}))$(id).textContent=w[i];
 $('outbound-password-field').hidden=$('provider').value==='direct';const ready=active&&!busy&&!workerBusy&&!relayBusy&&!vpsBusy&&!outboundDone&&!outboundBlocked&&savedDraft===JSON.stringify(collect())&&/^cfg-[0-9a-f]{32}$/.test($('outbound-operation').value);
 $('outbound-apply').disabled=!ready;$('outbound-apply-result').textContent=outboundApplyResult===10?(outboundPermissionWords[language]||outboundPermissionWords.en):outboundApplyResult?w[outboundApplyResult]:active&&!ready&&!outboundDone&&!outboundBlocked?w[9]:'';}
const workerWords={
 en:['Worker installation','Save this draft first. Use separate deployment and routing tokens; tokens are cleared after each request. Keep the operation ID and settings for recovery. Preparing or saving configuration does not enable mail.','Operation ID','Source capacity (bytes)','Old source IDs to drain (comma separated)','Deployment token (prepare only)','Routing token','Prepare Worker','Save source configuration','Preparing or saving…','Prepared; verify the source, then save its configuration.','Configuration saved; deployment and real mail checks remain.','Conflict: check the operation, draft and source state.','Outcome unknown: retain the operation ID and inspect before retrying.','Save the current draft and explicit limits first.'],
 'zh-CN':['安装 Worker','请先保存草稿。使用独立的部署和路由 Token；每次请求后清除。请保留操作 ID 和设置以便恢复。准备或保存配置不代表邮件已启用。','操作 ID','此来源容量（字节）','要排空的旧来源 ID（逗号分隔）','部署 Token（仅准备时）','路由 Token','准备 Worker','保存来源配置','正在准备或保存…','准备完成；核验来源后保存配置。','配置已保存；仍需部署和真实收发检查。','发生冲突：请检查操作、草稿和来源状态。','结果未知：保留操作 ID，检查状态后再重试。','请先保存当前草稿并明确限额。'],
 'zh-TW':['安裝 Worker','請先儲存草稿。使用獨立部署及路由 Token；每次請求後清除。請保留操作 ID 與設定以便復原。準備或儲存設定不代表郵件已啟用。','操作 ID','此來源容量（位元組）','排空的舊來源 ID（逗號分隔）','部署 Token（僅準備時）','路由 Token','準備 Worker','儲存來源設定','正在準備或儲存…','準備完成；驗證來源後儲存設定。','設定已儲存；仍需部署及實際收發檢查。','發生衝突，請檢查操作、草稿及來源狀態。','結果未知；保留操作 ID，檢查狀態後再試。','請先儲存草稿並明確設定限額。'],
 de:['Worker installieren','Entwurf zuerst speichern. Getrennte Bereitstellungs- und Routing-Token verwenden; Token werden nach jeder Anfrage gelöscht. Vorgangs-ID für die Wiederherstellung aufbewahren.','Vorgangs-ID','Quellkapazität (Bytes)','Alte Quellen-IDs (Komma)','Bereitstellungs-Token','Routing-Token','Worker vorbereiten','Quellkonfiguration speichern','Wird bearbeitet…','Vorbereitet; Konfiguration prüfen und speichern.','Gespeichert; Bereitstellung und Zustellung noch prüfen.','Konflikt: Vorgang und Entwurf prüfen.','Ergebnis unbekannt: Vorgangs-ID behalten und Status prüfen.','Entwurf und Grenzen zuerst speichern.'],
 es:['Instalar Worker','Guarda primero el borrador. Usa tokens de despliegue y rutas separados; se borran tras cada solicitud. Conserva el ID de operación para recuperar.','ID de operación','Capacidad del origen (bytes)','IDs anteriores (comas)','Token de despliegue','Token de rutas','Preparar Worker','Guardar configuración','Procesando…','Preparado; verifica y guarda la configuración.','Guardado; faltan despliegue y entrega real.','Conflicto: revisa operación y borrador.','Resultado desconocido: conserva el ID y revisa el estado.','Guarda primero el borrador y los límites.'],
 fr:['Installer le Worker','Enregistrez le brouillon. Utilisez des jetons distincts ; ils sont effacés après chaque requête. Conservez l’identifiant pour la reprise.','Identifiant','Capacité de la source (octets)','Anciennes sources (virgules)','Jeton de déploiement','Jeton de routage','Préparer le Worker','Enregistrer la source','Traitement…','Préparé ; vérifiez et enregistrez.','Enregistré ; déploiement et livraison restent à vérifier.','Conflit : vérifiez opération et brouillon.','Résultat inconnu : conservez l’identifiant et vérifiez.','Enregistrez le brouillon et les limites.'],
 ja:['Worker の設置','先に下書きを保存します。別々のトークンを使い、要求後に消去します。復旧用に操作 ID を控えてください。','操作 ID','受信元の容量（バイト）','旧受信元 ID（カンマ区切り）','デプロイ用トークン','ルート用トークン','Worker を準備','受信元設定を保存','処理中…','準備完了。確認して設定を保存してください。','保存済み。デプロイと実際の配信確認が必要です。','競合。操作と下書きを確認してください。','結果不明。操作 ID を保管し状態を確認してください。','先に下書きと制限を保存してください。'],
 ko:['Worker 설치','먼저 초안을 저장하세요. 배포와 라우팅 토큰을 분리하며 요청 후 지웁니다. 복구할 작업 ID를 보관하세요.','작업 ID','원본 용량(바이트)','이전 원본 ID (쉼표 구분)','배포 토큰','라우팅 토큰','Worker 준비','원본 설정 저장','처리 중…','준비 완료. 확인 후 설정을 저장하세요.','설정 저장됨. 배포와 실제 전달 확인이 필요합니다.','충돌: 작업과 초안을 확인하세요.','결과 미확인: 작업 ID를 보관하고 상태를 확인하세요.','먼저 초안과 제한을 저장하세요.']
};
// Stored with the source so Mail can later read the zone and Worker version it receives through.
const workerObservationWords={en:'Read-only observation token (Zone Read, Workers Scripts Read)','zh-CN':'只读观察 Token（Zone Read、Workers Scripts Read）','zh-TW':'唯讀觀察 Token（Zone Read、Workers Scripts Read）',de:'Schreibgeschütztes Beobachtungs-Token (Zone Read, Workers Scripts Read)',es:'Token de observación de solo lectura (Zone Read, Workers Scripts Read)',fr:'Jeton d’observation en lecture seule (Zone Read, Workers Scripts Read)',ja:'読み取り専用の監視用トークン（Zone Read、Workers Scripts Read）',ko:'읽기 전용 관찰 토큰(Zone Read, Workers Scripts Read)'};
function renderWorker(){$('worker-note').textContent=t('workerNote');$('relay-note').textContent=t('relayNote');$('vps-note').textContent=t('vpsNote');const w=workerWords[language]||workerWords.en;const active=workerAvailable&&$('inbound').value==='worker-r2';$('worker-installer').hidden=!active;
 for(const [id,index]of Object.entries({'worker-title':0,'worker-capacity-label':3,'worker-drain-label':4,'worker-deploy-label':5,'worker-routing-label':6,'worker-prepare':7,'worker-commit':8}))$(id).textContent=w[index];
 $('worker-observation-label').textContent=workerObservationWords[language]||workerObservationWords.en;
 const ready=active&&!workerBusy&&!relayBusy&&!vpsBusy&&!busy&&savedDraft===JSON.stringify(collect())&&$('limits_confirmed').checked;
 $('worker-prepare').disabled=!ready;$('worker-commit').disabled=!ready;
 $('worker-result').textContent=workerBusy?w[9]:workerResult?w[workerResult]+(workerResult===13&&workerUnknownOperation?' ('+workerUnknownOperation+')':''):active&&!ready?w[14]:'';}
const relayWords={
 en:['Connect an existing VPS','This checks an already running source. It does not install the VPS or enable delivery. Tokens are cleared after each request; retain the operation ID for recovery.','Operation ID','Source capacity (bytes)','Old source IDs (comma-separated)','Check source','Save source configuration','Working…','Source checked; save its configuration.','Configuration saved; deployment and real delivery still require verification.','Conflict: check the operation and draft.','Result unknown: retain the operation ID and check status.','Save the draft and limits first.'],
 'zh-CN':['接入已有 VPS','此步骤检查已运行的来源，不会安装 VPS 或启用收信。每次请求后清空令牌；请保留操作 ID 以便恢复。','操作 ID','来源容量（字节）','旧来源 ID（逗号分隔）','检查来源','保存来源配置','处理中…','来源已检查，请保存配置。','配置已保存，仍需验证部署和真实投递。','发生冲突，请检查操作和草稿。','结果未知，请保留操作 ID 并检查状态。','请先保存草稿并确认限额。'],
 'zh-TW':['接入既有 VPS','此步驟檢查已執行的來源，不會安裝 VPS 或啟用收信。每次請求後清除權杖；請保留操作 ID 以便恢復。','操作 ID','來源容量（位元組）','舊來源 ID（逗號分隔）','檢查來源','儲存來源設定','處理中…','來源已檢查，請儲存設定。','設定已儲存，仍需驗證部署與實際投遞。','發生衝突，請檢查操作和草稿。','結果未知，請保留操作 ID 並檢查狀態。','請先儲存草稿並確認限額。'],
 de:['Vorhandenen VPS verbinden','Prüft eine laufende Quelle; installiert keinen VPS und aktiviert keine Zustellung. Tokens werden nach jeder Anfrage gelöscht. Vorgangs-ID zur Wiederherstellung aufbewahren.','Vorgangs-ID','Quellkapazität (Bytes)','Alte Quell-IDs (Kommas)','Quelle prüfen','Quelle speichern','Wird bearbeitet…','Quelle geprüft; Konfiguration speichern.','Gespeichert; Bereitstellung und Zustellung prüfen.','Konflikt: Vorgang und Entwurf prüfen.','Ergebnis unbekannt; Vorgangs-ID aufbewahren.','Entwurf und Grenzen zuerst speichern.'],
 es:['Conectar un VPS existente','Comprueba un origen activo; no instala el VPS ni activa la entrega. Los tokens se borran tras cada solicitud. Conserva el ID para recuperar.','ID de operación','Capacidad del origen (bytes)','IDs anteriores (comas)','Comprobar origen','Guardar configuración','Procesando…','Origen comprobado; guarda la configuración.','Guardado; falta verificar despliegue y entrega.','Conflicto: revisa operación y borrador.','Resultado desconocido; conserva el ID.','Guarda antes el borrador y los límites.'],
 fr:['Connecter un VPS existant','Vérifie une source active sans installer le VPS ni activer la livraison. Les jetons sont effacés après chaque requête. Conservez l’identifiant.','Identifiant','Capacité de la source (octets)','Anciennes sources (virgules)','Vérifier la source','Enregistrer la source','Traitement…','Source vérifiée ; enregistrez sa configuration.','Enregistré ; déploiement et livraison restent à vérifier.','Conflit : vérifiez opération et brouillon.','Résultat inconnu ; conservez l’identifiant.','Enregistrez d’abord le brouillon et les limites.'],
 ja:['既存 VPS を接続','稼働中の受信元を確認します。VPS の設置や配信の有効化は行いません。トークンは要求後に消去し、復旧用の操作 ID を保管してください。','操作 ID','受信元の容量（バイト）','旧受信元 ID（カンマ区切り）','受信元を確認','設定を保存','処理中…','確認済み。設定を保存してください。','保存済み。設置と実際の配信確認が必要です。','競合。操作と下書きを確認してください。','結果不明。操作 ID を保管してください。','先に下書きと制限を保存してください。'],
 ko:['기존 VPS 연결','실행 중인 소스를 확인하며 VPS 설치나 전달 활성화는 하지 않습니다. 토큰은 요청 후 지워지므로 복구용 작업 ID를 보관하세요.','작업 ID','소스 용량(바이트)','이전 소스 ID (쉼표 구분)','소스 확인','소스 설정 저장','처리 중…','소스를 확인했습니다. 설정을 저장하세요.','저장됨. 배포와 실제 전달 확인이 필요합니다.','충돌: 작업과 초안을 확인하세요.','결과 미확인: 작업 ID를 보관하세요.','먼저 초안과 한도를 저장하세요.']
};
const relayFieldWords={
 en:['Source ID','Generation','Reader token','Control token','Notification token (only if configured)','IPv4 only'],
 'zh-CN':['来源 ID','来源代次','读取令牌','控制令牌','通知令牌（配置通知时填写）','仅使用 IPv4'],
 'zh-TW':['來源 ID','來源代次','讀取權杖','控制權杖','通知權杖（設定通知時填寫）','僅使用 IPv4'],
 de:['Quell-ID','Generation','Lesetoken','Steuertoken','Benachrichtigungstoken (falls konfiguriert)','Nur IPv4'],
 es:['ID de origen','Generación','Token de lectura','Token de control','Token de aviso (si está configurado)','Solo IPv4'],
 fr:['ID de source','Génération','Jeton de lecture','Jeton de contrôle','Jeton de notification (si configuré)','IPv4 uniquement'],
 ja:['受信元 ID','世代','読み取りトークン','制御トークン','通知トークン（通知設定時）','IPv4 のみ'],
 ko:['소스 ID','세대','읽기 토큰','제어 토큰','알림 토큰 (알림 설정 시)','IPv4만 사용']
};
function renderRelay(){const w=relayWords[language]||relayWords.en,active=relayAvailable&&$('inbound').value==='vps-direct';$('relay-attach').hidden=!active;
 for(const [id,index]of Object.entries({'relay-title':0,'relay-capacity-label':3,'relay-drain-label':4,'relay-prepare':5,'relay-commit':6}))$(id).textContent=w[index];
 $('relay-observed-label').textContent=t('observedSource');$('relay-manual-label').textContent=t('manualSource');
 {const select=$('relay-source-select'),chosen=select.value,observed=runtimeSources.filter(v=>v.provider!=='worker-r2'&&v.cloud?.source_id&&v.cloud?.generation);const first=create('option',t('chooseSource'));first.value='';select.replaceChildren(first,...observed.map(v=>{const o=create('option',`${(v.domains||[]).join(', ')} · ${v.cloud.source_id}`);o.value=v.cloud.source_id+' '+v.cloud.generation;return o;}));select.value=chosen;if(select.value!==chosen)select.value='';$('relay-manual').open=$('relay-manual').open||!observed.length;}
 const fields=relayFieldWords[language]||relayFieldWords.en;['relay-source-label','relay-generation-label','relay-reader-label','relay-control-label','relay-notification-label','relay-ipv4-label'].forEach((id,i)=>$(id).textContent=fields[i]);
 const ready=active&&!relayBusy&&!workerBusy&&!vpsBusy&&!busy&&savedDraft===JSON.stringify(collect())&&$('limits_confirmed').checked;
 $('relay-prepare').disabled=!ready;$('relay-commit').disabled=!ready;$('relay-result').textContent=relayBusy?w[7]:relayResult?w[relayResult]+(relayResult===11&&relayUnknownOperation?' ('+relayUnknownOperation+')':''):active&&!ready?w[12]:'';}
const vpsWords={
 en:['Restricted VPS installation','Save the inbound settings and limits first. Install the restricted bootstrap helper and SSH forced command on the VPS beforehand; verify its host key independently. Provide a trusted TLS certificate for the source URL and open TCP 25 and HTTPS. Run the four steps in order using the same operation ID and inputs. Re-enter private keys for each step; they are cleared after submission. Installation does not enable MX or prove delivery.','Operation ID','SSH host','SSH port','SSH user','Verified SSH host public key','SSH private key','TLS certificate chain (PEM)','TLS private key (PEM)','SMTP hostname','Source capacity (bytes)','Source IDs to drain (comma-separated)','IPv4 only','1. Publish','2. Activate','3. Verify source','4. Apply configuration','Working…','Step confirmed. Continue with the next step.','Conflict or settings changed. Review the saved configuration.','Outcome unknown; retry the same step with the same operation ID.','Save unchanged settings and confirm limits first.'],
 'zh-TW':['受限 VPS 安裝','請先儲存收信設定與限額。預先安裝 VPS 受限助手與 SSH 強制命令，獨立核驗主機公鑰，提供可信 TLS 證書並開放 TCP 25 和 HTTPS。使用相同操作 ID 與參數依序執行；每步重新輸入私鑰，送出後清空。安裝不代表 MX 或收發已驗證。','操作 ID','SSH 主機','SSH 埠','SSH 使用者','已核驗 SSH 主機公鑰','SSH 私鑰','TLS 證書鏈（PEM）','TLS 私鑰（PEM）','SMTP 主機名稱','來源容量（位元組）','待排空來源 ID（逗號分隔）','僅 IPv4','1. 發布','2. 啟動','3. 驗證來源','4. 套用設定','處理中…','步驟已確認，請繼續下一步。','設定衝突或已變更。','結果未知；使用相同操作 ID 重試。','請先儲存設定並確認限額。'],
 de:['Eingeschränkte VPS-Installation','Einstellungen und Limits zuerst speichern. Den eingeschränkten Bootstrap-Helfer und den erzwungenen SSH-Befehl zuvor installieren, den Hostschlüssel unabhängig prüfen und ein vertrauenswürdiges TLS-Zertifikat bereitstellen. TCP 25 und HTTPS öffnen. Die Schritte mit derselben Vorgangs-ID und denselben Eingaben ausführen; private Schlüssel nach jedem Senden erneut eingeben. Dies bestätigt weder MX noch Zustellung.','Vorgangs-ID','SSH-Host','SSH-Port','SSH-Benutzer','Geprüfter SSH-Hostschlüssel','Privater SSH-Schlüssel','TLS-Zertifikatskette (PEM)','Privater TLS-Schlüssel (PEM)','SMTP-Hostname','Quellkapazität (Byte)','Auslaufende Quell-IDs (Komma)','Nur IPv4','1. Veröffentlichen','2. Aktivieren','3. Quelle prüfen','4. Konfiguration anwenden','In Bearbeitung…','Schritt bestätigt.','Konflikt oder Einstellungen geändert.','Ergebnis unbekannt; denselben Schritt mit derselben ID wiederholen.','Einstellungen speichern und Limits bestätigen.'],
 es:['Instalación VPS restringida','Guarda primero la configuración y los límites. Instala previamente el asistente restringido y el comando SSH forzado, verifica la clave del servidor y proporciona un certificado TLS fiable. Abre TCP 25 y HTTPS. Ejecuta los pasos con el mismo ID y datos; vuelve a introducir las claves privadas en cada paso. Esto no confirma MX ni entrega.','ID de operación','Host SSH','Puerto SSH','Usuario SSH','Clave pública SSH verificada','Clave privada SSH','Cadena TLS (PEM)','Clave privada TLS (PEM)','Host SMTP','Capacidad (bytes)','ID de fuentes a vaciar (comas)','Solo IPv4','1. Publicar','2. Activar','3. Verificar fuente','4. Aplicar configuración','En curso…','Paso confirmado.','Conflicto o configuración modificada.','Resultado desconocido; repite con el mismo ID.','Guarda la configuración y confirma los límites.'],
 fr:['Installation VPS limitée','Enregistrez les réglages et limites. Installez au préalable l’assistant limité et la commande SSH forcée, vérifiez la clé du serveur et fournissez un certificat TLS fiable. Ouvrez TCP 25 et HTTPS. Utilisez le même identifiant et les mêmes données ; ressaisissez les clés privées à chaque étape. Cela ne confirme ni MX ni livraison.','Identifiant','Hôte SSH','Port SSH','Utilisateur SSH','Clé publique SSH vérifiée','Clé privée SSH','Chaîne TLS (PEM)','Clé privée TLS (PEM)','Hôte SMTP','Capacité (octets)','Identifiants des sources à vider (virgules)','IPv4 uniquement','1. Publier','2. Activer','3. Vérifier la source','4. Appliquer','En cours…','Étape confirmée.','Conflit ou réglages modifiés.','Résultat inconnu ; réessayez avec le même identifiant.','Enregistrez les réglages et confirmez les limites.'],
 ja:['制限付き VPS インストール','設定と制限を先に保存します。制限付き助手と SSH 強制コマンドを事前に設置し、ホスト鍵を別途確認して信頼できる TLS 証明書を用意します。TCP 25 と HTTPS を開放し、同じ操作 ID と入力で順に実行します。秘密鍵は各操作後に消去されるため再入力します。MX や配送の確認は別途必要です。','操作 ID','SSH ホスト','SSH ポート','SSH ユーザー','確認済み SSH ホスト公開鍵','SSH 秘密鍵','TLS 証明書チェーン（PEM）','TLS 秘密鍵（PEM）','SMTP ホスト名','容量（バイト）','排出するソース ID（カンマ区切り）','IPv4 のみ','1. 公開','2. 起動','3. ソース確認','4. 設定適用','処理中…','手順を確認しました。','設定が競合または変更されました。','結果不明。同じ ID で再試行してください。','設定を保存し制限を確認してください。'],
 ko:['제한된 VPS 설치','설정과 한도를 먼저 저장하세요. 제한된 도우미와 SSH 강제 명령을 미리 설치하고 호스트 키를 별도로 확인한 후 신뢰할 수 있는 TLS 인증서를 제공하세요. TCP 25와 HTTPS를 열고 같은 작업 ID와 입력으로 순서대로 실행하세요. 개인 키는 제출 후 지워지므로 매 단계 다시 입력합니다. MX나 전달 확인은 별도입니다.','작업 ID','SSH 호스트','SSH 포트','SSH 사용자','확인된 SSH 호스트 공개 키','SSH 개인 키','TLS 인증서 체인 (PEM)','TLS 개인 키 (PEM)','SMTP 호스트 이름','용량 (바이트)','비울 소스 ID (쉼표 구분)','IPv4만 사용','1. 게시','2. 활성화','3. 소스 확인','4. 설정 적용','처리 중…','단계가 확인되었습니다.','설정이 충돌하거나 변경되었습니다.','결과를 알 수 없습니다. 같은 ID로 재시도하세요.','설정을 저장하고 한도를 확인하세요.'],
 'zh-CN':['受限 VPS 安装','先保存收件设置并确认限额。需事先在 VPS 安装受限 bootstrap 助手和 SSH 强制命令，并独立核验主机公钥。提供来源地址对应的受信任 TLS 证书，开放 TCP 25 和 HTTPS。使用同一个操作 ID 和相同参数依次执行四步；每步重新输入私钥，提交后会清空。安装不代表 MX 已启用或收发验收通过。','操作 ID','SSH 主机','SSH 端口','SSH 用户','已核验的 SSH 主机公钥','SSH 私钥','TLS 证书链（PEM）','TLS 私钥（PEM）','SMTP 主机名','来源容量（字节）','待排空来源 ID（逗号分隔）','仅 IPv4','1. 发布','2. 启动','3. 验证来源','4. 应用配置','处理中…','此步骤已确认，请继续下一步。','配置冲突或已变更，请检查已保存配置。','结果未知；请用相同操作 ID 重试当前步骤。','请先保存配置并确认限额。']
};
const vpsForwardWords={
 en:['Cloudflare account ID','Cloudflare zone ID','Separate delivery subdomain','Zone routing token','Account destination token','Use separate tokens. Destination editing applies to the entire Cloudflare account. Create DNS/MX for the delivery subdomain and verify each destination separately; installation does not prove delivery. Re-enter tokens at each step; they are cleared after submission.'],
 'zh-CN':['Cloudflare 账号 ID','Cloudflare 区域 ID','独立投递子域','区域路由令牌','账号目标令牌','使用不同令牌。目标编辑权限覆盖整个 Cloudflare 账号。请配置投递子域的 DNS/MX，并逐个验证目标；安装不证明邮件已送达。每步需重新输入令牌，提交后清空。'],
 'zh-TW':['Cloudflare 帳號 ID','Cloudflare 區域 ID','獨立投遞子網域','區域路由權杖','帳號目標權杖','使用不同權杖。目標編輯權限涵蓋整個 Cloudflare 帳號。請設定投遞子網域 DNS/MX，並逐一驗證目標；安裝不代表郵件已送達。每步重新輸入權杖，送出後清除。'],
 de:['Cloudflare-Konto-ID','Cloudflare-Zonen-ID','Separate Zustell-Subdomain','Zonen-Routing-Token','Konto-Ziel-Token','Getrennte Token verwenden. Zielbearbeitung gilt für das gesamte Cloudflare-Konto. DNS/MX der Zustell-Subdomain konfigurieren und jedes Ziel verifizieren; die Installation bestätigt keine Zustellung. Token nach jedem Schritt erneut eingeben.'],
 es:['ID de cuenta Cloudflare','ID de zona Cloudflare','Subdominio de entrega independiente','Token de rutas de zona','Token de destinos de cuenta','Usa tokens distintos. El permiso de destinos abarca toda la cuenta Cloudflare. Configura DNS/MX del subdominio y verifica cada destino; la instalación no confirma la entrega. Introduce los tokens en cada paso.'],
 fr:['ID du compte Cloudflare','ID de zone Cloudflare','Sous-domaine de livraison distinct','Jeton de routage de zone','Jeton de destinations du compte','Utilisez des jetons distincts. La modification des destinations couvre tout le compte Cloudflare. Configurez DNS/MX du sous-domaine et vérifiez chaque destination ; l’installation ne confirme pas la livraison. Ressaisissez les jetons à chaque étape.'],
 ja:['Cloudflare アカウント ID','Cloudflare ゾーン ID','独立した配信用サブドメイン','ゾーンルート用トークン','アカウント宛先用トークン','異なるトークンを使用します。宛先編集権限は Cloudflare アカウント全体に及びます。配信用サブドメインの DNS/MX を設定し、各宛先を確認してください。設置は配信の証明ではありません。トークンは各手順で再入力します。'],
 ko:['Cloudflare 계정 ID','Cloudflare 영역 ID','별도의 전달 하위 도메인','영역 라우팅 토큰','계정 대상 토큰','서로 다른 토큰을 사용하세요. 대상 편집 권한은 Cloudflare 계정 전체에 적용됩니다. 전달 하위 도메인의 DNS/MX를 설정하고 각 대상을 확인하세요. 설치가 전달을 보장하지 않습니다. 토큰은 단계마다 다시 입력합니다.']
};
function renderVPS(){const w=vpsWords[language]||vpsWords.en,forward=$('inbound').value==='cloud-relay',active=vpsAvailable&&(forward||$('inbound').value==='vps-direct');$('vps-installer').hidden=!active;
 ['vps-title',null,null,'vps-host-label','vps-port-label','vps-user-label','vps-hostkey-label','vps-sshkey-label','vps-cert-label','vps-tlskey-label','vps-smtp-label','vps-capacity-label','vps-drain-label','vps-ipv4-label','vps-publish','vps-activate','vps-prepare','vps-commit'].forEach((id,i)=>{if(id)$(id).textContent=w[i];});
 const fw=vpsForwardWords[language]||vpsForwardWords.en;['vps-account-label','vps-zone-label','vps-domain-label','vps-routing-label','vps-destination-label','vps-forward-note'].forEach((id,i)=>$(id).textContent=fw[i]);$('vps-forward-fields').hidden=!forward;if(!forward){$('vps-routing').value='';$('vps-destination').value='';}
 const ready=active&&!vpsBusy&&!workerBusy&&!relayBusy&&!busy&&savedDraft===JSON.stringify(collect())&&$('limits_confirmed').checked;
 for(const action of ['publish','activate','prepare','commit'])$('vps-'+action).disabled=!ready;
 $('vps-result').textContent=vpsBusy?w[18]:vpsResult==='forwarding-loop'?verificationWord('forwardingLoop'):vpsResult?w[vpsResult]+(vpsResult===21&&vpsUnknownOperation?' ('+vpsUnknownOperation+')':''):active&&!ready?w[22]:'';}
const ruleReadWords={
 en:['Cloudflare rule read (write access unverified)','Not configured'],
 'zh-CN':['Cloudflare 规则读取（写权限未验证）','未配置'],
 'zh-TW':['Cloudflare 規則讀取（寫入權限未驗證）','未設定'],
 de:['Cloudflare-Regeln lesen (Schreibrecht ungeprüft)','Nicht konfiguriert'],
 es:['Lectura de reglas Cloudflare (escritura sin verificar)','Sin configurar'],
 fr:['Lecture des règles Cloudflare (écriture non vérifiée)','Non configuré'],
 ja:['Cloudflare ルール読み取り（書き込み権限は未確認）','未設定'],
 ko:['Cloudflare 규칙 읽기 (쓰기 권한 미확인)','설정 안 됨']
};
// Named runtime labels; keep every supported language in each key.
const runtimeDetailWords={
 ruleOutcomeUnknown:{"en":"Rule update outcome unknown","zh-CN":"规则变更结果未知","zh-TW":"規則變更結果未知","de":"Ergebnis der Regeländerung unbekannt","es":"Resultado del cambio de regla desconocido","fr":"Résultat de la modification de règle inconnu","ja":"ルール変更の結果は不明","ko":"규칙 변경 결과 알 수 없음"},
 ruleMissing:{"en":"Rule not found","zh-CN":"规则不存在","zh-TW":"規則不存在","de":"Regel nicht gefunden","es":"Regla no encontrada","fr":"Règle introuvable","ja":"ルールが見つかりません","ko":"규칙을 찾을 수 없음"},
 ruleConflict:{"en":"Rule conflict","zh-CN":"规则冲突","zh-TW":"規則衝突","de":"Regelkonflikt","es":"Conflicto de reglas","fr":"Conflit de règles","ja":"ルールが競合しています","ko":"규칙 충돌"},
 destinationPending:{"en":"Awaiting destination verification","zh-CN":"等待验证转发目标","zh-TW":"等待驗證轉寄目標","de":"Zielbestätigung ausstehend","es":"Verificación del destino pendiente","fr":"Vérification de la destination en attente","ja":"転送先の確認待ち","ko":"전달 대상 확인 대기 중"},
 batchPending:{"en":"More rules pending","zh-CN":"仍有规则待同步","zh-TW":"仍有規則待同步","de":"Weitere Regeln ausstehend","es":"Quedan reglas pendientes","fr":"Autres règles en attente","ja":"未同期のルールがあります","ko":"동기화 대기 중인 규칙이 있음"},
 requestRejected:{"en":"Request rejected","zh-CN":"请求被拒绝","zh-TW":"請求遭拒","de":"Anfrage abgelehnt","es":"Solicitud rechazada","fr":"Requête refusée","ja":"リクエストが拒否されました","ko":"요청 거부됨"},
 lastAttempt:{"en":"Last polling attempt","zh-CN":"最近轮询尝试","zh-TW":"最近輪詢嘗試","de":"Letzter Abrufversuch","es":"Último intento de consulta","fr":"Dernière tentative de relève","ja":"最終ポーリング試行","ko":"최근 폴링 시도"},
 nextPoll:{"en":"Next polling attempt","zh-CN":"下次轮询","zh-TW":"下次輪詢","de":"Nächster Abrufversuch","es":"Próxima consulta","fr":"Prochaine relève","ja":"次のポーリング","ko":"다음 폴링"},
 nextTaskAttempt:{"en":"Next mail task retry","zh-CN":"邮件任务下次重试","zh-TW":"郵件工作下次重試","de":"Nächster Wiederholungsversuch einer Mailaufgabe","es":"Próximo reintento de tarea de correo","fr":"Prochain nouvel essai d’une tâche de courrier","ja":"メール処理の次回再試行","ko":"메일 작업 다음 재시도"},
 retryAfter:{"en":"Rate limit retry deadline","zh-CN":"限流等待截止","zh-TW":"限流等待截止","de":"Wartefrist bei Ratenbegrenzung","es":"Fin de espera por límite de solicitudes","fr":"Fin de l’attente après limitation","ja":"レート制限の待機期限","ko":"요청 제한 대기 기한"},
 failureCount:{"en":"Consecutive polling failures","zh-CN":"连续轮询失败次数","zh-TW":"連續輪詢失敗次數","de":"Aufeinanderfolgende Abruffehler","es":"Fallos de consulta consecutivos","fr":"Échecs de relève consécutifs","ja":"連続ポーリング失敗回数","ko":"연속 폴링 실패 횟수"},
 pollInterval:{"en":"Observed polling interval (seconds)","zh-CN":"实际轮询间隔（秒）","zh-TW":"實際輪詢間隔（秒）","de":"Beobachtetes Abrufintervall (Sekunden)","es":"Intervalo de consulta observado (segundos)","fr":"Intervalle de relève observé (secondes)","ja":"実測ポーリング間隔（秒）","ko":"관측된 폴링 간격(초)"},
 taskErrorCounts:{"en":"Unfinished mail tasks by error category","zh-CN":"未完成邮件任务错误分类","zh-TW":"未完成郵件工作錯誤分類","de":"Offene Mailaufgaben nach Fehlerkategorie","es":"Tareas de correo pendientes por categoría de error","fr":"Tâches de courrier inachevées par catégorie d’erreur","ja":"未完了メール処理のエラー分類","ko":"미완료 메일 작업 오류 분류"},
 pollError:{"en":"Polling error","zh-CN":"轮询错误","zh-TW":"輪詢錯誤","de":"Abruffehler","es":"Error de consulta","fr":"Erreur de relève","ja":"ポーリングエラー","ko":"폴링 오류"},
 noneObserved:{"en":"None observed","zh-CN":"未观察到","zh-TW":"未觀察到","de":"Keine beobachtet","es":"Ninguno observado","fr":"Aucun observé","ja":"観測なし","ko":"관측된 항목 없음"},
 rateLimited:{"en":"Rate limited","zh-CN":"请求受限流","zh-TW":"請求受限流","de":"Anfragerate begrenzt","es":"Límite de solicitudes alcanzado","fr":"Requêtes limitées","ja":"レート制限中","ko":"요청 횟수 제한됨"},
 sourceMissing:{"en":"Source item not found","zh-CN":"来源项目不存在","zh-TW":"來源項目不存在","de":"Quellelement nicht gefunden","es":"Elemento del origen no encontrado","fr":"Élément de la source introuvable","ja":"受信元の項目が見つかりません","ko":"원본 항목을 찾을 수 없음"},
 sourceExpired:{"en":"Source copy expired","zh-CN":"来源副本已过期","zh-TW":"來源副本已過期","de":"Quellkopie abgelaufen","es":"Copia del origen caducada","fr":"Copie de la source expirée","ja":"受信元のコピーが期限切れ","ko":"원본 사본 만료됨"},
 unknownError:{"en":"Unknown error category","zh-CN":"未知错误类别","zh-TW":"未知錯誤類別","de":"Unbekannte Fehlerkategorie","es":"Categoría de error desconocida","fr":"Catégorie d’erreur inconnue","ja":"不明なエラー分類","ko":"알 수 없는 오류 분류"},
 sourceUnavailable:{"en":"Source unavailable","zh-CN":"来源不可用","zh-TW":"來源無法使用","de":"Quelle nicht verfügbar","es":"Origen no disponible","fr":"Source indisponible","ja":"受信元を利用できません","ko":"원본 사용 불가"},
 sourceAuthentication:{"en":"Source authentication failed","zh-CN":"来源认证失败","zh-TW":"來源驗證失敗","de":"Quellauthentifizierung fehlgeschlagen","es":"Autenticación del origen fallida","fr":"Échec d’authentification de la source","ja":"受信元の認証に失敗","ko":"원본 인증 실패"},
 sourceContentChanged:{"en":"Source content changed","zh-CN":"来源内容已改变","zh-TW":"來源內容已變更","de":"Quellinhalt geändert","es":"Contenido del origen modificado","fr":"Contenu de la source modifié","ja":"受信元の内容が変更されました","ko":"원본 내용 변경됨"},
 sourceIdentityChanged:{"en":"Source identity changed","zh-CN":"来源身份已改变","zh-TW":"來源身分已變更","de":"Quellidentität geändert","es":"Identidad del origen modificada","fr":"Identité de la source modifiée","ja":"受信元の識別情報が変更されました","ko":"원본 식별 정보 변경됨"},
 sourceBindingUnconfirmed:{"en":"Source binding unconfirmed. Check the delivery target before retrying.","zh-CN":"来源绑定未确认，请核对投递目标后重试。","zh-TW":"來源繫結未確認，請核對投遞目標後重試。","de":"Quellbindung unbestätigt. Prüfen Sie vor dem nächsten Versuch das Zustellziel.","es":"Vinculación del origen sin confirmar. Revise el destino antes de reintentar.","fr":"Liaison de source non confirmée. Vérifiez la destination avant de réessayer.","ja":"受信元の関連付けは未確認です。配信先を確認して再試行してください。","ko":"소스 연결이 확인되지 않았습니다. 배달 대상을 확인한 후 다시 시도하세요."},
 sourceGenerationChanged:{"en":"Source generation changed","zh-CN":"来源代次已改变","zh-TW":"來源代次已變更","de":"Quellgeneration geändert","es":"Generación del origen modificada","fr":"Génération de la source modifiée","ja":"受信元の世代が変更されました","ko":"원본 세대 변경됨"},
 localStagingUnavailable:{"en":"Local staging unavailable","zh-CN":"本地暂存不可用","zh-TW":"本機暫存無法使用","de":"Lokaler Zwischenspeicher nicht verfügbar","es":"Almacenamiento temporal local no disponible","fr":"Stockage temporaire local indisponible","ja":"ローカル一時保存を利用できません","ko":"로컬 임시 저장 사용 불가"},
 localCleanupUnconfirmed:{"en":"Local cleanup unconfirmed","zh-CN":"本地暂存清理未确认","zh-TW":"本機暫存清理未確認","de":"Lokale Bereinigung unbestätigt","es":"Limpieza local sin confirmar","fr":"Nettoyage local non confirmé","ja":"ローカル一時保存の削除は未確認","ko":"로컬 정리 미확인"},
 ledgerUnavailable:{"en":"Local task ledger unavailable","zh-CN":"本地任务记录不可用","zh-TW":"本機工作記錄無法使用","de":"Lokale Aufgabenaufzeichnung nicht verfügbar","es":"Registro de tareas local no disponible","fr":"Registre local des tâches indisponible","ja":"ローカル処理記録を利用できません","ko":"로컬 작업 기록 사용 불가"},
 nativeUnconfirmed:{"en":"DMS result unconfirmed","zh-CN":"DMS 处理结果未确认","zh-TW":"DMS 處理結果未確認","de":"DMS-Ergebnis unbestätigt","es":"Resultado de DMS sin confirmar","fr":"Résultat DMS non confirmé","ja":"DMS の処理結果は未確認","ko":"DMS 처리 결과 미확인"},
 nativePrepared:{"en":"DMS task prepared","zh-CN":"DMS 任务已准备","zh-TW":"DMS 工作已準備","de":"DMS-Aufgabe vorbereitet","es":"Tarea de DMS preparada","fr":"Tâche DMS préparée","ja":"DMS 処理の準備済み","ko":"DMS 작업 준비됨"},
 nativeSubmitting:{"en":"DMS submission in progress","zh-CN":"正在提交 DMS","zh-TW":"正在提交 DMS","de":"Übermittlung an DMS läuft","es":"Envío a DMS en curso","fr":"Transmission au DMS en cours","ja":"DMS に送信中","ko":"DMS 제출 중"},
 nativeQueued:{"en":"Queued in DMS","zh-CN":"已进入 DMS 队列","zh-TW":"已進入 DMS 佇列","de":"In DMS-Warteschlange","es":"En cola de DMS","fr":"Dans la file DMS","ja":"DMS キューに登録済み","ko":"DMS 대기열에 추가됨"},
 nativeUnknown:{"en":"DMS outcome unknown","zh-CN":"DMS 结果未知","zh-TW":"DMS 結果未知","de":"DMS-Ergebnis unbekannt","es":"Resultado de DMS desconocido","fr":"Résultat DMS inconnu","ja":"DMS の結果は不明","ko":"DMS 결과 알 수 없음"},
 nativeRetryable:{"en":"DMS temporary refusal","zh-CN":"DMS 暂时拒绝","zh-TW":"DMS 暫時拒絕","de":"DMS vorübergehend abgelehnt","es":"Rechazo temporal de DMS","fr":"Refus temporaire du DMS","ja":"DMS の一時拒否","ko":"DMS 일시 거부"},
 nativeRejected:{"en":"DMS permanent refusal","zh-CN":"DMS 永久拒绝","zh-TW":"DMS 永久拒絕","de":"DMS dauerhaft abgelehnt","es":"Rechazo permanente de DMS","fr":"Refus permanent du DMS","ja":"DMS の恒久拒否","ko":"DMS 영구 거부"},
 nativeCleanupUnconfirmed:{"en":"DMS staging cleanup unconfirmed","zh-CN":"DMS 暂存清理未确认","zh-TW":"DMS 暫存清理未確認","de":"DMS-Zwischenspeicherbereinigung unbestätigt","es":"Limpieza temporal de DMS sin confirmar","fr":"Nettoyage temporaire du DMS non confirmé","ja":"DMS 一時保存の削除は未確認","ko":"DMS 임시 저장 정리 미확인"},
 sourceReadFailed:{"en":"Source route read failed","zh-CN":"来源路由读取失败","zh-TW":"來源路由讀取失敗","de":"Lesen der Quellrouten fehlgeschlagen","es":"Lectura de rutas del origen fallida","fr":"Échec de lecture des routes de la source","ja":"受信元ルートの読み取り失敗","ko":"원본 경로 읽기 실패"},
 sourceStateUnrecognized:{"en":"Source route state unrecognized","zh-CN":"来源路由状态无法确认","zh-TW":"來源路由狀態無法確認","de":"Quellroutenzustand unbekannt","es":"Estado de rutas del origen no reconocido","fr":"État des routes de la source non reconnu","ja":"受信元ルートの状態を確認できません","ko":"원본 경로 상태 미확인"},
 sourceWriteUnconfirmed:{"en":"Source route write unconfirmed","zh-CN":"来源路由写入未确认","zh-TW":"來源路由寫入未確認","de":"Schreiben der Quellrouten unbestätigt","es":"Escritura de rutas del origen sin confirmar","fr":"Écriture des routes de la source non confirmée","ja":"受信元ルートの書き込みは未確認","ko":"원본 경로 쓰기 미확인"},
 sourceReadbackFailed:{"en":"Source route readback failed","zh-CN":"来源路由回读失败","zh-TW":"來源路由回讀失敗","de":"Rücklesen der Quellrouten fehlgeschlagen","es":"Relectura de rutas del origen fallida","fr":"Échec de relecture des routes de la source","ja":"受信元ルートの再読み取り失敗","ko":"원본 경로 다시 읽기 실패"},
 sourceReadbackUnconfirmed:{"en":"Source route readback unconfirmed","zh-CN":"来源路由回读未确认","zh-TW":"來源路由回讀未確認","de":"Rücklesen der Quellrouten unbestätigt","es":"Relectura de rutas del origen sin confirmar","fr":"Relecture des routes de la source non confirmée","ja":"受信元ルートの再読み取りは未確認","ko":"원본 경로 다시 읽기 미확인"},
 pollIntervalNote:{"en":"The interval measures the latest two polling starts, not message delivery delay. Recorded retry times do not guarantee delivery.","zh-CN":"间隔取最近两次实际轮询开始时间，不表示邮件投递延迟；记录的重试时间也不保证送达。","zh-TW":"間隔取最近兩次實際輪詢開始時間，不表示郵件投遞延遲；記錄的重試時間也不保證送達。","de":"Das Intervall misst die letzten beiden Abrufstarts, nicht die Zustellverzögerung. Erfasste Wiederholungszeiten garantieren keine Zustellung.","es":"El intervalo mide los dos últimos inicios de consulta, no el retraso de entrega. Las horas de reintento registradas no garantizan la entrega.","fr":"L’intervalle mesure les deux derniers débuts de relève, pas le délai de livraison. Les heures de nouvel essai enregistrées ne garantissent pas la livraison.","ja":"間隔は直近 2 回のポーリング開始時刻から計算し、メール配信の遅延を示すものではありません。記録された再試行時刻は配信を保証しません。","ko":"간격은 최근 두 폴링 시작 시각의 차이이며 메일 전달 지연이 아닙니다. 기록된 재시도 시각도 전달을 보장하지 않습니다."}
};
const rt=i=>(runtimeWords[language]||runtimeWords.en)[i];
const runtimeDetail=key=>runtimeDetailWords[key]?.[language]??runtimeDetailWords[key]?.en??rt(21);
const runtimeErrorKeys={
 'source-authentication':'sourceAuthentication','source-rate-limited':'rateLimited','source-missing':'sourceMissing','source-copy-expired':'sourceExpired',
 'source-content-changed':'sourceContentChanged','source-identity-changed':'sourceIdentityChanged','source-binding-unconfirmed':'sourceBindingUnconfirmed','source-generation-changed':'sourceGenerationChanged','source-unavailable':'sourceUnavailable',
 'local-staging-unavailable':'localStagingUnavailable','local-cleanup-unconfirmed':'localCleanupUnconfirmed','ledger-unavailable':'ledgerUnavailable',
 'native-unconfirmed':'nativeUnconfirmed','native-prepared':'nativePrepared','native-submitting':'nativeSubmitting','native-queued':'nativeQueued','native-unknown':'nativeUnknown','native-retryable':'nativeRetryable','native-rejected':'nativeRejected','native-cleanup-unconfirmed':'nativeCleanupUnconfirmed',
 'source-read-failed':'sourceReadFailed','source-state-unrecognized':'sourceStateUnrecognized','source-write-unconfirmed':'sourceWriteUnconfirmed','source-readback-failed':'sourceReadbackFailed','source-readback-unconfirmed':'sourceReadbackUnconfirmed','unknown-error':'unknownError'
};
const runtimeErrorKey=value=>typeof value==='string'&&Object.hasOwn(runtimeErrorKeys,value)?runtimeErrorKeys[value]:'unknownError';
const runtimeErrorText=value=>value===''?runtimeDetail('noneObserved'):runtimeDetail(runtimeErrorKey(value));
function routeErrorText(code){
 const labels={
  'cloudflare-not-configured':rt(19),'cloudflare-authentication':rt(16),'cloudflare-rate-limited':runtimeDetail('rateLimited'),
  'cloudflare-outcome-unknown':runtimeDetail('ruleOutcomeUnknown'),'cloudflare-rule-missing':runtimeDetail('ruleMissing'),
  'cloudflare-rule-conflict':runtimeDetail('ruleConflict'),'cloudflare-destination-pending':runtimeDetail('destinationPending'),
  'cloudflare-batch-pending':runtimeDetail('batchPending'),'cloudflare-request-rejected':runtimeDetail('requestRejected'),'cloudflare-unavailable':rt(14)
 };
 return typeof code==='string'&&Object.hasOwn(labels,code)?'Cloudflare · '+labels[code]:runtimeErrorText(code);
}
const runtimeCount=(value,min=0)=>Number.isSafeInteger(value)&&value>=min?value.toLocaleString(language):rt(21);
const runtimeInterval=value=>typeof value==='number'&&Number.isFinite(value)&&value>=0&&value<=Number.MAX_SAFE_INTEGER?value.toLocaleString(language,{maximumFractionDigits:3}):rt(21);
const runtimeTime=value=>typeof value==='string'&&Number.isFinite(Date.parse(value))?new Date(value).toLocaleString(language):rt(21);
function runtimeErrorCounts(value){
 if(!value||typeof value!=='object'||Array.isArray(value))return rt(21);
 const counts=new Map();
 for(const [code,count]of Object.entries(value)){
  if(!Number.isSafeInteger(count)||count<0)return rt(21);if(count===0)continue;
  const key=runtimeErrorKey(code),total=(counts.get(key)||0)+count;if(!Number.isSafeInteger(total))return rt(21);counts.set(key,total);
 }
 return counts.size?[...counts].map(([key,count])=>runtimeDetail(key)+': '+runtimeCount(count)).join(' · '):runtimeDetail('noneObserved');
}
// History is read on demand from the local ledger; this view never polls a source.
const sourceHistoryWords={
 "title": {
  "en": "Source fault and recovery records",
  "zh-CN": "来源故障与恢复记录",
  "zh-TW": "來源故障與恢復記錄",
  "de": "Quellfehler und Wiederherstellungsnachweise",
  "es": "Registros de fallos y recuperación del origen",
  "fr": "Historique des erreurs et rétablissements de source",
  "ja": "受信元の障害と回復の記録",
  "ko": "원본 장애 및 복구 기록"
 },
 "scope": {
  "en": "Only observations saved in this NAS database are shown. Earlier events and events outside this database snapshot are unknown. A recovery record confirms this operation only; it does not prove public delivery or unlimited retention.",
  "zh-CN": "仅显示本 NAS 数据库已保存的观察。较早事件及数据库快照之外的事件仍未知。恢复记录只确认对应操作，不证明公网送达或无限保管。",
  "zh-TW": "僅顯示本 NAS 資料庫已儲存的觀察。較早事件及資料庫快照之外的事件仍未知。恢復記錄只確認對應操作，不證明公網送達或無限保管。",
  "de": "Angezeigt werden nur in dieser NAS-Datenbank gespeicherte Beobachtungen. Frühere Ereignisse und Ereignisse außerhalb dieses Datenbankstands sind unbekannt. Eine Wiederherstellung bestätigt nur den jeweiligen Vorgang, keine öffentliche Zustellung oder unbegrenzte Aufbewahrung.",
  "es": "Solo se muestran observaciones guardadas en esta base de datos del NAS. Los eventos anteriores o ajenos a esta instantánea siguen siendo desconocidos. Una recuperación confirma solo esa operación, no la entrega pública ni una conservación ilimitada.",
  "fr": "Seules les observations enregistrées dans cette base du NAS sont affichées. Les événements antérieurs ou absents de cet instantané restent inconnus. Un rétablissement confirme seulement cette opération, pas la livraison publique ni une conservation illimitée.",
  "ja": "この NAS データベースに保存された観測のみを表示します。それ以前やスナップショット外のイベントは不明です。回復記録は該当の操作のみを確認し、公開配送や無期限の保存を保証しません。",
  "ko": "이 NAS 데이터베이스에 저장된 관찰만 표시합니다. 이전 이벤트와 이 스냅샷에 없는 이벤트는 알 수 없습니다. 복구 기록은 해당 작업만 확인하며 공용 전달이나 무제한 보관을 보장하지 않습니다."
 },
 "read": {
  "en": "Read latest saved records",
  "zh-CN": "读取最近保存的记录",
  "zh-TW": "讀取最近儲存的記錄",
  "de": "Neueste gespeicherte Einträge lesen",
  "es": "Leer los últimos registros guardados",
  "fr": "Lire les derniers enregistrements",
  "ja": "最新の保存記録を読む",
  "ko": "최근 저장 기록 읽기"
 },
 "more": {
  "en": "Read older records",
  "zh-CN": "读取更早记录",
  "zh-TW": "讀取更早記錄",
  "de": "Ältere Einträge lesen",
  "es": "Leer registros anteriores",
  "fr": "Lire les enregistrements antérieurs",
  "ja": "以前の記録を読む",
  "ko": "이전 기록 읽기"
 },
 "notRead": {
  "en": "Saved history has not been read.",
  "zh-CN": "尚未读取已保存的历史。",
  "zh-TW": "尚未讀取已儲存的歷史。",
  "de": "Gespeicherter Verlauf noch nicht gelesen.",
  "es": "El historial guardado aún no se ha leído.",
  "fr": "L’historique enregistré n’a pas encore été lu.",
  "ja": "保存履歴はまだ読み取っていません。",
  "ko": "저장된 기록을 아직 읽지 않았습니다."
 },
 "empty": {
  "en": "No saved records in this page. Earlier history remains unknown.",
  "zh-CN": "本页没有已保存的记录；更早历史仍未知。",
  "zh-TW": "本頁沒有已儲存的記錄；更早歷史仍未知。",
  "de": "Keine gespeicherten Einträge auf dieser Seite. Frühere Vorgänge bleiben unbekannt.",
  "es": "Esta página no contiene registros guardados. El historial anterior sigue siendo desconocido.",
  "fr": "Aucun enregistrement sur cette page. L’historique antérieur reste inconnu.",
  "ja": "このページに保存記録はありません。それ以前の履歴は不明です。",
  "ko": "이 페이지에 저장된 기록이 없습니다. 이전 이력은 여전히 알 수 없습니다."
 },
 "unresolved": {
  "en": "Later recovery not observed",
  "zh-CN": "尚未观察到后续恢复",
  "zh-TW": "尚未觀察到後續恢復",
  "de": "Spätere Wiederherstellung nicht beobachtet",
  "es": "Recuperación posterior no observada",
  "fr": "Rétablissement ultérieur non observé",
  "ja": "その後の回復は未観測",
  "ko": "이후 복구 관찰 없음"
 },
 "recovered": {
  "en": "Recovery observed for this operation",
  "zh-CN": "已观察到此操作恢复",
  "zh-TW": "已觀察到此操作恢復",
  "de": "Wiederherstellung dieses Vorgangs beobachtet",
  "es": "Recuperación de esta operación observada",
  "fr": "Rétablissement de cette opération observé",
  "ja": "この操作の回復を観測",
  "ko": "이 작업의 복구 관찰됨"
 },
 "generation": {
  "en": "Source generation",
  "zh-CN": "来源代际",
  "zh-TW": "來源代際",
  "de": "Quellgeneration",
  "es": "Generación del origen",
  "fr": "Génération de la source",
  "ja": "受信元の世代",
  "ko": "원본 세대"
 },
 "stage": {
  "en": "Operation",
  "zh-CN": "操作阶段",
  "zh-TW": "操作階段",
  "de": "Vorgang",
  "es": "Operación",
  "fr": "Opération",
  "ja": "操作",
  "ko": "작업"
 },
 "reason": {
  "en": "Verified source removal reason",
  "zh-CN": "已核实的来源清理原因",
  "zh-TW": "已核實的來源清理原因",
  "de": "Bestätigter Löschgrund der Quelle",
  "es": "Motivo verificado de eliminación en el origen",
  "fr": "Motif vérifié de suppression à la source",
  "ja": "確認済みの受信元削除理由",
  "ko": "확인된 원본 정리 사유"
 },
 "reasonAt": {
  "en": "Source decision time",
  "zh-CN": "来源作出清理决定的时间",
  "zh-TW": "來源作出清理決定的時間",
  "de": "Entscheidungszeit der Quelle",
  "es": "Hora de decisión del origen",
  "fr": "Heure de décision de la source",
  "ja": "受信元の判断時刻",
  "ko": "원본 결정 시각"
 },
 "first": {
  "en": "First observed",
  "zh-CN": "首次观察时间",
  "zh-TW": "首次觀察時間",
  "de": "Erstmals beobachtet",
  "es": "Primera observación",
  "fr": "Première observation",
  "ja": "最初の観測",
  "ko": "최초 관찰"
 },
 "last": {
  "en": "Last observed",
  "zh-CN": "最近观察时间",
  "zh-TW": "最近觀察時間",
  "de": "Zuletzt beobachtet",
  "es": "Última observación",
  "fr": "Dernière observation",
  "ja": "最後の観測",
  "ko": "최근 관찰"
 },
 "started": {
  "en": "Last operation started",
  "zh-CN": "最近操作开始时间",
  "zh-TW": "最近操作開始時間",
  "de": "Letzter Vorgang begonnen",
  "es": "Inicio de la última operación",
  "fr": "Début de la dernière opération",
  "ja": "最後の操作開始",
  "ko": "최근 작업 시작"
 },
 "retryUntil": {
  "en": "Largest observed retry deadline",
  "zh-CN": "已观察到的最晚重试截止",
  "zh-TW": "已觀察到的最晚重試截止",
  "de": "Späteste beobachtete Wiederholungsfrist",
  "es": "Último plazo de reintento observado",
  "fr": "Échéance de nouvel essai la plus tardive observée",
  "ja": "観測された最も遅い再試行期限",
  "ko": "관찰된 최종 재시도 기한"
 },
 "recoveredAt": {
  "en": "Recovery observed at",
  "zh-CN": "恢复观察时间",
  "zh-TW": "恢復觀察時間",
  "de": "Wiederherstellung beobachtet am",
  "es": "Recuperación observada a las",
  "fr": "Rétablissement observé à",
  "ja": "回復を観測した時刻",
  "ko": "복구 관찰 시각"
 },
 "count": {
  "en": "Recorded observations",
  "zh-CN": "已记录的观察次数",
  "zh-TW": "已記錄的觀察次數",
  "de": "Gespeicherte Beobachtungen",
  "es": "Observaciones registradas",
  "fr": "Observations enregistrées",
  "ja": "記録された観測数",
  "ko": "기록된 관찰 수"
 },
 "checks": {
  "en": "checks",
  "zh-CN": "次检查",
  "zh-TW": "次檢查",
  "de": "Prüfungen",
  "es": "comprobaciones",
  "fr": "vérifications",
  "ja": "確認",
  "ko": "검사"
 },
 "attempts": {
  "en": "attempts",
  "zh-CN": "次尝试",
  "zh-TW": "次嘗試",
  "de": "Versuche",
  "es": "intentos",
  "fr": "tentatives",
  "ja": "試行",
  "ko": "시도"
 },
 "deadlines": {
  "en": "deadline extensions",
  "zh-CN": "次截止延长",
  "zh-TW": "次截止延長",
  "de": "Fristverlängerungen",
  "es": "ampliaciones del plazo",
  "fr": "prolongations d’échéance",
  "ja": "期限延長",
  "ko": "기한 연장"
 },
 "status": {
  "en": "Source status check",
  "zh-CN": "来源状态检查",
  "zh-TW": "來源狀態檢查",
  "de": "Quellstatusprüfung",
  "es": "Comprobación de estado del origen",
  "fr": "Vérification de l’état de source",
  "ja": "受信元の状態確認",
  "ko": "원본 상태 검사"
 },
 "deadline": {
  "en": "Persisted source retry deadline",
  "zh-CN": "持久来源重试截止",
  "zh-TW": "持久來源重試截止",
  "de": "Gespeicherte Wiederholungsfrist der Quelle",
  "es": "Plazo persistido de reintento del origen",
  "fr": "Échéance persistante de nouvel essai de source",
  "ja": "永続化された受信元の再試行期限",
  "ko": "저장된 원본 재시도 기한"
 },
 "list": {
  "en": "Source polling",
  "zh-CN": "来源轮询",
  "zh-TW": "來源輪詢",
  "de": "Quellabruf",
  "es": "Consulta del origen",
  "fr": "Relève de la source",
  "ja": "受信元のポーリング",
  "ko": "원본 폴링"
 },
 "message": {
  "en": "Notification metadata read",
  "zh-CN": "通知元数据读取",
  "zh-TW": "通知中繼資料讀取",
  "de": "Lesen der Benachrichtigungsmetadaten",
  "es": "Lectura de metadatos de notificación",
  "fr": "Lecture des métadonnées de notification",
  "ja": "通知メタデータの読み取り",
  "ko": "알림 메타데이터 읽기"
 },
 "download": {
  "en": "Message download",
  "zh-CN": "邮件下载",
  "zh-TW": "郵件下載",
  "de": "Nachrichtendownload",
  "es": "Descarga de mensaje",
  "fr": "Téléchargement du message",
  "ja": "メールのダウンロード",
  "ko": "메일 다운로드"
 },
 "native": {
  "en": "Native delivery reconciliation",
  "zh-CN": "本地投递核对",
  "zh-TW": "本機投遞核對",
  "de": "Abgleich der lokalen Zustellung",
  "es": "Conciliación de entrega local",
  "fr": "Vérification de la livraison locale",
  "ja": "ローカル配送の照合",
  "ko": "로컬 전달 대조"
 },
 "ack": {
  "en": "Source delivery acknowledgement",
  "zh-CN": "来源交付确认",
  "zh-TW": "來源交付確認",
  "de": "Zustellbestätigung an die Quelle",
  "es": "Confirmación de entrega al origen",
  "fr": "Confirmation de livraison à la source",
  "ja": "受信元への配信確認",
  "ko": "원본 전달 확인"
 },
 "cleanup": {
  "en": "Local staging cleanup",
  "zh-CN": "本地暂存清理",
  "zh-TW": "本機暫存清理",
  "de": "Lokale Zwischenspeicherbereinigung",
  "es": "Limpieza del almacenamiento local temporal",
  "fr": "Nettoyage du stockage temporaire local",
  "ja": "ローカル一時保存の削除",
  "ko": "로컬 임시 저장 정리"
 },
 "retention": {
  "en": "Delivered-copy retention window elapsed",
  "zh-CN": "已交付副本保留窗口结束",
  "zh-TW": "已交付副本保留窗口結束",
  "de": "Aufbewahrungsfrist zugestellter Kopien abgelaufen",
  "es": "Plazo de conservación de la copia entregada finalizado",
  "fr": "Délai de conservation de la copie livrée écoulé",
  "ja": "配信済みコピーの保持期間が終了",
  "ko": "전달된 사본의 보관 기간 종료"
 },
 "pressure": {
  "en": "Delivered copy removed under capacity pressure",
  "zh-CN": "因容量压力清理已交付副本",
  "zh-TW": "因容量壓力清理已交付副本",
  "de": "Zugestellte Kopie wegen Kapazitätsdruck gelöscht",
  "es": "Copia entregada eliminada por falta de capacidad",
  "fr": "Copie livrée supprimée pour libérer de la capacité",
  "ja": "容量不足により配信済みコピーを削除",
  "ko": "용량 부족으로 전달된 사본 정리"
 },
 "noticeErrors": {
  "en": "Notification metadata errors",
  "zh-CN": "通知元数据错误分类",
  "zh-TW": "通知中繼資料錯誤分類",
  "de": "Fehler der Benachrichtigungsmetadaten",
  "es": "Errores de metadatos de notificación",
  "fr": "Erreurs de métadonnées de notification",
  "ja": "通知メタデータのエラー",
  "ko": "알림 메타데이터 오류"
 },
 "episodes": {
  "en": "Saved fault episodes",
  "zh-CN": "已保存的故障记录",
  "zh-TW": "已儲存的故障記錄",
  "de": "Gespeicherte Fehlervorgänge",
  "es": "Episodios de fallo guardados",
  "fr": "Épisodes d’erreur enregistrés",
  "ja": "保存された障害記録",
  "ko": "저장된 장애 기록"
 },
 "recorded": {
  "en": "This source check was recorded.",
  "zh-CN": "本次来源检查已记录。",
  "zh-TW": "本次來源檢查已記錄。",
  "de": "Diese Quellprüfung wurde gespeichert.",
  "es": "Esta comprobación del origen se ha registrado.",
  "fr": "Cette vérification de source a été enregistrée.",
  "ja": "今回の受信元確認を記録しました。",
  "ko": "이번 원본 검사를 기록했습니다."
 },
 "unrecorded": {
  "en": "History recording is unavailable; the observed source state is shown separately.",
  "zh-CN": "历史记录保存不可用；已观察到的来源状态另行显示。",
  "zh-TW": "歷史記錄儲存不可用；已觀察到的來源狀態另行顯示。",
  "de": "Verlauf kann nicht gespeichert werden; beobachteter Quellstatus wird separat angezeigt.",
  "es": "No se puede guardar el historial; el estado observado del origen se muestra por separado.",
  "fr": "L’enregistrement est indisponible ; l’état observé de la source est affiché séparément.",
  "ja": "履歴を保存できません。観測済みの受信元状態は別に表示します。",
  "ko": "이력을 저장할 수 없습니다. 관찰된 원본 상태는 별도로 표시합니다."
 },
 "localWait": {
  "en": "Waiting for an earlier observed retry deadline; no new remote rejection is counted.",
  "zh-CN": "等待此前观察到的重试截止；未计为新的远端拒绝。",
  "zh-TW": "等待此前觀察到的重試截止；未計為新的遠端拒絕。",
  "de": "Warten auf eine bereits beobachtete Frist; keine neue entfernte Ablehnung gezählt.",
  "es": "Se espera un plazo ya observado; no se cuenta un nuevo rechazo remoto.",
  "fr": "Attente d’une échéance déjà observée ; aucun nouveau refus distant n’est compté.",
  "ja": "以前に観測した再試行期限を待機中です。新しいリモート拒否として数えません。",
  "ko": "이전에 관찰한 재시도 기한을 기다립니다. 새로운 원격 거부로 계산하지 않습니다."
 }
};
const historyWord=key=>sourceHistoryWords[key]?.[language]??sourceHistoryWords[key]?.en??rt(21);
const sourceHistoryStages={status:'status','retry-deadline':'deadline',list:'list',message:'message',download:'download',native:'native',ack:'ack',cleanup:'cleanup'};
const sourceHistoryUnits={checks:'checks',attempts:'attempts','deadline-extensions':'deadlines'};
const sourceHistoryReasons={'retention-window-elapsed':'retention','capacity-pressure':'pressure'};
const sourceHistoryUUID=value=>typeof value==='string'&&/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/.test(value)?value:'';
const sourceHistoryID=value=>typeof value==='string'&&/^[1-9][0-9]{0,18}$/.test(value)&&BigInt(value)<=9223372036854775807n;
let sourceHistoryPage={entries:[],next_before:''},sourceHistoryRead=false,sourceHistoryBusy=false,sourceHistoryError=false;
function cleanHistoryEntry(value){
 if(!value||typeof value!=='object'||Array.isArray(value)||!sourceHistoryID(value.id))throw Error('history');
 const knownTime=x=>typeof x==='string'&&Number.isFinite(Date.parse(x))?x:null;
 const stage=Object.hasOwn(sourceHistoryStages,value.stage)?value.stage:'unknown';
 const category=typeof value.category==='string'&&Object.hasOwn(runtimeErrorKeys,value.category)?value.category:'unknown-error';
 const reason=category==='source-copy-expired'&&Object.hasOwn(sourceHistoryReasons,value.reason)&&knownTime(value.source_reason_at)?value.reason:'unknown';
 const recovered=knownTime(value.recovered_at),state=value.recovered_at===null?'unresolved':recovered&&stage!=='unknown'&&value.recovery_stage===stage?'recovered':'unknown';
 return {id:value.id,source_id:sourceHistoryUUID(value.source_id),generation:sourceHistoryUUID(value.generation),stage,category,reason,
  source_reason_at:reason==='unknown'?null:value.source_reason_at,first_observed_at:knownTime(value.first_observed_at),last_observed_at:knownTime(value.last_observed_at),
  last_started_at:knownTime(value.last_started_at),retry_until:category==='source-rate-limited'?knownTime(value.retry_until):null,
  observations:Number.isSafeInteger(value.observations)&&value.observations>0?value.observations:null,
  count_unit:Object.hasOwn(sourceHistoryUnits,value.count_unit)?value.count_unit:'unknown',recovered_at:state==='recovered'?recovered:null,recovery_state:state};
}
function renderSourceHistory(){
 let root=$('source-history');if(!root){root=create('section');root.id='source-history';$('runtime-sources').after(root);}
 root.replaceChildren(create('h3',historyWord('title')),create('p',historyWord('scope')));
 const current=create('div');current.id='source-history-current';
 for(const source of runtimeSources){
  const card=create('article');card.className='guide';card.append(create('h4','Source ID: '+(sourceHistoryUUID(source.id)||rt(21))),
   create('p',historyWord('generation')+': '+(sourceHistoryUUID(source.generation)||rt(21))),
   create('p',historyWord('noticeErrors')+': '+runtimeErrorCounts(source.local?.notice_error_counts)));
  const history=source.history_check==='observed'?source.history:null;
  card.append(create('p',historyWord('episodes')+': '+runtimeCount(history?.episodes)+' · '+historyWord('recovered')+': '+runtimeCount(history?.recovery_observed)+' · '+historyWord('unresolved')+': '+runtimeCount(history?.recovery_unobserved)));
  card.append(create('p',source.history_recording_check==='recorded'?historyWord('recorded'):source.history_recording_check==='local-retry-wait'?historyWord('localWait'):source.history_recording_check==='unavailable'?historyWord('unrecorded'):rt(21)));
  current.append(card);
 }
 root.append(current);
 const read=create('button',historyWord('read'));read.id='source-history-read';read.type='button';read.disabled=sourceHistoryBusy;read.addEventListener('click',()=>void loadSourceHistory());
 const more=create('button',historyWord('more'));more.id='source-history-more';more.type='button';more.disabled=sourceHistoryBusy||!sourceHistoryPage.next_before;more.addEventListener('click',()=>void loadSourceHistory(true));
 root.append(read,more);
 const status=create('p',sourceHistoryBusy?rt(22):sourceHistoryError?t('loadFailed'):!sourceHistoryRead?historyWord('notRead'):sourceHistoryPage.entries.length?'':historyWord('empty'));
 status.id='source-history-status';status.setAttribute('role','status');status.setAttribute('aria-live','polite');root.append(status);
 const entries=create('div');entries.id='source-history-entries';
 for(const item of sourceHistoryPage.entries){
  const card=create('article');card.className='guide';card.dataset.historyId=item.id;
  card.append(create('h4',runtimeErrorText(item.category)+' · '+(item.recovery_state==='unknown'?rt(21):historyWord(item.recovery_state))));
  const details=create('dl'),row=(label,value)=>details.append(create('dt',label),create('dd',String(value)));
  row('Source ID',item.source_id||rt(21));row(historyWord('generation'),item.generation||rt(21));row(historyWord('stage'),historyWord(sourceHistoryStages[item.stage]));
  row(historyWord('reason'),historyWord(sourceHistoryReasons[item.reason]));row(historyWord('reasonAt'),runtimeTime(item.source_reason_at));
  row(historyWord('first'),runtimeTime(item.first_observed_at));row(historyWord('last'),runtimeTime(item.last_observed_at));row(historyWord('started'),runtimeTime(item.last_started_at));
  row(historyWord('retryUntil'),runtimeTime(item.retry_until));row(historyWord('count'),runtimeCount(item.observations)+' · '+historyWord(sourceHistoryUnits[item.count_unit]));
  row(historyWord('recoveredAt'),runtimeTime(item.recovered_at));card.append(details);entries.append(card);
 }
 root.append(entries);
}
async function loadSourceHistory(older=false){
 if(sourceHistoryBusy)return;const before=older?sourceHistoryPage.next_before:'';if(older&&!sourceHistoryID(before))return;
 sourceHistoryBusy=true;sourceHistoryError=false;renderSourceHistory();
 try{
  const query=new URLSearchParams({limit:'25'});if(before)query.set('before',before);
  const response=await fetch('/api/ingress/history?'+query.toString(),{credentials:'same-origin',cache:'no-store',signal:AbortSignal.timeout(10000)});
  if(response.status===401){location.assign('/login');throw Error('session');}if(!response.ok)throw Error('history');
  const value=await response.json();if(!value||!Array.isArray(value.entries)||value.entries.length>25||value.pre_migration_history_unknown!==true)throw Error('history');
  const entries=value.entries.map(cleanHistoryEntry);let previous=before?BigInt(before):9223372036854775808n;
  for(const item of entries){if(BigInt(item.id)>=previous)throw Error('history');previous=BigInt(item.id);}
  if(value.next_before!==''&&(!sourceHistoryID(value.next_before)||!entries.length||value.next_before!==entries.at(-1).id))throw Error('history');
  sourceHistoryPage={entries,next_before:value.next_before};sourceHistoryRead=true;
 }catch{sourceHistoryPage={entries:[],next_before:''};sourceHistoryError=true;}
 finally{sourceHistoryBusy=false;renderSourceHistory();}
}

const sourceOriginWords={"en":["Source address","Use as saved source address"],"zh-CN":["来源地址","填入方案的来源地址"],"zh-TW":["來源位址","填入方案的來源位址"],"de":["Quelladresse","Als gespeicherte Quelladresse übernehmen"],"es":["Dirección de origen","Usar como dirección de origen guardada"],"fr":["Adresse de la source","Utiliser comme adresse de source enregistrée"],"ja":["ソースのアドレス","プランのソースアドレスに入力"],"ko":["소스 주소","계획의 소스 주소로 입력"]};
function renderRuntime(){
 $('runtime-title').textContent=rt(0);$('runtime-note').textContent=rt(1)+' '+runtimeDetail('pollIntervalNote');$('runtime-refresh').textContent=rt(2);$('runtime-refresh').disabled=runtimeBusy;
 $('runtime-status').textContent=runtimeBusy?rt(22):runtimeError?rt(4):runtimeSources.length?'':rt(3);
 const states={observed:13,unavailable:14,'configuration-changed':15,'authentication-failed':16,'identity-changed':17};
 const observedState=value=>rt(Object.hasOwn(states,value)?states[value]:21);
  const cards=runtimeSources.map(v=>{const card=create('article'),title=create('h3',`${v.provider==='worker-r2'?'Cloudflare Worker + R2':'VPS'} · ${rt(v.mode==='active'?11:v.mode==='draining'?12:21)}`),details=create('dl');
  card.append(title,create('p',(v.domains||[]).join(', ')));const row=(label,value)=>details.append(create('dt',label),create('dd',String(value)));
   const cloudStates={'rate-limited':'rateLimited','source-missing':'sourceMissing','source-expired':'sourceExpired'};
   row('Source ID',v.id||rt(21));if(v.origin){const ow=sourceOriginWords[language]||sourceOriginWords.en,use=create('button',ow[1]);use.type='button';use.disabled=busy||$('inbound').value!==v.provider||$('source_url').value===v.origin;use.addEventListener('click',()=>{$('source_url').value=v.origin;$('source_url').dispatchEvent(new Event('input',{bubbles:true}));renderRuntime();});details.append(create('dt',ow[0]),create('dd',v.origin),create('dd'));details.lastChild.append(use);}row(t('checkSource'),v.cloud_check==='unreachable'?verificationWord('sourceUnreachable'):Object.hasOwn(cloudStates,v.cloud_check)?runtimeDetail(cloudStates[v.cloud_check]):observedState(v.cloud_check));row(rt(5),runtimeTime(v.local?.last_poll));
   row(runtimeDetail('lastAttempt'),runtimeTime(v.local?.last_attempt));row(runtimeDetail('pollInterval'),runtimeInterval(v.local?.last_interval_seconds));
   row(runtimeDetail('nextPoll'),runtimeTime(v.local?.next_poll));row(runtimeDetail('retryAfter'),runtimeTime(v.local?.retry_after));row(runtimeDetail('failureCount'),runtimeCount(v.local?.failure_count));
   row(runtimeDetail('pollError'),v.local?runtimeErrorText(v.local.poll_error):rt(21));row(rt(6),v.local?`${runtimeCount(v.local.backlog)} / ${runtimeCount(v.local.task_errors)}`:rt(21));
   row(runtimeDetail('nextTaskAttempt'),runtimeTime(v.local?.next_attempt));row(runtimeDetail('taskErrorCounts'),runtimeErrorCounts(v.local?.error_counts));
   row(rt(7),v.cloud?`${runtimeCount(v.cloud.used_bytes)} / ${runtimeCount(v.cloud.capacity_bytes)}${v.cloud.alert?' · '+({en:'Capacity or admission limit','zh-CN':'容量或接收上限','zh-TW':'容量或接收上限',de:'Kapazitäts- oder Annahmegrenze',es:'Límite de capacidad o recepción',fr:'Limite de capacité ou réception',ja:'容量または受信上限',ko:'용량 또는 수신 한도'}[language]||'Capacity or admission limit'):''}`:rt(21));row(t('deliveredDays'),runtimeCount(v.cloud?.delivered_days,1));
   const routeRevision=v.local?.route_observed_at?runtimeCount(v.local.route_revision):rt(21);
   row(rt(8),v.local?.route_error?routeRevision+' · '+routeErrorText(v.local.route_error):routeRevision);
   if(v.provider==='worker-r2'){const rw=ruleReadWords[language]||ruleReadWords.en;row(rw[0],v.rule_read==='not-configured'?rw[1]:observedState(v.rule_read));}
   row(rt(9),v.cloud?rt(v.cloud.notifications==='configured'?18:v.cloud.notifications==='unconfigured'?19:v.cloud.notifications==='configuration-error'?20:21):rt(21));row(rt(23),runtimeCount(v.local?.expired_notices));row(rt(10),rt(21));card.append(details);return card;});
 $('runtime-sources').replaceChildren(...cards);
 renderSourceHistory();
}
async function loadRuntime(){
 if(runtimeBusy)return;runtimeBusy=true;runtimeError=false;renderRuntime();
 try{const response=await fetch('/api/ingress',{credentials:'same-origin',cache:'no-store',signal:AbortSignal.timeout(10000)});if(response.status===401){location.assign('/login');throw Error('session');}if(!response.ok)throw Error('unavailable');const result=await response.json();runtimeSources=Array.isArray(result.sources)?result.sources:[];}catch{runtimeError=true;runtimeSources=[];}finally{runtimeBusy=false;renderRuntime();}
}
const checksLinkWords={"en":"Runtime checks and recorded history","zh-CN":"运行检查与已记录历史","zh-TW":"執行環境檢查與已記錄歷史","de":"Laufzeitprüfungen und gespeicherter Verlauf","es":"Comprobaciones del entorno e historial guardado","fr":"Vérifications de l’environnement et historique enregistré","ja":"実行環境の確認と記録済み履歴","ko":"실행 환경 확인 및 기록된 내역"};
function render(){
 document.documentElement.lang=language;$('language').value=language;
 for(const e of document.querySelectorAll('[data-word]'))e.textContent=t(e.dataset.word);
 $('inbound-label').textContent=inboundNames[language]||inboundNames.en;
 for(const [id,index]of Object.entries({title:'title',intro:'intro',save:'save',reload:'reload',back:'back'}))$(id).textContent=t(index);$('back').href='/?lang='+encodeURIComponent(language);
 $('checks-link').textContent=checksLinkWords[language]||checksLinkWords.en;$('checks-link').href='/setup/checks?lang='+encodeURIComponent(language);
 $('canary-link').textContent=(setupCanaryWords[language]||setupCanaryWords.en).link;$('canary-link').href='/setup/canary?lang='+encodeURIComponent(language);
 $('inbound-verification-link').textContent=(setupInboundWords[language]||setupInboundWords.en).link;$('inbound-verification-link').href='/setup/inbound?lang='+encodeURIComponent(language);
 $('source-switch-link').textContent=(sourceSwitchWords[language]||sourceSwitchWords.en).link;$('source-switch-link').href='/setup/source-switch?lang='+encodeURIComponent(language);
 $('status').className=statusKey===null||statusKey==='saved'?'':'error';
 $('status').textContent=statusKey===null?'':statusKey==='draft-unknown'?(draftUnknownWords[language]||draftUnknownWords.en):statusKey==='draft-changed'?(draftChangedWords[language]||draftChangedWords.en):t(statusKey);$('revision').textContent=`${t('revision')} ${revision}`;
 $('outbound-runtime').textContent=(outboundRuntimeWords[language]||outboundRuntimeWords.en)[outboundRuntime==='not-configured'?0:outboundRuntime==='unverified'?1:2];
 $('outbound-refresh').textContent=outboundRefreshWords[language]||outboundRefreshWords.en;$('outbound-refresh').disabled=busy;
 const directReceiving=$('inbound').value==='direct';$('direct-inbound-option').textContent=(directInbound[language]||directInbound.en)[0];$('vps-direct-option').textContent=(vpsDirect[language]||vpsDirect.en)[0];$('cloud-fields').hidden=directReceiving;$('cloud-limits').hidden=directReceiving;$('notification-section').hidden=directReceiving;$('retention-guide').hidden=directReceiving;
 for(const key of ['source_url','ingress_secret_ref','notification_url','notification_secret_ref','cloud_bytes','delivered_days'])$(key).disabled=directReceiving;
 for(const id of ['inbound','provider','tls'])$(id).options[0].textContent=t('select');
 $('secret-guide').textContent=guide('secretGuide');$('secret-guide').hidden=$('provider').value==='direct';$('smtp-fields').hidden=$('provider').value==='direct';$('direct-option').textContent=(directGuide[language]||directGuide.en)[0];$('retention-guide').textContent=guide('retentionGuide');$('notification-guide').textContent=guide('notificationGuide');$('notification-origin-label').textContent=(notificationAddressWords[language]||notificationAddressWords.en)[0];$('notification-path').textContent=(notificationAddressWords[language]||notificationAddressWords.en)[1];$('quota-guide').textContent=guide('quotaGuide');
 const inbound=$('inbound-guide');inbound.replaceChildren();if(flows[$('inbound').value])inbound.append(flowDiagram($('inbound').value,'flowInbound'));
 if(directReceiving){inbound.append(create('p',(directInbound[language]||directInbound.en)[1]));}
 else if($('inbound').value==='vps-direct'){inbound.append(create('p',(vpsDirect[language]||vpsDirect.en)[1]));}
 else if($('inbound').value){inbound.append(create('p',guide($('inbound').value==='worker-r2'?'workerGuide':'vpsGuide')));
  link(inbound,'Cloudflare Routing','https://developers.cloudflare.com/email-service/get-started/route-emails/');
  link(inbound,'Routing · 25 MiB · 200','https://developers.cloudflare.com/email-service/platform/limits/');
  if($('inbound').value==='worker-r2'){link(inbound,'R2 Standard · 10 GB-month · A 1M · B 10M','https://developers.cloudflare.com/r2/pricing/');link(inbound,'R2','https://developers.cloudflare.com/r2/get-started/');}
 }
 const outbound=$('outbound-guide');outbound.replaceChildren();if(flows['out-'+$('provider').value])outbound.append(flowDiagram('out-'+$('provider').value,'flowOutbound'));if($('provider').value==='direct'){outbound.append(create('p',(directGuide[language]||directGuide.en)[1]));}
 else if($('provider').value){outbound.append(create('p',guide($('provider').value==='resend'?'resendGuide':'smtpGuide')));
  if($('provider').value==='resend'){link(outbound,'Resend SMTP','https://resend.com/docs/send-with-smtp');link(outbound,'Resend Free','https://resend.com/docs/knowledge-base/account-quotas-and-limits');link(outbound,'Resend · AUP','https://resend.com/legal/acceptable-use');}
  else {link(outbound,'eusend SMTP','https://eusend.dev/docs/smtp');link(outbound,'eusend Free','https://eusend.dev/pricing');}
 }
 if($('provider').value)outbound.append(create('p',deliveryRisk[language]||deliveryRisk.en));
 const keys=['source','limits','cloud_storage','routing','local_delivery','outbound','notification','account_quota'];const statuses={missing:'stateMissing',pending:'statePending',unknown:'stateUnknown',passed:'statePassed',failed:'stateFailed','not-configured':'stateNotConfigured'};
 $('checks').replaceChildren(...keys.map((key,i)=>create('li',`${key==='source'?(inboundNames[language]||inboundNames.en):t(['checkSource','checkLimits','checkCloudStorage','checkRouting','checkLocalDelivery','checkOutbound','checkNotification','checkAccountQuota'][i])}: ${checks[key]==='not-applicable'?(notApplicable[language]||notApplicable.en):t(statuses[checks[key]]??'stateUnknown')}`)));
 $('save').disabled=busy||draftUnconfirmed;$('reload').disabled=busy;renderRuntime();renderDNS();renderVPSProbe();renderOutboundProbe();renderSendingDNS();renderQueue();renderOutboundResults();renderWorker();renderRelay();renderVPS();renderOutboundApply();renderVerification();renderWizard();
}
// One step is shown at a time; every step stays reachable for re-entry.
// Step states come only from server checks (never from the browser) and are
// shown as unconfigured, pending, passed, failed, unknown or not applicable.
const stepKeys=['inbound','prerequisites','limits','deploy','outbound','verify'];
const stepTitles={inbound:'stepInbound',prerequisites:'stepPrerequisites',limits:'stepLimits',deploy:'stepDeploy',outbound:'stepOutbound',verify:'stepVerify'};
let currentStep=Math.max(0,stepKeys.indexOf(location.hash.slice(6))),checksReadAt=null;
function stepState(key){
 const draft=savedDraft?JSON.parse(savedDraft):{},direct=draft.inbound==='direct';
 if(verification){
  const ids={inbound:['draft'],prerequisites:['inbound_configuration','dns','source_access','routing_access','dependencies'],limits:['limits'],deploy:['inbound_configuration','dependencies','source_access','routing_access','cloud_storage','routing','local_delivery'],outbound:['outbound_configuration','outbound_delivery']}[key];
  const selected=verification.checks.filter(item=>ids?ids.includes(item.id):item.required),states=selected.map(item=>item.state);
  if(states.length)return ['failed','missing','unknown','pending'].find(state=>states.includes(state))||(states.every(state=>state==='not-applicable')?'not-applicable':states.every(state=>state==='passed'||state==='not-applicable')?'passed':'unknown');
 }
 switch(key){
  case 'inbound':return draft.inbound?'pending':'missing';
  case 'prerequisites':return checks.source||'unknown';
  case 'limits':return checks.limits||'unknown';
  case 'deploy':return !draft.inbound?'missing':direct?'not-applicable':checks.routing||'unknown';
  case 'outbound':return checks.outbound||'unknown';
  default:return checks.local_delivery||'unknown';
 }
}
function stateText(state){return state==='not-applicable'?t('stateNotApplicable'):t(({missing:'stateMissing',pending:'statePending',unknown:'stateUnknown',passed:'statePassed',failed:'stateFailed','not-configured':'stateNotConfigured'})[state]||'stateUnknown');}
function showStep(index){currentStep=Math.min(stepKeys.length-1,Math.max(0,index));history.replaceState(null,'','#step-'+stepKeys[currentStep]);renderWizard();}
function renderWizard(){
 const list=$('steps');list.replaceChildren(...stepKeys.map((key,i)=>{const item=create('li'),go=create('button',t(stepTitles[key])),state=stepState(key),chip=create('span',stateText(state));go.type='button';go.className=i===currentStep?'primary':'secondary';if(i===currentStep)go.setAttribute('aria-current','step');chip.className='state';chip.dataset.status=state;go.addEventListener('click',()=>showStep(i));item.append(go,chip);return item;}));
 document.querySelectorAll('.wizard-step').forEach(section=>{const key=section.dataset.step,i=stepKeys.indexOf(key),state=stepState(key);section.hidden=i!==currentStep;section.querySelector('.step-count').textContent=t('stepOf',{n:i+1,total:stepKeys.length});const status=section.querySelector('.step-status');status.textContent=stateText(state)+(checksReadAt?' · '+t('checkedAt',{time:checksReadAt.toLocaleString(language)}):'');status.dataset.status=state;});
 const inbound=$('inbound').value,installer=(inbound==='worker-r2'&&workerAvailable)||(['cloud-relay','vps-direct'].includes(inbound)&&vpsAvailable)||(inbound==='vps-direct'&&relayAvailable);
 $('deploy-note').textContent=!inbound?'':inbound==='direct'?t('deployNotNeeded'):installer?'':t('deployUnavailable');$('deploy-note').hidden=!$('deploy-note').textContent;$('secrets-box').hidden=!(installer||(outboundAvailable&&['resend','smtp'].includes($('provider').value)));
 $('prev').disabled=currentStep===0;$('next').disabled=currentStep===stepKeys.length-1;$('unsaved').hidden=!savedDraft||savedDraft===JSON.stringify(collect());
}
$('prev').addEventListener('click',()=>showStep(currentStep-1));$('next').addEventListener('click',()=>showStep(currentStep+1));
$('clear-secrets').addEventListener('click',()=>{clearSecrets();render();});
$('setup-form').addEventListener('input',()=>renderWizard());
function discardVerification(reason=null){verification=null;verificationState=reason;verificationGeneration++;}
const verificationWord=key=>setupVerificationWords[key]?.[language]??setupVerificationWords[key]?.en??setupVerificationWords.unavailable[language];
const verificationReasons={
 'source-unreachable':'sourceUnreachable','source-rate-limited':'sourceRateLimited','source-storage-pressure':'storagePressure',
 'dns-mx-conflict':'mxConflict','dns-target-conflict':'targetConflict','cloudflare-rule-conflict':'routeConflict',
 'direct-deployment-declaration-required':'directDeployment','direct-external-receipt-required':'directPending','direct-server-tls-and-nas-certificate-unverified':'directPending',
 'current-direct-deployment-bound':'currentPolicy','manual-external-public-peer-received':'directObserved','direct-exact-recipient-projection-proved':'directObserved','direct-unique-guid-full-mime-proved':'directObserved',
 'explicit-manual-direct-proof-current':'directObserved','current-direct-mx-addresses-proved':'currentProof','server-tls-and-nas-ca-hostname-verified':'directTLSObserved','current-direct-proof-unavailable':'directCurrentUnknown',
 'current-runtime-policy-bound':'currentPolicy','current-outbound-policy-bound':'currentPolicy',
 'original-source-raw-roundtrip-proved':'currentProof','original-native-stored-proof-current':'currentProof','explicit-activation-proof-current':'currentProof',
 'current-route-original-delivery-proved':'currentProof','original-route-write-and-delivery-proved':'currentProof','current-dns-matches-original-public-proof':'currentProof',
 'independent-final-receiver-observed':'outboundReceiptVerified','current-activation-proof-required':'e2eUnverified',
 'outbound-final-receiver-proof-unconfirmed':'outboundReceiptPending','current-delivery-proof-unavailable':'e2eUnverified','current-runtime-policy-unconfirmed':'limitsUnverified',
 'draft-complete':'draftComplete','draft-incomplete':'completeDraft','limits-not-confirmed':'completeDraft','runtime-limits-unverified':'limitsUnverified',
 'source-not-configured':'sourceMissing','source-configuration-changed':'sourceChanged','source-authentication-failed':'sourceAuthFailed',
 'source-binding-matched':'sourceBindingMatched','source-authenticated':'sourceObserved','source-observation-unavailable':'unavailable',
 'routing-read-observed-write-unverified':'routingReadOnly','routing-authentication-failed':'routingFailed','routing-access-not-configured':'routingUnknown','routing-access-unavailable':'routingUnknown',
 'dependencies-not-observed':'dependenciesUnknown','dependencies-unavailable':'dependenciesUnknown','dependency-observation-stale':'dependenciesUnknown','dependencies-recently-observed':'dependenciesObserved',
 'dns-domain-required':'completeDraft','dns-unavailable':'dnsUnknown','dns-observed-not-route-verified':'dnsObserved','dns-no-receiving-route':'dnsMissing',
 'storage-roundtrip-unverified':'e2eUnverified','recipient-routing-unverified':'e2eUnverified','local-delivery-unverified':'e2eUnverified',
 'historical-delivery-not-verification':'historyNotProof','outbound-delivery-unverified':'e2eUnverified','outbound-not-configured':'outboundMissing',
 'outbound-observation-unavailable':'outboundUnknown','outbound-configuration-unverified':'outboundUnknown','notification-delivery-unverified':'notificationUnverified',
 'authenticated-notification-received':'notificationReceived','notification-expired':'notificationExpired',
 'notification-processing-pending':'notificationPending','notification-observation-unavailable':'notificationObservationUnavailable',
 'notification-not-selected':'notSelected','account-quota-unknown':'quotaUnknown','direct-no-cloud-source':'notApplicable','direct-receiving-unverified':'directUnverified'
};
function validSetupReadiness(result,expectedRevision){
 return result?.revision===expectedRevision&&['enabled','can_enable','inbound_enabled','outbound_verified'].every(key=>typeof result[key]==='boolean')&&
  (!result.enabled||result.can_enable&&result.inbound_enabled&&result.outbound_verified)&&Array.isArray(result.checks)&&result.checks.length>0&&Number.isFinite(Date.parse(result.checked_at));
}
function renderVerification(){
 $('verification-draft-label').textContent=verificationWord('layerDraft');$('verification-note').textContent=verificationWord('note');
 $('verify').textContent=verificationWord(verificationBusy?'checking':'verify');
 const saved=revision>0&&!draftUnconfirmed&&savedDraft===JSON.stringify(collect());
 $('verify').disabled=busy||workerBusy||relayBusy||vpsBusy||!saved;
 $('verification-status').textContent=verificationBusy?verificationWord('checking'):verificationState?verificationWord(verificationState):verification?verificationWord(verification.enabled?'ready':verification.inbound_enabled?'inboundReady':'incomplete')+' '+verificationWord(verification.outbound_verified?'outboundReceiptVerified':'outboundReceiptPending')+' '+t('checkedAt',{time:new Date(verification.checked_at).toLocaleString(language)}):!saved?verificationWord('saveFirst'):'';
 const labels={activation:verificationWord('activationLabel'),draft:verificationWord('draftLabel'),limits:t('checkLimits'),inbound_configuration:verificationWord(collect().inbound==='direct'?'directBindingLabel':'sourceBindingLabel'),public_smtp:verificationWord('directPublicLabel'),tls:verificationWord('directTLSLabel'),dependencies:verificationWord('dependenciesLabel'),dns:verificationWord('dnsLabel'),source_access:verificationWord('accessLabel'),routing_access:verificationWord('routingAccessLabel'),cloud_storage:t('checkCloudStorage'),routing:t('checkRouting'),local_delivery:t('checkLocalDelivery'),outbound_configuration:t('stepOutbound'),outbound_delivery:t('checkOutbound'),notification:t('checkNotification'),account_quota:t('checkAccountQuota')};
 const layers={draft:'layerDraft',configuration:'layerConfig',dependencies:'layerDependencies',dns:'layerDNS',authorization:'layerAuthorization','end-to-end':'layerEndToEnd',notification:'layerNotification',account:'layerAccount'};
 $('verification-checks').replaceChildren(...(verification?.checks||[]).map(check=>{
  const card=create('article');card.className='guide';card.dataset.check=check.id;card.dataset.status=check.state;
  card.append(create('h4',(labels[check.id]||verificationWord('verify'))+': '+stateText(check.state)),create('p',verificationWord(layers[check.layer]||'layerEndToEnd')+' · '+verificationWord(check.required?'required':'information')),create('p',verificationWord(verificationReasons[check.reason]||'unavailable')));
  const stamp=check.observed_at||check.checked_at;if(stamp)card.append(create('p',t('checkedAt',{time:new Date(stamp).toLocaleString(language)})));return card;
 }));
}
$('setup-form').addEventListener('input',()=>{if(savedDraft!==JSON.stringify(collect()))discardVerification('changed');renderVerification();renderWizard();});
for(const id of ['outbound-apply','worker-prepare','worker-commit','relay-prepare','relay-commit','vps-publish','vps-activate','vps-prepare','vps-commit'])$(id).addEventListener('click',()=>{discardVerification('changed');renderVerification();},true);
$('verify').addEventListener('click',async()=>{
 if(busy||workerBusy||relayBusy||vpsBusy||draftUnconfirmed||revision<1||savedDraft!==JSON.stringify(collect()))return;
 discardVerification();const checkGeneration=verificationGeneration,expectedRevision=revision,snapshot=savedDraft;busy=true;verificationBusy=true;render();
 try{const response=await fetch('/api/setup/verify',{method:'POST',credentials:'same-origin',cache:'no-store',headers:{'Content-Type':'application/json'},body:JSON.stringify({revision:expectedRevision}),signal:AbortSignal.timeout(15000)});
  if(response.status===401){location.assign('/login');return;}if(response.status===403)throw Error('forbidden');if(response.status===409)throw Error('conflict');if(!response.ok)throw Error('unavailable');const result=await response.json();
  if(checkGeneration!==verificationGeneration||expectedRevision!==revision||snapshot!==savedDraft||snapshot!==JSON.stringify(collect()))throw Error('changed');
  if(!validSetupReadiness(result,expectedRevision))throw Error('unavailable');
  verification=result;
 }catch(error){verification=null;verificationState=['changed','forbidden','conflict'].includes(error.message)?error.message:'unavailable';}
 finally{busy=false;verificationBusy=false;render();}
});
// Mail-path diagrams per method: [node, edge, node, edge, node...]. A plain
// string is a literal product name; other entries are word keys.
const flows={
 direct:['nodeSender','edgeMxNas','nodeNas','edgeLocal','nodeMailbox'],
 'worker-r2':['nodeSender','edgeMxCloudflare','=Cloudflare Email Routing','edgeInvoke','=Cloudflare Worker','edgeStore','nodeR2','edgePull','nodeNas','edgeLocal','nodeMailbox'],
 'cloud-relay':['nodeSender','edgeMxCloudflare','=Cloudflare Email Routing','edgeForward','nodeVps','edgePull','nodeNas','edgeLocal','nodeMailbox'],
 'vps-direct':['nodeSender','edgeMxVps','nodeVps','edgePull','nodeNas','edgeLocal','nodeMailbox'],
 'out-direct':['nodeClient','edgeSubmit','nodeNas','edgeDirectOut','nodeRecipient'],
 'out-resend':['nodeClient','edgeSubmit','nodeNas','edgeRelayOut','=Resend','edgeProviderOut','nodeRecipient'],
 'out-smtp':['nodeClient','edgeSubmit','nodeNas','edgeRelayOut','nodeProvider','edgeProviderOut','nodeRecipient']
};
function flowDiagram(key,title){
 const figure=create('figure'),list=create('ol');figure.className='mail-flow';list.setAttribute('aria-label',t(title));
 flows[key].forEach((part,i)=>{const item=create('li',part.startsWith('=')?part.slice(1):t(part));item.className=i%2?'flow-edge':'flow-node';list.append(item);});
 figure.append(create('figcaption',t(title)),list,create('p',t('flowCaption')));return figure;
}
const common=['inbound','domain','source_url','ingress_secret_ref','notification_url','notification_secret_ref'];
const smtp=['host','port','tls','username','secret_ref'];const limits=['additional_mailboxes','aliases','mailbox_bytes','messages_per_minute','cloud_bytes','delivered_days'];
function fill(state){discardVerification();clearOutboundProbe();revision=state.revision;const d=state.draft||{};if($('inbound').value!==(d.inbound||'')){vpsProbeGeneration++;vpsProbeBusy=false;vpsProbeResult=null;}if($('domain').value!==(d.domain||'')){dnsGeneration++;dnsBusy=false;dnsResult=null;}for(const key of common)$(key).value=d[key]||'';$('provider').value=d.outbound?.provider||'';for(const key of smtp)$(key).value=d.outbound?.[key]||'';for(const key of limits)$(key).value=d.limits?.[key]||(d.limits_confirmed&&['aliases','additional_mailboxes'].includes(key)?0:'');$('limits_confirmed').checked=!!d.limits_confirmed;requireLimits();savedDraft=JSON.stringify(collect());if(!$('worker-capacity').value)$('worker-capacity').value=d.limits?.cloud_bytes||'';if(!$('relay-capacity').value)$('relay-capacity').value=d.limits?.cloud_bytes||'';if(!$('vps-capacity').value)$('vps-capacity').value=d.limits?.cloud_bytes||'';}
function collect(){const d={outbound:{},limits:{},limits_confirmed:$('limits_confirmed').checked},direct=$('inbound').value==='direct';for(const key of common)d[key]=direct&&['source_url','ingress_secret_ref','notification_url','notification_secret_ref'].includes(key)?'':$(key).value;d.outbound.provider=$('provider').value;for(const key of smtp)d.outbound[key]=key==='port'?Number($(key).value):$(key).value;for(const key of limits)d.limits[key]=direct&&['cloud_bytes','delivered_days'].includes(key)?0:Number($(key).value);return d;}
async function api(method,body){const response=await fetch('/api/setup',{method,credentials:'same-origin',cache:'no-store',signal:AbortSignal.timeout(15000),...(body?{headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}:{})});if(response.status===401){location.assign('/login');throw Error('session');}if(!response.ok)throw Error(response.status===409?'conflict':'unavailable');return response.json();}
async function load(){if(busy)return;busy=true;const current=++generation;statusKey=null;render();try{const result=await api('GET');if(current!==generation)return;if(!words[$('language').value]||!$('language').dataset.chosen)language=words[result.language]?result.language:'en';fill(result.state);draftUnconfirmed=false;checks=result.checks;checksReadAt=new Date();outboundRuntime=result.outbound_status||'unknown';workerAvailable=!!result.worker_install_available;relayAvailable=!!result.relay_install_available;vpsAvailable=!!result.vps_install_available;outboundAvailable=!!result.outbound_configure_available;$('setup-form').hidden=false;$('reload').hidden=true;void loadRuntime();}catch{statusKey='loadFailed';$('setup-form').hidden=true;$('reload').hidden=false;}finally{busy=false;render();}}
$('setup-form').addEventListener('submit',async event=>{event.preventDefault();if(busy||draftUnconfirmed)return;const submitted=collect(),snapshot=JSON.stringify(submitted);busy=true;statusKey=null;render();try{const result=await api('PUT',{revision,draft:submitted});if(snapshot!==JSON.stringify(collect())){draftUnconfirmed=true;savedDraft='';statusKey='draft-changed';$('reload').hidden=false;return;}fill(result.state);if(!outboundBlocked){if(outboundDone){try{$('outbound-operation').value=newWorkerOperation();}catch{$('outbound-operation').value='';}}outboundDone=false;outboundApplyResult=0;}checks=result.checks;checksReadAt=new Date();outboundRuntime=result.outbound_status||'unknown';workerAvailable=!!result.worker_install_available;relayAvailable=!!result.relay_install_available;vpsAvailable=!!result.vps_install_available;outboundAvailable=!!result.outbound_configure_available;statusKey='saved';$('reload').hidden=true;}catch(error){draftUnconfirmed=true;savedDraft='';statusKey=error.message==='conflict'?'draftConflict':'draft-unknown';$('reload').hidden=false;}finally{busy=false;render();}});
$('inbound').addEventListener('change',()=>{vpsProbeGeneration++;vpsProbeBusy=false;vpsProbeResult=null;requireLimits();render();});$('provider').addEventListener('change',()=>{clearOutboundProbe();$('outbound-password').value='';if($('provider').value==='resend'){$('host').value='smtp.resend.com';$('port').value='587';$('tls').value='starttls';$('username').value='resend';$('secret_ref').value='secrets.MAIL_OUTBOUND_PASSWORDS';}else{for(const key of smtp)$(key).value='';if($('provider').value==='smtp')$('secret_ref').value='secrets.MAIL_OUTBOUND_PASSWORDS';}render();});
$('language').addEventListener('change',()=>{language=$('language').value;$('language').dataset.chosen='true';const url=new URL(location.href);url.searchParams.set('lang',language);history.replaceState(null,'',url.pathname+url.search+url.hash);render();});$('reload').addEventListener('click',load);
$('outbound-refresh').addEventListener('click',async()=>{if(busy)return;busy=true;render();try{const result=await api('GET');outboundRuntime=result.outbound_status||'unknown';}catch{outboundRuntime='unknown';}finally{busy=false;render();}});
for(const id of ['host','port','tls'])$(id).addEventListener(id==='tls'?'change':'input',()=>{clearOutboundProbe();renderOutboundProbe();});
$('outbound-probe-check').addEventListener('click',async()=>{if(outboundProbeBusy||busy||!['smtp','resend'].includes($('provider').value))return;const input={host:$('host').value.trim(),port:Number($('port').value),tls:$('tls').value};
 if(!input.host||!Number.isInteger(input.port)||input.port<1||input.port>65535||!['tls','starttls'].includes(input.tls)){outboundProbeResult={invalid:true};renderOutboundProbe();return;}
 const current=++outboundProbeGeneration;outboundProbeBusy=true;outboundProbeResult=null;renderOutboundProbe();
 try{const response=await fetch('/api/setup/outbound-smtp-probe',{method:'POST',credentials:'same-origin',cache:'no-store',headers:{'Content-Type':'application/json'},body:JSON.stringify(input),signal:AbortSignal.timeout(12000)});
  if(response.status===401){location.assign('/login');return;}if(response.status===400){if(current===outboundProbeGeneration)outboundProbeResult={invalid:true};return;}if(!response.ok)throw Error('unavailable');const result=await response.json();
  if(current===outboundProbeGeneration)outboundProbeResult=result.host===input.host&&result.port===input.port&&result.tls===input.tls?result:{error:true};
 }catch(error){if(current===outboundProbeGeneration)outboundProbeResult={error:true,reason:smtpProbeClientReason(error)};}finally{if(current===outboundProbeGeneration){outboundProbeBusy=false;renderOutboundProbe();}}});
$('queue-check').addEventListener('click',async()=>{if(queueBusy||busy)return;queueBusy=true;queueResult=null;renderQueue();try{const response=await fetch('/api/setup/outbound-queue',{method:'POST',credentials:'same-origin',cache:'no-store',signal:AbortSignal.timeout(10000)});if(response.status===401){location.assign('/login');return;}if(!response.ok)throw Error('unavailable');queueResult=await response.json();}catch{queueResult={status:'unknown'};}finally{queueBusy=false;renderQueue();}});
function requireLimits(){for(const key of limits)$(key).required=$('limits_confirmed').checked&&!($('inbound').value==='direct'&&['cloud_bytes','delivered_days'].includes(key));}
$('limits_confirmed').addEventListener('change',requireLimits);
$('runtime-refresh').addEventListener('click',loadRuntime);
$('domain').addEventListener('input',()=>{dnsGeneration++;dnsBusy=false;dnsResult=null;renderDNS();});
$('dns-expected').addEventListener('input',()=>{dnsGeneration++;dnsBusy=false;dnsResult=null;renderDNS();});
$('vps-probe-host').addEventListener('input',()=>{vpsProbeGeneration++;vpsProbeBusy=false;vpsProbeResult=null;renderVPSProbe();});
$('vps-probe-check').addEventListener('click',async()=>{if(vpsProbeBusy||busy||!['cloud-relay','vps-direct','direct'].includes($('inbound').value))return;const host=$('vps-probe-host').value.trim();if(!host){vpsProbeResult={invalid:true};renderVPSProbe();return;}
 const current=++vpsProbeGeneration;vpsProbeBusy=true;vpsProbeResult=null;renderVPSProbe();
 try{const response=await fetch('/api/setup/vps-smtp-probe',{method:'POST',credentials:'same-origin',cache:'no-store',headers:{'Content-Type':'application/json'},body:JSON.stringify({host}),signal:AbortSignal.timeout(12000)});
  if(response.status===401){location.assign('/login');return;}if(response.status===400){if(current===vpsProbeGeneration)vpsProbeResult={invalid:true};return;}if(!response.ok)throw Error('unavailable');const result=await response.json();
  if(current===vpsProbeGeneration)vpsProbeResult=result.host===host?result:{error:true};
 }catch(error){if(current===vpsProbeGeneration)vpsProbeResult={error:true,reason:smtpProbeClientReason(error)};}finally{if(current===vpsProbeGeneration){vpsProbeBusy=false;renderVPSProbe();}}});
for(const id of ['sending-domain','sending-selector'])$(id).addEventListener('input',()=>{sendingDNSGeneration++;sendingDNSBusy=false;sendingDNSResult=null;renderSendingDNS();});
$('sending-dns-check').addEventListener('click',async()=>{if(sendingDNSBusy||busy)return;const domain=$('sending-domain').value.trim(),selector=$('sending-selector').value.trim();if(!domain){sendingDNSResult={invalid:true};renderSendingDNS();return;}
 const current=++sendingDNSGeneration;sendingDNSBusy=true;sendingDNSResult=null;renderSendingDNS();
 try{const response=await fetch('/api/setup/outbound-dns',{method:'POST',credentials:'same-origin',cache:'no-store',headers:{'Content-Type':'application/json'},body:JSON.stringify({domain,selector}),signal:AbortSignal.timeout(10000)});
  if(response.status===401){location.assign('/login');return;}if(response.status===400){if(current===sendingDNSGeneration)sendingDNSResult={invalid:true};return;}if(!response.ok)throw Error('unavailable');const result=await response.json();
  if(current===sendingDNSGeneration)sendingDNSResult=result.domain===domain&&result.selector===selector?result:{spf:'unknown',dmarc:'unknown',dkim:selector?'unknown':'not-configured'};
 }catch{if(current===sendingDNSGeneration)sendingDNSResult={spf:'unknown',dmarc:'unknown',dkim:selector?'unknown':'not-configured'};}finally{if(current===sendingDNSGeneration){sendingDNSBusy=false;renderSendingDNS();}}});
$('dns-check').addEventListener('click',async()=>{if(dnsBusy||busy)return;const domain=$('domain').value.trim(),expected_mx=$('dns-expected').value.trim();if(!domain){dnsResult={status:'invalid'};renderDNS();return;}
 const current=++dnsGeneration;dnsBusy=true;dnsResult=null;renderDNS();
 try{const response=await fetch('/api/setup/dns',{method:'POST',credentials:'same-origin',cache:'no-store',headers:{'Content-Type':'application/json'},body:JSON.stringify({domain,expected_mx}),signal:AbortSignal.timeout(10000)});
  if(response.status===401){location.assign('/login');return;}if(response.status===400){if(current===dnsGeneration)dnsResult={status:'invalid'};return;}if(!response.ok)throw Error('unavailable');const result=await response.json();
  if(current===dnsGeneration)dnsResult=result.domain===domain&&(result.expected_mx||'')===expected_mx?result:{status:'unknown'};
 }catch{if(current===dnsGeneration)dnsResult={status:'unknown'};}finally{if(current===dnsGeneration){dnsBusy=false;renderDNS();}}});
function newWorkerOperation(){const bytes=new Uint8Array(16);crypto.getRandomValues(bytes);return 'cfg-'+Array.from(bytes,v=>v.toString(16).padStart(2,'0')).join('');}
try{$('worker-operation').value=newWorkerOperation();$('relay-operation').value=newWorkerOperation();$('vps-operation').value=newWorkerOperation();$('outbound-operation').value=newWorkerOperation();}catch{$('worker-operation').value='';$('relay-operation').value='';$('vps-operation').value='';$('outbound-operation').value='';}
$('setup-form').addEventListener('input',event=>{if(workerResult!==13&&event.target.id!=='worker-deploy-token'&&event.target.id!=='worker-routing-token'&&event.target.id!=='worker-observation-token')workerResult='';renderWorker();renderVPS();});
$('setup-form').addEventListener('input',()=>renderOutboundApply());
$('outbound-apply').addEventListener('click',async()=>{if(busy||workerBusy||relayBusy||vpsBusy||outboundBlocked||outboundDone||!outboundAvailable||savedDraft!==JSON.stringify(collect()))return;
 const draftAtStart=savedDraft,body={revision,operation_id:$('outbound-operation').value,password:$('outbound-password').value};$('outbound-password').value='';busy=true;outboundApplyResult=5;render();
 try{const response=await fetch('/api/setup/outbound-apply',{method:'POST',credentials:'same-origin',cache:'no-store',headers:{'Content-Type':'application/json'},body:JSON.stringify(body),signal:AbortSignal.timeout(35000)});
  if(response.status===400||response.status===409){outboundApplyResult=7;return;}if(response.status===403){const failure=await response.json();if(failure.error==='outbound-service-forbidden'){outboundApplyResult=10;outboundBlocked=true;return;}throw Error('unknown');}if(!response.ok)throw Error('unknown');const result=await response.json();
  if(draftAtStart!==savedDraft||draftAtStart!==JSON.stringify(collect())||result.enabled!==false||result.state!=='configured')throw Error('unknown');outboundApplyResult=6;outboundDone=true;
 }catch{outboundApplyResult=8;outboundBlocked=true;}finally{body.password='';busy=false;render();}});
// Snapshot only public installation inputs. Credentials are never a comparison
// value or written to storage. Within one wizard visit they stay in their
// fields so later installation steps do not ask for them again; they are
// cleared after the final step succeeds, on request, or when the page is left.
const secretFields=['worker-deploy-token','worker-routing-token','worker-observation-token','relay-reader','relay-control','relay-notification','vps-sshkey','vps-tlskey','vps-routing','vps-destination','outbound-password'];
function clearSecrets(){for(const id of secretFields)$(id).value='';}
addEventListener('pagehide',clearSecrets);
function workerInputs(){return {operation_id:$('worker-operation').value.trim(),account_id:$('worker-account').value.trim(),zone_id:$('worker-zone').value.trim(),worker:$('worker-name').value.trim(),bucket:$('worker-bucket').value.trim(),capacity_bytes:Number($('worker-capacity').value),drain_ids:$('worker-drain').value.split(',').map(v=>v.trim()).filter(Boolean)};}
function relayInputs(){return {operation_id:$('relay-operation').value.trim(),source_id:$('relay-source-id').value.trim(),generation:$('relay-generation').value.trim(),capacity_bytes:Number($('relay-capacity').value),drain_ids:$('relay-drain').value.split(',').map(v=>v.trim()).filter(Boolean),ipv4_only:$('relay-ipv4').checked};}
function vpsInputs(){const value={operation_id:$('vps-operation').value.trim(),ssh_host:$('vps-host').value.trim(),ssh_port:Number($('vps-port').value),ssh_user:$('vps-user').value.trim(),ssh_host_key:$('vps-hostkey').value,tls_certificate:$('vps-cert').value,smtp_hostname:$('vps-smtp').value.trim(),capacity_bytes:Number($('vps-capacity').value),drain_ids:$('vps-drain').value.split(',').map(v=>v.trim()).filter(Boolean),ipv4_only:$('vps-ipv4').checked};if($('inbound').value==='cloud-relay')Object.assign(value,{account_id:$('vps-account').value.trim(),zone_id:$('vps-zone').value.trim(),forward_domain:$('vps-domain').value.trim()});return value;}
async function installWorker(action){if(workerBusy||relayBusy||vpsBusy||busy||savedDraft!==JSON.stringify(collect()))return;workerBusy=true;workerResult='';workerUnknownOperation='';const draftAtStart=savedDraft;renderWorker();
 const inputs=workerInputs(),inputsAtStart=JSON.stringify(inputs),body={revision,action,...inputs,routing_token:$('worker-routing-token').value,observation_token:$('worker-observation-token').value};
 if(action==='prepare')body.deployment_token=$('worker-deploy-token').value;
 try{const response=await fetch('/api/setup/worker-install',{method:'POST',credentials:'same-origin',cache:'no-store',headers:{'Content-Type':'application/json'},body:JSON.stringify(body),signal:AbortSignal.timeout(215000)});
  if(response.status===401){location.assign('/login');return;}if(response.status===409){workerResult=12;return;}if(!response.ok)throw Error('unknown');const result=await response.json();
  if(draftAtStart!==savedDraft||draftAtStart!==JSON.stringify(collect())||inputsAtStart!==JSON.stringify(workerInputs())||result.enabled!==false||result.state!==(action==='prepare'?'prepared':'configured'))throw Error('unknown');workerResult=action==='prepare'?10:11;if(action==='commit')clearSecrets();
 }catch{workerResult=13;workerUnknownOperation=inputs.operation_id;}finally{body.routing_token='';body.observation_token='';body.deployment_token='';workerBusy=false;renderWorker();}}
$('worker-prepare').addEventListener('click',()=>void installWorker('prepare'));
$('worker-commit').addEventListener('click',()=>void installWorker('commit'));
$('setup-form').addEventListener('input',event=>{if(relayResult!==11&&!['relay-reader','relay-control','relay-notification'].includes(event.target.id))relayResult='';renderRelay();});
async function installRelay(action){if(relayBusy||workerBusy||vpsBusy||busy||savedDraft!==JSON.stringify(collect()))return;relayBusy=true;relayResult='';relayUnknownOperation='';const draftAtStart=savedDraft;render();
 const inputs=relayInputs(),inputsAtStart=JSON.stringify(inputs),body={revision,action,...inputs,reader_token:$('relay-reader').value,control_token:$('relay-control').value,notification_token:$('relay-notification').value};
 try{const response=await fetch('/api/setup/relay-install',{method:'POST',credentials:'same-origin',cache:'no-store',headers:{'Content-Type':'application/json'},body:JSON.stringify(body),signal:AbortSignal.timeout(215000)});
  if(response.status===401){location.assign('/login');return;}if(response.status===409){relayResult=10;return;}if(!response.ok)throw Error('unknown');const result=await response.json();
  if(draftAtStart!==savedDraft||draftAtStart!==JSON.stringify(collect())||inputsAtStart!==JSON.stringify(relayInputs())||result.source_id!==inputs.source_id||result.enabled!==false||result.state!==(action==='prepare'?'prepared':'configured'))throw Error('unknown');relayResult=action==='prepare'?8:9;if(action==='commit')clearSecrets();
 }catch{relayResult=11;relayUnknownOperation=inputs.operation_id;}finally{body.reader_token='';body.control_token='';body.notification_token='';relayBusy=false;render();}}
$('relay-source-select').addEventListener('change',()=>{const [source,generation]=$('relay-source-select').value.split(' ');if(source){$('relay-source-id').value=source;$('relay-generation').value=generation;relayResult='';}render();});
$('relay-prepare').addEventListener('click',()=>void installRelay('prepare'));
$('relay-commit').addEventListener('click',()=>void installRelay('commit'));
async function installVPS(action){if(vpsBusy||relayBusy||workerBusy||busy||savedDraft!==JSON.stringify(collect()))return;vpsBusy=true;vpsResult='';vpsUnknownOperation='';const draftAtStart=savedDraft;render();
 const inputs=vpsInputs(),inputsAtStart=JSON.stringify(inputs),body={revision,action,...inputs,ssh_private_key:$('vps-sshkey').value,tls_private_key:$('vps-tlskey').value};
 if($('inbound').value==='cloud-relay')Object.assign(body,{routing_token:$('vps-routing').value,destination_token:$('vps-destination').value});
 try{const response=await fetch('/api/setup/vps-install',{method:'POST',credentials:'same-origin',cache:'no-store',headers:{'Content-Type':'application/json'},body:JSON.stringify(body),signal:AbortSignal.timeout(215000)});
  if(response.status===401){location.assign('/login');return;}if(response.status===409){vpsResult=20;return;}
  if(response.status===400&&(await response.json())?.error==='forwarding-loop'){
   if(draftAtStart===savedDraft&&draftAtStart===JSON.stringify(collect())&&inputsAtStart===JSON.stringify(vpsInputs()))vpsResult='forwarding-loop';
   return;
  }
  if(!response.ok)throw Error('unknown');const result=await response.json();
  if(draftAtStart!==savedDraft||draftAtStart!==JSON.stringify(collect())||inputsAtStart!==JSON.stringify(vpsInputs())||result.enabled!==false||result.state!==({publish:'published',activate:'activated',prepare:'prepared',commit:'configured'})[action])throw Error('unknown');vpsResult=19;if(action==='commit')clearSecrets();
 }catch{vpsResult=21;vpsUnknownOperation=inputs.operation_id;}finally{body.ssh_private_key='';body.tls_private_key='';body.routing_token='';body.destination_token='';vpsBusy=false;render();}}
$('vps-domain').addEventListener('input',()=>{if(vpsResult==='forwarding-loop'){vpsResult='';renderVPS();}});
for(const action of ['publish','activate','prepare','commit'])$('vps-'+action).addEventListener('click',()=>void installVPS(action));
{const requested=new URLSearchParams(location.search).get('lang');if(words[requested]){language=requested;$('language').dataset.chosen='true';}}
render();load();

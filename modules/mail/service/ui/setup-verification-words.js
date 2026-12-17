'use strict';
// Named verification messages; every message has the same eight language keys.
const setupVerificationWords = {
  "sourceUnreachable": {
    "en": "Cannot connect to the mail source. Check its HTTPS address and port.",
    "zh-CN": "无法连接收件来源，请检查 HTTPS 地址和端口。",
    "zh-TW": "無法連線到收件來源，請檢查 HTTPS 位址和連接埠。",
    "de": "Die Mailquelle ist nicht erreichbar. Prüfen Sie HTTPS-Adresse und Port.",
    "es": "No se puede conectar al origen del correo. Revise la dirección HTTPS y el puerto.",
    "fr": "Connexion à la source impossible. Vérifiez l’adresse HTTPS et le port.",
    "ja": "受信元に接続できません。HTTPS アドレスとポートを確認してください。",
    "ko": "메일 수신 소스에 연결할 수 없습니다. HTTPS 주소와 포트를 확인하세요."
  },
  "sourceRateLimited": {
    "en": "The source is limiting requests. Retry later.",
    "zh-CN": "来源限制了请求频率，请稍后重试。",
    "zh-TW": "來源限制了請求頻率，請稍後再試。",
    "de": "Die Quelle begrenzt Anfragen. Versuchen Sie es später erneut.",
    "es": "El origen limita las solicitudes. Vuelva a intentarlo más tarde.",
    "fr": "La source limite les requêtes. Réessayez plus tard.",
    "ja": "受信元がリクエストを制限しています。後で再試行してください。",
    "ko": "수신 소스가 요청을 제한했습니다. 나중에 다시 시도하세요."
  },
  "storagePressure": {
    "en": "Cloud storage cannot accept new mail right now. Check capacity and pending writes.",
    "zh-CN": "云端暂时无法接收新邮件，请检查存储容量和待写入任务。",
    "zh-TW": "雲端暫時無法接收新郵件，請檢查儲存容量和待寫入工作。",
    "de": "Der Cloudspeicher kann derzeit keine neuen E-Mails annehmen. Prüfen Sie die Kapazität und ausstehende Schreibvorgänge.",
    "es": "El almacenamiento en la nube no admite más correo por ahora. Revise la capacidad y las escrituras pendientes.",
    "fr": "Le stockage cloud ne peut plus recevoir de messages pour le moment. Vérifiez la capacité et les écritures en attente.",
    "ja": "現在クラウドに新しいメールを保存できません。容量と保留中の書き込みを確認してください。",
    "ko": "현재 클라우드에서 새 메일을 받을 수 없습니다. 용량과 대기 중인 쓰기 작업을 확인하세요."
  },
  "mxConflict": {
    "en": "MX records conflict with the receiving configuration. Check hosts and priorities.",
    "zh-CN": "MX 记录与收件配置冲突，请检查主机和优先级。",
    "zh-TW": "MX 記錄與收件設定衝突，請檢查主機和優先順序。",
    "de": "Die MX-Einträge widersprechen der Empfangskonfiguration. Prüfen Sie Hosts und Prioritäten.",
    "es": "Los registros MX no coinciden con la configuración de recepción. Revise hosts y prioridades.",
    "fr": "Les enregistrements MX ne correspondent pas aux paramètres de réception. Vérifiez les hôtes et les priorités.",
    "ja": "MX レコードが受信設定と一致しません。ホストと優先度を確認してください。",
    "ko": "MX 레코드가 수신 설정과 충돌합니다. 호스트와 우선순위를 확인하세요."
  },
  "targetConflict": {
    "en": "The MX target address has changed. Verify delivery again.",
    "zh-CN": "MX 目标地址已变更，请重新验证投递。",
    "zh-TW": "MX 目標位址已變更，請重新驗證投遞。",
    "de": "Die MX-Zieladresse hat sich geändert. Prüfen Sie die Zustellung erneut.",
    "es": "La dirección de destino MX cambió. Verifique de nuevo la entrega.",
    "fr": "L’adresse de destination MX a changé. Vérifiez à nouveau la livraison.",
    "ja": "MX の宛先アドレスが変わりました。配信を再確認してください。",
    "ko": "MX 대상 주소가 변경되었습니다. 배달을 다시 확인하세요."
  },
  "routeConflict": {
    "en": "Cloudflare routing rules conflict. Review the rules for this recipient.",
    "zh-CN": "Cloudflare 收件规则冲突，请核对该地址的路由规则。",
    "zh-TW": "Cloudflare 收件規則衝突，請核對該位址的路由規則。",
    "de": "Konflikt bei den Cloudflare-Regeln. Prüfen Sie die Regeln für diesen Empfänger.",
    "es": "Hay un conflicto en las reglas de Cloudflare. Revise las reglas de este destinatario.",
    "fr": "Conflit entre les règles Cloudflare. Vérifiez celles du destinataire.",
    "ja": "Cloudflare の受信ルールが競合しています。この宛先のルールを確認してください。",
    "ko": "Cloudflare 수신 규칙이 충돌합니다. 해당 수신자의 규칙을 확인하세요."
  },
  "forwardingLoop": {
    "en": "Use a forwarding domain different from the receiving domain to prevent a loop.",
    "zh-CN": "转发域不能与收件域相同，否则会形成转发回环。",
    "zh-TW": "轉寄網域不能與收件網域相同，否則會形成轉寄迴圈。",
    "de": "Wählen Sie eine andere Weiterleitungsdomain als die Empfangsdomain, um eine Schleife zu vermeiden.",
    "es": "Use un dominio de reenvío distinto al de recepción para evitar un bucle.",
    "fr": "Utilisez un domaine de transfert distinct du domaine de réception pour éviter une boucle.",
    "ja": "転送ループを避けるため、受信ドメインとは異なる転送先ドメインを使用してください。",
    "ko": "전달 루프를 방지하려면 수신 도메인과 다른 전달 도메인을 사용하세요."
  },
  "ready": {
    "en": "The required receiving and sending checks passed for this deployment.",
    "zh-CN": "当前部署的必需收发检查已通过。",
    "zh-TW": "目前部署的必要收發檢查已通過。",
    "de": "Die erforderlichen Empfangs- und Sendeprüfungen für diese Bereitstellung sind bestanden.",
    "es": "Las comprobaciones obligatorias de recepción y envío de este despliegue se completaron.",
    "fr": "Les contrôles requis de réception et d’envoi ont réussi pour ce déploiement.",
    "ja": "この配備の必須の受信・送信検証に合格しました。",
    "ko": "이 배포의 필수 수신 및 발신 검증을 통과했습니다."
},
  "inboundReady": {
    "en": "Receiving is active. Review any remaining checks below.",
    "zh-CN": "收件已启用。请查看下方其余待完成的检查。",
    "zh-TW": "收信已啟用。請查看下方其餘待完成的檢查。",
    "de": "Der Empfang ist aktiv. Prüfen Sie die noch offenen Punkte unten.",
    "es": "La recepción está activa. Revisa las comprobaciones pendientes.",
    "fr": "La réception est active. Consultez les contrôles restant à effectuer.",
    "ja": "受信は有効です。残りの確認項目を確認してください。",
    "ko": "수신이 활성화되었습니다. 아래의 남은 확인 항목을 검토하세요."
},
  "outboundReceiptVerified": {
    "en": "The original verification message was found in the independent receiving mailbox.",
    "zh-CN": "独立收件邮箱已收到完整的原始验证邮件。",
    "zh-TW": "獨立收件信箱已收到完整的原始驗證郵件。",
    "de": "Die ursprüngliche Prüfnachricht wurde vollständig im unabhängigen Empfangspostfach gefunden.",
    "es": "El mensaje de verificación original se encontró completo en el buzón receptor independiente.",
    "fr": "Le message de vérification original a été retrouvé intégralement dans la boîte de réception indépendante.",
    "ja": "独立した受信メールボックスで元の検証メール全体を確認しました。",
    "ko": "독립 수신 사서함에서 원본 검증 메일 전체를 확인했습니다."
},
  "outboundReceiptPending": {
    "en": "Final receipt in an independent mailbox still needs verification.",
    "zh-CN": "独立收件邮箱的最终接收仍待验证。",
    "zh-TW": "獨立收件信箱的最終接收仍待驗證。",
    "de": "Der endgültige Empfang in einem unabhängigen Postfach muss noch geprüft werden.",
    "es": "La recepción final en un buzón independiente sigue pendiente de verificación.",
    "fr": "La réception finale dans une boîte indépendante reste à vérifier.",
    "ja": "独立したメールボックスでの最終受信は未検証です。",
    "ko": "독립 사서함의 최종 수신을 아직 검증해야 합니다."
},
  "currentProof": {
    "en": "Delivery evidence matches the current deployment. Its original observation time is shown below.",
    "zh-CN": "投递证据与当前部署匹配。下方显示原始观察时间。",
    "zh-TW": "投遞證據與目前部署相符。下方顯示原始觀察時間。",
    "de": "Der Zustellnachweis passt zur aktuellen Bereitstellung. Die ursprüngliche Beobachtungszeit steht unten.",
    "es": "La prueba de entrega coincide con el despliegue actual. Abajo se muestra la hora original de observación.",
    "fr": "La preuve de livraison correspond au déploiement actuel. L’heure d’observation initiale figure ci-dessous.",
    "ja": "配信証拠は現在の配備と一致しています。元の観測時刻を以下に示します。",
    "ko": "전달 증거가 현재 배포와 일치합니다. 원래 관측 시간이 아래에 표시됩니다."
},
  "currentPolicy": {
    "en": "The runtime settings for this check match the saved configuration.",
    "zh-CN": "此项运行设置与已保存配置匹配。",
    "zh-TW": "此項執行設定與已儲存設定相符。",
    "de": "Die Laufzeiteinstellungen dieser Prüfung entsprechen der gespeicherten Konfiguration.",
    "es": "Los ajustes activos de esta comprobación coinciden con la configuración guardada.",
    "fr": "Les réglages actifs de ce contrôle correspondent à la configuration enregistrée.",
    "ja": "この項目の稼働設定は保存済み設定と一致しています。",
    "ko": "이 항목의 실행 설정이 저장된 설정과 일치합니다."
},
  "activationLabel": {
    "en": "Active receiving",
    "zh-CN": "收件启用",
    "zh-TW": "收信啟用",
    "de": "Aktiver Empfang",
    "es": "Recepción activa",
    "fr": "Réception active",
    "ja": "受信の有効化",
    "ko": "수신 활성화"
},

  "verify": {
    "en": "Check saved configuration",
    "zh-CN": "核验已保存配置",
    "zh-TW": "核驗已儲存設定",
    "de": "Gespeicherte Konfiguration prüfen",
    "es": "Comprobar configuración guardada",
    "fr": "Vérifier la configuration enregistrée",
    "ja": "保存済み設定を検証",
    "ko": "저장된 설정 확인"
  },
  "checking": {
    "en": "Checking…",
    "zh-CN": "正在核验…",
    "zh-TW": "正在核驗…",
    "de": "Prüfung läuft…",
    "es": "Comprobando…",
    "fr": "Vérification…",
    "ja": "検証中…",
    "ko": "확인 중…"
  },
  "note": {
    "en": "A saved draft contains input only. Checks below are current observations and are not saved as approval. This check does not send mail, change DNS or enable mail.",
    "zh-CN": "保存草稿只保存输入。下列检查是本次运行观察，不会保存为启用凭据。本操作不发送邮件、不更改 DNS，也不启用邮件服务。",
    "zh-TW": "儲存草稿只儲存輸入。下列檢查是本次執行觀察，不會儲存為啟用憑據。本操作不寄信、不變更 DNS，也不啟用郵件服務。",
    "de": "Ein Entwurf speichert nur Eingaben. Diese Beobachtungen werden nicht als Freigabe gespeichert. Die Prüfung sendet keine E-Mail, ändert kein DNS und aktiviert keinen Mailbetrieb.",
    "es": "El borrador solo guarda entradas. Estas observaciones no se guardan como autorización. La comprobación no envía correo, cambia DNS ni activa el servicio.",
    "fr": "Le brouillon ne conserve que les entrées. Ces observations ne sont pas conservées comme autorisation. Cette vérification n’envoie aucun message, ne modifie pas le DNS et n’active pas le service.",
    "ja": "下書きには入力のみが保存されます。以下は今回の観測であり、有効化の承認として保存されません。メール送信、DNS 変更、有効化は行いません。",
    "ko": "초안에는 입력만 저장됩니다. 아래 결과는 이번 관측이며 활성화 승인으로 저장되지 않습니다. 메일 전송, DNS 변경 또는 서비스 활성화는 하지 않습니다."
  },
  "incomplete": {
    "en": "Mail activation is still blocked. Resolve the required checks; saved settings and successful connections do not verify delivery.",
    "zh-CN": "邮件启用仍被阻塞。请处理必需检查；保存成功或连接成功不能证明实际投递。",
    "zh-TW": "郵件啟用仍被阻擋。請處理必要檢查；儲存成功或連線成功不能證明實際投遞。",
    "de": "Die Aktivierung bleibt gesperrt. Erforderliche Prüfungen abschließen; gespeicherte Einstellungen und Verbindungen belegen keine Zustellung.",
    "es": "La activación sigue bloqueada. Resuelve las comprobaciones obligatorias; guardar ajustes o conectar no demuestra la entrega.",
    "fr": "L’activation reste bloquée. Traitez les contrôles requis ; un enregistrement ou une connexion ne prouve pas la livraison.",
    "ja": "有効化はまだできません。必須項目を確認してください。設定保存や接続成功だけでは配信を証明できません。",
    "ko": "활성화가 아직 차단되어 있습니다. 필수 확인 항목을 해결하세요. 설정 저장이나 연결 성공만으로 전달을 확인할 수 없습니다."
  },
  "saveFirst": {
    "en": "Save the unchanged draft before checking.",
    "zh-CN": "请先保存当前草稿，再进行核验。",
    "zh-TW": "請先儲存目前草稿，再進行核驗。",
    "de": "Aktuellen Entwurf vor der Prüfung speichern.",
    "es": "Guarda el borrador actual antes de comprobar.",
    "fr": "Enregistrez le brouillon actuel avant de vérifier.",
    "ja": "現在の下書きを保存してから検証してください。",
    "ko": "현재 초안을 저장한 후 확인하세요."
  },
  "unavailable": {
    "en": "The check did not finish. No approval was recorded; retry when the services are available.",
    "zh-CN": "核验未完成，未记录任何启用批准。请在相关服务恢复后重试。",
    "zh-TW": "核驗未完成，未記錄任何啟用批准。請在相關服務恢復後重試。",
    "de": "Prüfung nicht abgeschlossen; keine Freigabe gespeichert. Nach Wiederherstellung erneut prüfen.",
    "es": "La comprobación no terminó ni guardó aprobación. Reintenta cuando los servicios estén disponibles.",
    "fr": "La vérification n’a pas abouti et aucune autorisation n’a été enregistrée. Réessayez après rétablissement.",
    "ja": "検証は完了していません。承認は保存されていません。サービス復旧後に再試行してください。",
    "ko": "확인이 완료되지 않았으며 승인도 저장되지 않았습니다. 서비스 복구 후 다시 시도하세요."
  },
  "changed": {
    "en": "Settings changed during or after the check. Save the current draft and check again.",
    "zh-CN": "核验期间或之后配置已改变。请保存当前草稿并重新核验。",
    "zh-TW": "核驗期間或之後設定已變更。請儲存目前草稿並重新核驗。",
    "de": "Einstellungen wurden während oder nach der Prüfung geändert. Entwurf speichern und erneut prüfen.",
    "es": "Los ajustes cambiaron durante o después de la comprobación. Guarda y comprueba de nuevo.",
    "fr": "Les réglages ont changé pendant ou après la vérification. Enregistrez puis vérifiez à nouveau.",
    "ja": "検証中または検証後に設定が変更されました。保存して再検証してください。",
    "ko": "확인 중 또는 이후에 설정이 변경되었습니다. 저장한 후 다시 확인하세요."
  },
  "forbidden": {
    "en": "Administrator authorization is no longer available. Sign in with an authorized account before retrying.",
    "zh-CN": "管理员授权不可用。请使用当前具备管理员权限的账号重新登录后核验。",
    "zh-TW": "管理員授權不可用。請使用目前具管理員權限的帳號重新登入後核驗。",
    "de": "Administratorberechtigung fehlt. Mit einem berechtigten Konto erneut anmelden.",
    "es": "No hay autorización de administrador. Inicia sesión con una cuenta autorizada.",
    "fr": "L’autorisation administrateur manque. Reconnectez-vous avec un compte autorisé.",
    "ja": "管理者権限がありません。権限のあるアカウントで再ログインしてください。",
    "ko": "관리자 권한이 없습니다. 권한이 있는 계정으로 다시 로그인하세요."
  },
  "conflict": {
    "en": "The saved draft changed. Keep unsaved edits, reload the draft, then check again.",
    "zh-CN": "已保存草稿发生变化。请保留未保存的编辑，重新读取草稿后再核验。",
    "zh-TW": "已儲存草稿已變更。請保留未儲存編輯，重新讀取草稿後再核驗。",
    "de": "Gespeicherter Entwurf geändert. Eigene Änderungen sichern, neu laden und erneut prüfen.",
    "es": "El borrador guardado cambió. Conserva tus cambios, recarga y comprueba de nuevo.",
    "fr": "Le brouillon enregistré a changé. Conservez vos modifications, rechargez puis revérifiez.",
    "ja": "保存済み下書きが変更されました。未保存の編集を控え、再読込して検証してください。",
    "ko": "저장된 초안이 변경되었습니다. 미저장 내용을 보관한 뒤 다시 불러와 확인하세요."
  },
  "required": {
    "en": "Required",
    "zh-CN": "必需",
    "zh-TW": "必要",
    "de": "Erforderlich",
    "es": "Obligatorio",
    "fr": "Requis",
    "ja": "必須",
    "ko": "필수"
  },
  "information": {
    "en": "Information",
    "zh-CN": "信息",
    "zh-TW": "資訊",
    "de": "Information",
    "es": "Información",
    "fr": "Information",
    "ja": "参考情報",
    "ko": "정보"
  },
  "layerDraft": {
    "en": "Saved input",
    "zh-CN": "已保存输入",
    "zh-TW": "已儲存輸入",
    "de": "Gespeicherte Eingaben",
    "es": "Datos guardados",
    "fr": "Saisie enregistrée",
    "ja": "保存済み入力",
    "ko": "저장된 입력"
  },
  "layerConfig": {
    "en": "Running configuration",
    "zh-CN": "运行配置",
    "zh-TW": "執行設定",
    "de": "Laufende Konfiguration",
    "es": "Configuración activa",
    "fr": "Configuration en cours",
    "ja": "実行中の設定",
    "ko": "실행 중인 설정"
  },
  "layerDependencies": {
    "en": "Local service observations",
    "zh-CN": "本地服务观察",
    "zh-TW": "本機服務觀察",
    "de": "Lokale Dienste",
    "es": "Servicios locales",
    "fr": "Services locaux",
    "ja": "ローカルサービスの観測",
    "ko": "로컬 서비스 관측"
  },
  "layerDNS": {
    "en": "DNS observations",
    "zh-CN": "DNS 观察",
    "zh-TW": "DNS 觀察",
    "de": "DNS-Beobachtungen",
    "es": "Observaciones DNS",
    "fr": "Observations DNS",
    "ja": "DNS の観測",
    "ko": "DNS 관측"
  },
  "layerAuthorization": {
    "en": "Access observations",
    "zh-CN": "访问权限观察",
    "zh-TW": "存取權限觀察",
    "de": "Zugriffsprüfung",
    "es": "Observaciones de acceso",
    "fr": "Observations d’accès",
    "ja": "アクセス権限の観測",
    "ko": "접근 권한 관측"
  },
  "layerEndToEnd": {
    "en": "Delivery for the current configuration",
    "zh-CN": "当前配置的实际投递",
    "zh-TW": "目前設定的實際投遞",
    "de": "Zustellung mit aktueller Konfiguration",
    "es": "Entrega con la configuración actual",
    "fr": "Livraison avec la configuration actuelle",
    "ja": "現在の設定での実配信",
    "ko": "현재 설정의 실제 전달"
  },
  "layerNotification": {
    "en": "Notification observations",
    "zh-CN": "通知观察",
    "zh-TW": "通知觀察",
    "de": "Benachrichtigungen",
    "es": "Notificaciones",
    "fr": "Notifications",
    "ja": "通知の観測",
    "ko": "알림 관측"
  },
  "layerAccount": {
    "en": "Provider account",
    "zh-CN": "服务商账号",
    "zh-TW": "服務商帳號",
    "de": "Anbieterkonto",
    "es": "Cuenta del proveedor",
    "fr": "Compte fournisseur",
    "ja": "プロバイダーアカウント",
    "ko": "공급자 계정"
  },
  "draftLabel": {
    "en": "Draft completeness",
    "zh-CN": "草稿完整性",
    "zh-TW": "草稿完整性",
    "de": "Vollständigkeit",
    "es": "Borrador completo",
    "fr": "Complétude du brouillon",
    "ja": "下書きの完全性",
    "ko": "초안 완성도"
  },
  "dependenciesLabel": {
    "en": "Directory and mailbox synchronization",
    "zh-CN": "目录与邮箱同步",
    "zh-TW": "目錄與信箱同步",
    "de": "Verzeichnis- und Postfachabgleich",
    "es": "Sincronización de directorio y buzón",
    "fr": "Synchronisation annuaire et boîte",
    "ja": "ディレクトリとメールボックス同期",
    "ko": "디렉터리 및 사서함 동기화"
  },
  "dnsLabel": {
    "en": "Receiving MX / A / AAAA",
    "zh-CN": "收件 MX / A / AAAA",
    "zh-TW": "收信 MX / A / AAAA",
    "de": "Empfangs-MX / A / AAAA",
    "es": "MX / A / AAAA de recepción",
    "fr": "MX / A / AAAA de réception",
    "ja": "受信 MX / A / AAAA",
    "ko": "수신 MX / A / AAAA"
  },
  "accessLabel": {
    "en": "Source authentication",
    "zh-CN": "来源身份与权限",
    "zh-TW": "來源身分與權限",
    "de": "Quellenauthentifizierung",
    "es": "Autenticación del origen",
    "fr": "Authentification de la source",
    "ja": "ソース認証",
    "ko": "소스 인증"
  },
  "draftComplete": {
    "en": "Required inputs are present. This only validates the draft.",
    "zh-CN": "必需输入已齐备，此项仅检查草稿。",
    "zh-TW": "必要輸入已齊備，此項僅檢查草稿。",
    "de": "Pflichteingaben vorhanden. Dies prüft nur den Entwurf.",
    "es": "Están los datos obligatorios; solo se valida el borrador.",
    "fr": "Les données requises sont présentes. Seul le brouillon est validé.",
    "ja": "必須入力が揃っています。下書きのみの検証です。",
    "ko": "필수 입력이 있습니다. 초안만 검증한 결과입니다."
  },
  "completeDraft": {
    "en": "Complete the receiving method, domain, sending method and explicit limits, then save.",
    "zh-CN": "请补齐收件方案、域名、发件方案和显式限额后保存。",
    "zh-TW": "請補齊收信方案、網域、寄信方案及明確限額後儲存。",
    "de": "Empfangsart, Domain, Versand und Limits ergänzen und speichern.",
    "es": "Completa recepción, dominio, envío y límites explícitos; luego guarda.",
    "fr": "Complétez réception, domaine, envoi et limites explicites, puis enregistrez.",
    "ja": "受信方式、ドメイン、送信方式、上限を入力して保存してください。",
    "ko": "수신 방식, 도메인, 발송 방식과 제한을 입력하고 저장하세요."
  },
  "limitsUnverified": {
    "en": "Draft limits have not been compared with the running mailbox, alias, capacity and rate limits. Check the deployed settings.",
    "zh-CN": "草稿限额尚未与运行中的箱数、别名数、容量和限速逐项核对，请检查部署配置。",
    "zh-TW": "草稿限額尚未與執行中的信箱數、別名數、容量及限速逐項核對，請檢查部署設定。",
    "de": "Entwurfslimits sind nicht mit laufenden Postfach-, Alias-, Kapazitäts- und Ratenlimits abgeglichen. Deployment prüfen.",
    "es": "Los límites del borrador no se han cotejado con buzones, alias, capacidad y velocidad activos. Revisa el despliegue.",
    "fr": "Les limites du brouillon n’ont pas été comparées aux limites actives des boîtes, alias, capacités et débits. Vérifiez le déploiement.",
    "ja": "下書きの上限は実行中のメールボックス数、別名数、容量、送信制限と未照合です。配備設定を確認してください。",
    "ko": "초안의 사서함 수, 별칭 수, 용량 및 속도 제한을 실행 설정과 아직 대조하지 않았습니다. 배포 설정을 확인하세요."
  },
  "sourceMissing": {
    "en": "No active source matches this draft. Apply the source configuration and restart the mail service before checking again.",
    "zh-CN": "没有与草稿匹配的有效来源。请应用来源配置并重新启动邮件服务后核验。",
    "zh-TW": "沒有與草稿相符的有效來源。請套用來源設定並重新啟動郵件服務後核驗。",
    "de": "Keine aktive Quelle passt. Quellenkonfiguration anwenden, Maildienst neu starten und erneut prüfen.",
    "es": "No coincide ningún origen activo. Aplica su configuración y reinicia el servicio antes de comprobar.",
    "fr": "Aucune source active ne correspond. Appliquez la configuration et redémarrez le service avant de vérifier.",
    "ja": "一致する有効なソースがありません。設定を適用し、メールサービスを再起動して検証してください。",
    "ko": "초안과 일치하는 활성 소스가 없습니다. 소스 설정을 적용하고 메일 서비스를 다시 시작한 후 확인하세요."
  },
  "sourceChanged": {
    "en": "Running source identity, mode, origin or storage limits differ from the draft. Compare the deployment and saved settings.",
    "zh-CN": "运行来源的身份、模式、源站或存储限额与草稿不符，请核对部署与已保存设置。",
    "zh-TW": "執行來源的身分、模式、源站或儲存限額與草稿不符，請核對部署與已儲存設定。",
    "de": "Identität, Modus, Ursprung oder Speicherlimits weichen ab. Deployment und Entwurf vergleichen.",
    "es": "La identidad, modo, origen o límites no coinciden. Compara el despliegue con el borrador.",
    "fr": "L’identité, le mode, l’origine ou les limites diffèrent. Comparez le déploiement et le brouillon.",
    "ja": "ソースの ID、方式、接続先、保存上限が一致しません。配備と下書きを照合してください。",
    "ko": "소스 ID, 방식, 주소 또는 저장 제한이 다릅니다. 배포와 저장 설정을 비교하세요."
  },
  "sourceAuthFailed": {
    "en": "Source authentication was rejected. Check the deployed source credentials and permissions without copying secrets into the draft.",
    "zh-CN": "来源认证被拒绝，请检查已部署的来源凭据和权限，不要把秘密填入草稿。",
    "zh-TW": "來源認證遭拒，請檢查已部署的來源憑據及權限，勿將秘密填入草稿。",
    "de": "Quellenauthentifizierung abgelehnt. Bereitgestellte Zugangsdaten und Rechte prüfen; keine Geheimnisse in den Entwurf kopieren.",
    "es": "Autenticación rechazada. Revisa credenciales y permisos desplegados sin copiar secretos al borrador.",
    "fr": "Authentification refusée. Vérifiez les identifiants déployés et les droits sans copier de secrets dans le brouillon.",
    "ja": "ソース認証が拒否されました。配備済み資格情報と権限を確認し、秘密を下書きに入れないでください。",
    "ko": "소스 인증이 거부되었습니다. 배포된 자격 증명과 권한을 확인하고 초안에 비밀을 넣지 마세요."
  },
  "sourceObserved": {
    "en": "The configured source was observed. This does not verify storage writes or mail delivery.",
    "zh-CN": "已观测到配置中的来源，此项不证明存储写入或邮件投递。",
    "zh-TW": "已觀測到設定中的來源，此項不證明儲存寫入或郵件投遞。",
    "de": "Konfigurierte Quelle beobachtet. Schreibvorgänge und Zustellung sind damit nicht geprüft.",
    "es": "Se observó el origen configurado. Esto no verifica escrituras ni entrega.",
    "fr": "La source configurée a été observée. Cela ne vérifie ni les écritures ni la livraison.",
    "ja": "設定済みソースを観測しました。保存書き込みや配信の検証ではありません。",
    "ko": "설정된 소스를 관측했습니다. 저장 쓰기나 메일 전달을 검증한 것은 아닙니다."
  },
  "dependenciesUnknown": {
    "en": "A recent successful synchronization is unavailable. Check directory access, DMS health and the mail service before retrying.",
    "zh-CN": "没有近期同步成功的有效观察，请检查目录访问、DMS 健康和邮件服务后重试。",
    "zh-TW": "沒有近期同步成功的有效觀察，請檢查目錄存取、DMS 健康及郵件服務後重試。",
    "de": "Kein aktueller erfolgreicher Abgleich. Verzeichniszugriff, DMS und Maildienst prüfen.",
    "es": "No consta sincronización reciente correcta. Revisa directorio, DMS y servicio de correo.",
    "fr": "Aucune synchronisation récente confirmée. Vérifiez l’annuaire, DMS et le service de messagerie.",
    "ja": "最近の同期成功を確認できません。ディレクトリ、DMS、メールサービスを確認してください。",
    "ko": "최근 동기화 성공을 확인할 수 없습니다. 디렉터리 접근, DMS 및 메일 서비스를 확인하세요."
  },
  "dependenciesObserved": {
    "en": "A recent synchronization succeeded at the displayed observation time. It does not verify public delivery.",
    "zh-CN": "在所示观察时间近期同步成功，此项不证明公网投递。",
    "zh-TW": "在所示觀察時間近期同步成功，此項不證明公網投遞。",
    "de": "Ein kürzlicher Abgleich war erfolgreich. Öffentliche Zustellung bleibt ungeprüft.",
    "es": "La sincronización reciente fue correcta; no verifica entrega pública.",
    "fr": "Une synchronisation récente a réussi ; la livraison publique reste non vérifiée.",
    "ja": "表示時刻に同期が成功しました。公開ネットワークからの配信は未検証です。",
    "ko": "표시된 관측 시각에 동기화가 성공했습니다. 공용 네트워크 전달은 검증하지 않았습니다."
  },
  "dnsUnknown": {
    "en": "DNS could not be fully observed. Check the domain and resolver, then rerun the DNS check.",
    "zh-CN": "DNS 未能完整读取，请检查域名与解析服务后重新检查。",
    "zh-TW": "DNS 未能完整讀取，請檢查網域與解析服務後重新檢查。",
    "de": "DNS nicht vollständig lesbar. Domain und Resolver prüfen und erneut testen.",
    "es": "No se pudo leer DNS completo. Revisa dominio y resolvedor y repite.",
    "fr": "Lecture DNS incomplète. Vérifiez le domaine et le résolveur, puis recommencez.",
    "ja": "DNS を完全に取得できません。ドメインとリゾルバーを確認して再検証してください。",
    "ko": "DNS를 완전히 읽지 못했습니다. 도메인과 리졸버를 확인하고 다시 검사하세요."
  },
  "dnsObserved": {
    "en": "MX records were read; individual A/AAAA results may still be missing or unknown. Check the intended route, public TCP 25, TLS and actual delivery separately.",
    "zh-CN": "已读取 MX；各 A/AAAA 结果仍可能缺失或未知。请分别确认预期收件路径、公网 TCP 25、TLS 和实际投递。",
    "zh-TW": "已讀取 MX；各 A/AAAA 結果仍可能缺失或未知。請分別確認預期收信路徑、公網 TCP 25、TLS 及實際投遞。",
    "de": "MX gelesen; einzelne A/AAAA-Ergebnisse können fehlen oder unbekannt sein. Route, öffentliches TCP 25, TLS und Zustellung separat prüfen.",
    "es": "Se leyeron los MX; resultados A/AAAA pueden faltar o ser desconocidos. Verifica aparte ruta, TCP 25 público, TLS y entrega.",
    "fr": "MX lus ; certains résultats A/AAAA peuvent manquer ou être inconnus. Vérifiez séparément la route, TCP 25 public, TLS et la livraison.",
    "ja": "MX を取得しました。個々の A/AAAA は未取得または不明の場合があります。経路、公開 TCP 25、TLS、実配信を別途確認してください。",
    "ko": "MX를 읽었습니다. 개별 A/AAAA 결과는 없거나 알 수 없을 수 있습니다. 경로, 공용 TCP 25, TLS 및 실제 전달을 별도로 확인하세요."
  },
  "dnsMissing": {
    "en": "DNS does not declare a usable receiving route. Correct the MX records and check again.",
    "zh-CN": "DNS 未声明可用收件路径，请修正 MX 记录后重新检查。",
    "zh-TW": "DNS 未宣告可用收信路徑，請修正 MX 記錄後重新檢查。",
    "de": "DNS enthält keine nutzbare Empfangsroute. MX-Einträge korrigieren und erneut prüfen.",
    "es": "DNS no declara ruta de recepción utilizable. Corrige MX y comprueba de nuevo.",
    "fr": "Le DNS n’indique aucune route de réception utilisable. Corrigez les MX puis vérifiez.",
    "ja": "利用できる受信経路が DNS にありません。MX を修正して再検証してください。",
    "ko": "DNS에 사용 가능한 수신 경로가 없습니다. MX를 수정하고 다시 확인하세요."
  },
  "outboundMissing": {
    "en": "DMS has no sending route configured. Save and apply the selected sending configuration first.",
    "zh-CN": "DMS 尚未配置发件路由，请先保存并应用所选发件配置。",
    "zh-TW": "DMS 尚未設定寄信路由，請先儲存並套用所選寄信設定。",
    "de": "DMS hat keine Versandroute. Versandkonfiguration speichern und anwenden.",
    "es": "DMS no tiene ruta de envío. Guarda y aplica la configuración de envío.",
    "fr": "DMS n’a aucune route d’envoi. Enregistrez et appliquez la configuration d’envoi.",
    "ja": "DMS の送信経路が未設定です。送信設定を保存して適用してください。",
    "ko": "DMS 발송 경로가 없습니다. 발송 설정을 저장하고 적용하세요."
  },
  "outboundUnknown": {
    "en": "Sending configuration is absent or unverified against this draft. Check deployment, SMTP authorization and actual external delivery.",
    "zh-CN": "发件配置尚未获确认或未与当前草稿验证一致，请检查部署、SMTP 授权和真实外网投递。",
    "zh-TW": "寄信設定尚未確認或未與目前草稿驗證一致，請檢查部署、SMTP 授權及真實外網投遞。",
    "de": "Versandkonfiguration ist unbestätigt. Deployment, SMTP-Berechtigung und externe Zustellung prüfen.",
    "es": "Configuración de envío no confirmada. Revisa despliegue, autorización SMTP y entrega externa real.",
    "fr": "Configuration d’envoi non confirmée. Vérifiez le déploiement, l’autorisation SMTP et la livraison externe réelle.",
    "ja": "送信設定がこの下書きと一致するか未確認です。配備、SMTP 権限、外部への実配信を確認してください。",
    "ko": "발송 설정과 현재 초안의 일치가 미확인입니다. 배포, SMTP 권한 및 실제 외부 전달을 확인하세요."
  },
  "e2eUnverified": {
    "en": "There is no completed delivery verification bound to this configuration. The current verification workflow cannot yet produce this approval; activation remains blocked.",
    "zh-CN": "尚无绑定当前配置的完整投递验证。当前核验流程还不能产生此项批准，启用继续保持阻塞。",
    "zh-TW": "尚無綁定目前設定的完整投遞驗證。目前核驗流程仍不能產生此項批准，啟用持續受阻。",
    "de": "Für diese Konfiguration fehlt eine vollständige Zustellprüfung. Der aktuelle Ablauf kann diese Freigabe noch nicht erteilen; Aktivierung bleibt gesperrt.",
    "es": "Falta verificación completa de entrega para esta configuración. El flujo actual aún no puede aprobarla; la activación sigue bloqueada.",
    "fr": "Il manque une validation complète de livraison liée à cette configuration. Le parcours actuel ne peut pas encore l’autoriser ; l’activation reste bloquée.",
    "ja": "現在の設定に結び付いた完全な配信検証がありません。現行の検証手順ではまだ承認できず、有効化は保留されます。",
    "ko": "현재 설정에 연결된 완전한 전달 검증이 없습니다. 현재 검증 흐름으로는 아직 승인할 수 없으므로 활성화는 차단됩니다."
  },
  "historyNotProof": {
    "en": "Earlier messages were delivered, but their count is not verification of the current configuration. A current configuration-bound delivery check is still required.",
    "zh-CN": "观察到历史邮件已交付，但历史数量不能证明当前配置通过；仍需与当前配置绑定的实际投递检查。",
    "zh-TW": "觀察到歷史郵件已交付，但歷史數量不能證明目前設定通過；仍需與目前設定綁定的實際投遞檢查。",
    "de": "Frühere Nachrichten wurden zugestellt. Die Anzahl prüft nicht die aktuelle Konfiguration; eine gebundene Zustellprüfung fehlt.",
    "es": "Se entregaron mensajes anteriores, pero su número no verifica la configuración actual. Falta una prueba vinculada a ella.",
    "fr": "Des messages antérieurs ont été livrés, mais leur nombre ne valide pas la configuration actuelle. Une vérification liée reste nécessaire.",
    "ja": "過去のメール配信数は現在の設定の検証にはなりません。現在の設定に結び付いた実配信確認が必要です。",
    "ko": "과거 메일이 전달되었지만 그 수는 현재 설정의 검증이 아닙니다. 현재 설정에 연결된 실제 전달 확인이 필요합니다."
  },
  "notificationUnverified": {
    "en": "Notification configuration does not prove notification receipt. Verify the signed notification path separately from mail delivery.",
    "zh-CN": "通知已填写不代表通知送达，请独立验证签名通知接收路径，与邮件投递分开确认。",
    "zh-TW": "已填寫通知不代表通知送達，請獨立驗證簽章通知接收路徑，與郵件投遞分開確認。",
    "de": "Benachrichtigungskonfiguration belegt keinen Empfang. Signierten Benachrichtigungspfad separat prüfen.",
    "es": "Configurar avisos no demuestra su recepción. Verifica por separado la ruta de notificación firmada.",
    "fr": "Configurer une notification ne prouve pas sa réception. Vérifiez séparément son chemin signé.",
    "ja": "通知設定は到着の証明ではありません。署名付き通知経路をメール配信とは別に検証してください。",
    "ko": "알림 설정은 수신 증명이 아닙니다. 서명된 알림 경로를 메일 전달과 별도로 확인하세요."
  },
  "notificationReceived": {
    "en": "The signed notification for this verification message was received and processed at the configured HTTPS endpoint.",
    "zh-CN": "当前验证邮件的签名通知已由配置的 HTTPS 端点接收并处理。",
    "zh-TW": "目前驗證郵件的簽章通知已由設定的 HTTPS 端點接收並處理。",
    "de": "Die signierte Benachrichtigung für diese Prüfnachricht wurde am konfigurierten HTTPS-Endpunkt empfangen und verarbeitet.",
    "es": "El destino HTTPS configurado recibió y procesó la notificación firmada de este mensaje de verificación.",
    "fr": "Le point de réception HTTPS configuré a reçu et traité la notification signée de ce message de vérification.",
    "ja": "この検証メールの署名付き通知は、設定された HTTPS エンドポイントで受信・処理されました。",
    "ko": "이 검증 메일의 서명된 알림을 설정된 HTTPS 엔드포인트에서 수신하고 처리했습니다."
  },
  "notificationExpired": {
    "en": "This notification is marked expired; its processing was not confirmed.",
    "zh-CN": "此通知已标记为过期，未能确认处理完成。",
    "zh-TW": "此通知已標記為過期，未能確認處理完成。",
    "de": "Diese Benachrichtigung ist als abgelaufen markiert; ihre Verarbeitung wurde nicht bestätigt.",
    "es": "Esta notificación está marcada como caducada; no se confirmó su procesamiento.",
    "fr": "Cette notification est marquée comme expirée ; son traitement n’a pas été confirmé.",
    "ja": "この通知は期限切れとして記録されており、処理の完了は確認されていません。",
    "ko": "이 알림은 만료로 표시되었으며 처리가 완료되었는지 확인되지 않았습니다."
  },
  "notificationPending": {
    "en": "The signed notification was recorded; processing has not yet been confirmed.",
    "zh-CN": "签名通知已保存，处理完成情况尚待确认。",
    "zh-TW": "簽章通知已儲存，處理完成情況尚待確認。",
    "de": "Die signierte Benachrichtigung wurde gespeichert; ihre Verarbeitung ist noch nicht bestätigt.",
    "es": "La notificación firmada se guardó; su procesamiento aún no se ha confirmado.",
    "fr": "La notification signée a été enregistrée ; son traitement reste à confirmer.",
    "ja": "署名付き通知は保存されましたが、処理の完了はまだ確認されていません。",
    "ko": "서명된 알림은 저장되었지만 처리가 완료되었는지는 아직 확인되지 않았습니다."
  },
  "notificationObservationUnavailable": {
    "en": "The notification observation could not be read. Its result remains unknown.",
    "zh-CN": "无法读取通知观察记录，通知结果仍为未知。",
    "zh-TW": "無法讀取通知觀察紀錄，通知結果仍為未知。",
    "de": "Die Benachrichtigungsbeobachtung konnte nicht gelesen werden. Das Ergebnis bleibt unbekannt.",
    "es": "No se pudo leer la observación de la notificación. Su resultado sigue siendo desconocido.",
    "fr": "L’observation de la notification n’a pas pu être lue. Son résultat reste inconnu.",
    "ja": "通知の観測記録を読み取れませんでした。結果は不明のままです。",
    "ko": "알림 관측 기록을 읽을 수 없습니다. 결과는 여전히 알 수 없습니다."
  },
  "quotaUnknown": {
    "en": "Actual provider account quota is unknown. Review the provider account, shared usage and billing before enabling.",
    "zh-CN": "实际服务商账号额度未知，请在启用前核对账号、共享用量和计费。",
    "zh-TW": "實際服務商帳號額度未知，請在啟用前核對帳號、共用用量及計費。",
    "de": "Tatsächliches Kontingent unbekannt. Anbieterkonto, gemeinsame Nutzung und Abrechnung prüfen.",
    "es": "Cuota real desconocida. Revisa cuenta, uso compartido y facturación antes de activar.",
    "fr": "Quota réel inconnu. Vérifiez le compte, l’usage partagé et la facturation avant activation.",
    "ja": "実際のアカウント上限は不明です。有効化前に共有使用量と課金を確認してください。",
    "ko": "실제 공급자 할당량은 알 수 없습니다. 활성화 전에 계정, 공유 사용량과 요금을 확인하세요."
  },
  "notSelected": {
    "en": "Not selected for this configuration.",
    "zh-CN": "此配置未选择此项。",
    "zh-TW": "此設定未選擇此項。",
    "de": "Für diese Konfiguration nicht gewählt.",
    "es": "No seleccionado para esta configuración.",
    "fr": "Non sélectionné pour cette configuration.",
    "ja": "この設定では選択されていません。",
    "ko": "이 설정에서 선택하지 않았습니다."
  },
  "directUnverified": {
    "en": "Direct receiving still needs its deployed listener, public DNS/TCP 25/TLS, recipient checks and real mailbox delivery verified.",
    "zh-CN": "直接收件仍需验证实际监听、公网 DNS/TCP 25/TLS、收件地址检查和真实入箱。",
    "zh-TW": "直接收信仍須驗證實際監聽、公網 DNS/TCP 25/TLS、收件位址檢查及真實入箱。",
    "de": "Direktempfang benötigt Prüfung von Listener, öffentlichem DNS/TCP 25/TLS, Empfängern und Postfachzustellung.",
    "es": "La recepción directa requiere verificar escucha, DNS/TCP 25/TLS públicos, destinatarios y entrega al buzón.",
    "fr": "La réception directe exige de vérifier l’écoute, DNS/TCP 25/TLS publics, les destinataires et la remise en boîte.",
    "ja": "直接受信にはリスナー、公開 DNS/TCP 25/TLS、宛先検証、実メールボックス配信の確認が必要です。",
    "ko": "직접 수신은 리스너, 공용 DNS/TCP 25/TLS, 수신자 확인 및 실제 사서함 전달을 검증해야 합니다."
  },
  "notApplicable": {
    "en": "This check does not apply to the selected receiving method.",
    "zh-CN": "此检查不适用于所选收件方式。",
    "zh-TW": "此檢查不適用於所選收信方式。",
    "de": "Für die gewählte Empfangsart nicht relevant.",
    "es": "No aplica al método de recepción elegido.",
    "fr": "Sans objet pour le mode de réception choisi.",
    "ja": "選択した受信方式には適用されません。",
    "ko": "선택한 수신 방식에는 적용되지 않습니다."
  },
  "sourceBindingLabel": {
    "en": "Selected source public binding",
    "zh-CN": "所选来源的公开绑定",
    "zh-TW": "所選來源的公開綁定",
    "de": "Öffentliche Quellenbindung",
    "es": "Vinculación pública del origen",
    "fr": "Liaison publique de la source",
    "ja": "選択したソースの公開設定",
    "ko": "선택한 소스의 공개 바인딩"
  },
  "sourceBindingMatched": {
    "en": "The source mode, domain, HTTPS origin, storage bounds and notification switch match. Secret references, notification URL and complete deployment are not verified by this check.",
    "zh-CN": "来源模式、域名、HTTPS 源站、存储范围和通知开关匹配。此项未核验 Secret 引用、通知 URL 或完整部署。",
    "zh-TW": "來源模式、網域、HTTPS 源站、儲存範圍及通知開關相符。此項未核驗 Secret 引用、通知 URL 或完整部署。",
    "de": "Modus, Domain, HTTPS-Ursprung, Speichergrenzen und Benachrichtigungsschalter passen. Secret-Verweise, Benachrichtigungs-URL und Gesamtdeployment bleiben ungeprüft.",
    "es": "Coinciden modo, dominio, origen HTTPS, límites y aviso activado. No se verifican referencias Secret, URL de aviso ni despliegue completo.",
    "fr": "Mode, domaine, origine HTTPS, limites et activation des notifications concordent. Les références Secret, l’URL de notification et le déploiement complet restent non vérifiés.",
    "ja": "方式、ドメイン、HTTPS 接続先、保存上限、通知設定が一致します。Secret 参照、通知 URL、配備全体は未検証です。",
    "ko": "방식, 도메인, HTTPS 주소, 저장 범위 및 알림 스위치가 일치합니다. Secret 참조, 알림 URL 및 전체 배포는 검증하지 않았습니다."
  },
  "routingAccessLabel": {
    "en": "Cloudflare routing permission",
    "zh-CN": "Cloudflare 路由权限",
    "zh-TW": "Cloudflare 路由權限",
    "de": "Cloudflare-Routingrechte",
    "es": "Permisos de enrutamiento Cloudflare",
    "fr": "Droits de routage Cloudflare",
    "ja": "Cloudflare ルーティング権限",
    "ko": "Cloudflare 라우팅 권한"
  },
  "routingReadOnly": {
    "en": "Cloudflare rules could be read. Write permission and correct recipient routing remain unverified.",
    "zh-CN": "可以读取 Cloudflare 规则，但写入权限和正确收件人路由仍未核验。",
    "zh-TW": "可以讀取 Cloudflare 規則，但寫入權限及正確收件人路由仍未核驗。",
    "de": "Cloudflare-Regeln lesbar. Schreibrechte und korrekte Empfängerrouten bleiben ungeprüft.",
    "es": "Se pudieron leer reglas Cloudflare. Escritura y enrutamiento correcto siguen sin verificar.",
    "fr": "Les règles Cloudflare sont lisibles. L’écriture et le routage correct restent non vérifiés.",
    "ja": "Cloudflare ルールを読み取れました。書き込み権限と正しい宛先経路は未検証です。",
    "ko": "Cloudflare 규칙을 읽었습니다. 쓰기 권한과 올바른 수신자 경로는 미검증입니다."
  },
  "routingFailed": {
    "en": "Cloudflare rule access was rejected. Check the zone email-routing permission; DNS access alone does not grant it.",
    "zh-CN": "Cloudflare 规则访问被拒绝。请检查区域邮件路由权限；仅有 DNS 权限并不够。",
    "zh-TW": "Cloudflare 規則存取遭拒。請檢查區域郵件路由權限；僅有 DNS 權限並不足夠。",
    "de": "Cloudflare-Regelzugriff abgelehnt. E-Mail-Routingrechte der Zone prüfen; DNS-Rechte reichen nicht.",
    "es": "Cloudflare rechazó acceso a reglas. Comprueba permiso de enrutamiento de correo; acceso DNS no basta.",
    "fr": "Cloudflare refuse l’accès aux règles. Vérifiez les droits de routage courriel de la zone ; les droits DNS ne suffisent pas.",
    "ja": "Cloudflare ルールへのアクセスが拒否されました。ゾーンのメールルーティング権限を確認してください。DNS 権限だけでは不足します。",
    "ko": "Cloudflare 규칙 접근이 거부되었습니다. 영역의 메일 라우팅 권한을 확인하세요. DNS 권한만으로는 부족합니다."
  },
  "routingUnknown": {
    "en": "Cloudflare routing access is missing or unavailable. Check the deployed routing credential and the account/zone selection.",
    "zh-CN": "Cloudflare 路由访问未配置或不可用，请检查已部署的路由凭据和账号、区域选择。",
    "zh-TW": "Cloudflare 路由存取未設定或不可用，請檢查已部署路由憑據及帳號、區域選擇。",
    "de": "Cloudflare-Routingzugriff fehlt. Bereitgestellte Zugangsdaten und Konto/Zone prüfen.",
    "es": "Falta acceso a enrutamiento Cloudflare. Revisa credenciales desplegadas, cuenta y zona.",
    "fr": "Accès au routage Cloudflare absent. Vérifiez les identifiants déployés, le compte et la zone.",
    "ja": "Cloudflare ルーティングアクセスが未設定または利用できません。資格情報、アカウント、ゾーンを確認してください。",
    "ko": "Cloudflare 라우팅 접근이 없거나 사용할 수 없습니다. 배포된 자격 증명과 계정 및 영역을 확인하세요."
  },
  "directDeployment": {
    "en": "Publish the direct receiving configuration through ANAS, then verify it here. Selecting Direct in the draft alone does not deploy a listener.",
    "zh-CN": "请通过 ANAS 正常发布直接收件配置，再回此处验证。仅在草稿选择直接收件不会部署监听。",
    "zh-TW": "請透過 ANAS 正常發布直接收信設定，再回此處驗證。僅在草稿選擇直接收信不會部署監聽。",
    "de": "Veröffentlichen Sie die Konfiguration für Direktempfang über ANAS und prüfen Sie sie hier. Die Auswahl im Entwurf richtet keinen Listener ein.",
    "es": "Publica la configuración de recepción directa mediante ANAS y verifícala aquí. Elegir Directa en el borrador no despliega un servicio de escucha.",
    "fr": "Publiez la configuration de réception directe via ANAS, puis vérifiez-la ici. Le choix dans le brouillon ne déploie pas de service d’écoute.",
    "ja": "ANAS の通常の手順で直接受信設定を配備し、ここで検証してください。下書きでの選択だけではリスナーは配備されません。",
    "ko": "ANAS의 일반 절차로 직접 수신 설정을 배포한 뒤 여기서 검증하세요. 초안에서 선택하는 것만으로 리스너가 배포되지는 않습니다."
  },
  "directPending": {
    "en": "An administrator must prepare one verification message, send it unchanged from an external network to the selected mailbox, and observe its delivery before it expires. This check sends no message.",
    "zh-CN": "管理员需准备一封验证邮件，从外部网络原样发送到所选邮箱，并在有效期内核验实际入箱。此检查不会发送邮件。",
    "zh-TW": "管理員須準備一封驗證郵件，從外部網路原樣寄至所選信箱，並在期限內核驗實際入箱。此檢查不會寄送郵件。",
    "de": "Ein Administrator muss eine Prüfmail vorbereiten, sie unverändert aus einem externen Netz an das gewählte Postfach senden und die Zustellung vor Ablauf prüfen. Diese Prüfung sendet keine Mail.",
    "es": "Un administrador debe preparar un mensaje, enviarlo sin cambios desde una red externa al buzón seleccionado y observar la entrega antes de que caduque. Esta comprobación no envía correo.",
    "fr": "Un administrateur doit préparer un message, l’envoyer inchangé depuis un réseau externe vers la boîte choisie et vérifier sa remise avant expiration. Ce contrôle n’envoie aucun courriel.",
    "ja": "管理者が検証メールを準備し、外部ネットワークから選択したメールボックスへ内容を変えずに送信し、有効期限内に配信を確認してください。この検証はメールを送信しません。",
    "ko": "관리자가 검증 메일을 준비하고 외부 네트워크에서 선택한 사서함으로 변경 없이 보낸 뒤 만료 전에 실제 배달을 확인해야 합니다. 이 검사는 메일을 보내지 않습니다."
  },
  "directObserved": {
    "en": "The original manual external message was received over TLS by the deployed public SMTP listener and found as one complete message in the current owned mailbox.",
    "zh-CN": "原始手动外部验证邮件已由部署的公网 SMTP 监听通过 TLS 接收，并在当前归属邮箱中找到唯一完整邮件。",
    "zh-TW": "原始手動外部驗證郵件已由部署的公網 SMTP 監聽透過 TLS 接收，並在目前歸屬信箱中找到唯一完整郵件。",
    "de": "Die ursprüngliche extern versandte Prüfmail wurde vom bereitgestellten öffentlichen SMTP-Listener per TLS empfangen und als genau eine vollständige Mail im aktuell zugeordneten Postfach gefunden.",
    "es": "El servicio SMTP público desplegado recibió por TLS el mensaje externo original y se encontró un único mensaje completo en el buzón con titularidad vigente.",
    "fr": "Le service SMTP public déployé a reçu par TLS le message externe original et une seule copie complète a été trouvée dans la boîte actuellement attribuée.",
    "ja": "配備済みの公開 SMTP リスナーが元の外部検証メールを TLS で受信し、現在の所有メールボックスで完全なメッセージを一件だけ確認しました。",
    "ko": "배포된 공용 SMTP 리스너가 원본 외부 검증 메일을 TLS로 수신했으며 현재 소유 사서함에서 완전한 메시지 한 개를 확인했습니다."
  },
  "directTLSObserved": {
    "en": "The NAS verified the certificate authority and hostname at every current public MX address. The original external message used TLS; this does not attest the external sender’s certificate checks.",
    "zh-CN": "NAS 已对当前公网 MX 的每个地址验证证书信任和主机名。原始外部邮件使用 TLS；这不代表已核验外部发件客户端的证书检查。",
    "zh-TW": "NAS 已對目前公網 MX 的每個位址驗證憑證信任及主機名稱。原始外部郵件使用 TLS；這不代表已核驗外部寄件端的憑證檢查。",
    "de": "Das NAS hat Zertifikatsvertrauen und Hostnamen an jeder aktuellen öffentlichen MX-Adresse geprüft. Die externe Mail nutzte TLS; die Zertifikatsprüfung des externen Senders wird damit nicht belegt.",
    "es": "El NAS verificó la confianza del certificado y el nombre de host en cada dirección MX pública actual. El mensaje externo usó TLS; no se acredita la validación de certificados realizada por el remitente.",
    "fr": "Le NAS a vérifié la confiance du certificat et le nom d’hôte à chaque adresse MX publique actuelle. Le message externe utilisait TLS ; les vérifications du certificat par l’expéditeur ne sont pas attestées.",
    "ja": "NAS は現在の公開 MX の全アドレスで証明書の信頼性とホスト名を検証しました。元の外部メールは TLS を使用しましたが、外部送信者による証明書検証を証明するものではありません。",
    "ko": "NAS가 현재 공용 MX의 모든 주소에서 인증서 신뢰와 호스트 이름을 검증했습니다. 원본 외부 메일은 TLS를 사용했으며 외부 발신자의 인증서 검사를 증명하지는 않습니다."
  },
  "directCurrentUnknown": {
    "en": "Current direct receiving evidence is unavailable or changed. Review the deployed configuration and repeat the explicitly authorized verification if needed.",
    "zh-CN": "当前直接收件证据不可用或已变化。请检查实际部署配置，必要时重新明确授权验证。",
    "zh-TW": "目前直接收信證據不可用或已變更。請檢查實際部署設定，必要時重新明確授權驗證。",
    "de": "Aktuelle Nachweise für Direktempfang fehlen oder haben sich geändert. Prüfen Sie die bereitgestellte Konfiguration und autorisieren Sie bei Bedarf eine neue Prüfung.",
    "es": "La evidencia actual de recepción directa no está disponible o cambió. Revisa la configuración desplegada y autoriza de nuevo la verificación si es necesario.",
    "fr": "Les preuves actuelles de réception directe sont indisponibles ou ont changé. Vérifiez la configuration déployée et autorisez une nouvelle vérification si nécessaire.",
    "ja": "現在の直接受信の証拠が利用できないか、変更されています。配備設定を確認し、必要に応じて改めて明示的に検証を承認してください。",
    "ko": "현재 직접 수신 증거를 사용할 수 없거나 변경되었습니다. 배포 설정을 확인하고 필요하면 검증을 다시 명시적으로 승인하세요."
  },
  "directBindingLabel": {
    "en": "Deployed direct receiving",
    "zh-CN": "已部署的直接收件",
    "zh-TW": "已部署的直接收信",
    "de": "Bereitgestellter Direktempfang",
    "es": "Recepción directa desplegada",
    "fr": "Réception directe déployée",
    "ja": "配備済みの直接受信",
    "ko": "배포된 직접 수신"
  },
  "directPublicLabel": {
    "en": "Public SMTP receipt",
    "zh-CN": "公网 SMTP 收件",
    "zh-TW": "公網 SMTP 收信",
    "de": "Öffentlicher SMTP-Empfang",
    "es": "Recepción SMTP pública",
    "fr": "Réception SMTP publique",
    "ja": "公開 SMTP 受信",
    "ko": "공용 SMTP 수신"
  },
  "directTLSLabel": {
    "en": "TLS and certificate checks",
    "zh-CN": "TLS 与证书检查",
    "zh-TW": "TLS 與憑證檢查",
    "de": "TLS- und Zertifikatsprüfung",
    "es": "TLS y certificados",
    "fr": "TLS et certificats",
    "ja": "TLS と証明書の検証",
    "ko": "TLS 및 인증서 검사"
  }
};

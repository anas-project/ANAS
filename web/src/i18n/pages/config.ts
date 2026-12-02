// Interface text: config. The PageText type rejects a missing or extra key in
// any language; messages.test.ts checks the merged dictionaries as well.
import type { PageText } from "../types"

const zhCN = {
  secretValue: "新敏感值",
  validating: "正在验证…",
  saving: "正在保存…",
  savedTitle: "期望配置已保存",
}

const text: PageText<typeof zhCN> = {
  "zh-CN": zhCN,
  "zh-TW": {
    secretValue: "新的敏感值",
    validating: "正在驗證…",
    saving: "正在儲存…",
    savedTitle: "期望設定已儲存",
  },
  en: {
    secretValue: "New sensitive value",
    validating: "Validating…",
    saving: "Saving…",
    savedTitle: "Desired configuration saved",
  },
  ja: {
    secretValue: "新しい機密値",
    validating: "検証しています…",
    saving: "保存しています…",
    savedTitle: "期待する設定を保存しました",
  },
  ko: {
    secretValue: "새 민감 값",
    validating: "검증 중…",
    saving: "저장 중…",
    savedTitle: "원하는 설정이 저장됨",
  },
  fr: {
    secretValue: "Nouvelle valeur sensible",
    validating: "Validation…",
    saving: "Enregistrement…",
    savedTitle: "Configuration souhaitée enregistrée",
  },
  de: {
    secretValue: "Neuer vertraulicher Wert",
    validating: "Wird validiert…",
    saving: "Wird gespeichert…",
    savedTitle: "Gewünschte Konfiguration gespeichert",
  },
  es: {
    secretValue: "Nuevo valor sensible",
    validating: "Validando…",
    saving: "Guardando…",
    savedTitle: "Configuración deseada guardada",
  },
}

export default text

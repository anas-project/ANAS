package httpapi

// REQUIREMENTS: CONSOLE-R-085 CONSOLEUX-R-066

import (
	"bytes"
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"github.com/anas-project/ANAS/internal/appcatalog"
)

var dnsPageTemplate = template.Must(template.New("dns").Parse(`<!doctype html>
<html lang="{{.Lang}}"><head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Text.Title}} · ANAS</title>
<style>{{.Style}}</style>
</head><body>
<main data-dns-guide>
<p class="status">ANAS</p>
<h1>{{.Text.Title}}</h1>
<p>{{.Text.Record}}</p>
<p><strong>{{.Host}}</strong><br><strong>*.{{.BaseDomain}}</strong></p>
<p>{{.Text.Hosts}}</p>
<p>{{.Text.Recovery}}<br><code>sudo anas console token</code></p>
<strong>{{.Origin}}</strong><br>
<a href="{{.Origin}}/" rel="noreferrer">{{.Text.Continue}} →</a>
</main>
</body></html>`))

type dnsPageText struct{ Title, Record, Hosts, Recovery, Continue string }

var dnsPageTexts = map[string]dnsPageText{
	"zh-CN": {"部署完成，请先确认局域网 DNS", "在路由器或局域网 DNS 服务器中，将以下两条记录都指向 NAS 的局域网 IP。修改后请等待 DNS 缓存失效，再验证访问。", "hosts 不支持通配符。仅本机使用时，请为管理域名和需要访问的每个子域名单独添加记录。", "如果 HTTPS 页面要求恢复令牌，请在 NAS 终端运行", "我已确认可以访问，前往 HTTPS"},
	"zh-TW": {"部署完成，請先確認區域網路 DNS", "在路由器或區域網路 DNS 伺服器中，將以下兩筆記錄都指向 NAS 的區域網路 IP。修改後請等待 DNS 快取失效，再確認連線。", "hosts 不支援萬用字元。請逐一加入管理網域與需要的子網域。", "若 HTTPS 頁面要求復原權杖，請在 NAS 終端機執行", "已確認可存取，前往 HTTPS"},
	"en":    {"Deployment complete. Check local DNS", "On your router or local DNS server, point both records to the LAN IP address of the NAS. Wait for the DNS cache to expire before checking access.", "The hosts file does not support wildcards. Add the console hostname and each required subdomain separately.", "If HTTPS enrollment asks for a recovery token, run this on the NAS", "I can access it. Continue to HTTPS"},
	"ja":    {"デプロイ完了。LAN の DNS を確認してください", "ルーターまたは LAN の DNS で次の 2 件を NAS の LAN IP に設定してください。変更後は DNS キャッシュの有効期限が切れてから接続を確認してください。", "hosts ではワイルドカードを使用できません。管理用ホスト名と必要なサブドメインを個別に登録してください。", "HTTPS で復旧トークンが必要な場合は NAS で次を実行してください", "接続を確認して HTTPS へ進む"},
	"ko":    {"배포 완료. 로컬 DNS를 확인하세요", "라우터 또는 로컬 DNS에서 다음 두 레코드가 NAS의 LAN IP를 가리키도록 설정하세요. 변경 후 DNS 캐시가 만료된 다음 접속을 확인하세요.", "hosts 파일은 와일드카드를 지원하지 않습니다. 관리 도메인과 필요한 각 하위 도메인을 개별 등록하세요.", "HTTPS에서 복구 토큰이 필요하면 NAS에서 다음을 실행하세요", "접속 확인 후 HTTPS로 이동"},
	"fr":    {"Déploiement terminé. Vérifiez le DNS local", "Sur le routeur ou le DNS local, faites pointer ces deux enregistrements vers l’adresse IP locale du NAS. Attendez l’expiration du cache DNS avant de vérifier l’accès.", "Le fichier hosts ne gère pas les jokers. Ajoutez séparément le nom de la console et chaque sous-domaine nécessaire.", "Si la page HTTPS demande un jeton de récupération, exécutez cette commande sur le NAS", "Accès confirmé, continuer en HTTPS"},
	"de":    {"Bereitstellung abgeschlossen. Lokales DNS prüfen", "Weisen Sie beiden Einträgen im Router oder lokalen DNS die LAN-IP des NAS zu. Warten Sie vor dem Zugriff, bis der DNS-Cache abgelaufen ist.", "Die hosts-Datei unterstützt keine Platzhalter. Tragen Sie den Konsolennamen und jede benötigte Subdomain einzeln ein.", "Falls HTTPS ein Wiederherstellungstoken verlangt, führen Sie auf dem NAS diesen Befehl aus", "Zugriff bestätigt, weiter mit HTTPS"},
	"es":    {"Despliegue completo. Compruebe el DNS local", "En el router o DNS local, apunte ambos registros a la IP local del NAS. Espere a que caduque la caché DNS antes de comprobar el acceso.", "El archivo hosts no admite comodines. Añada por separado el nombre de la consola y cada subdominio necesario.", "Si la página HTTPS solicita un token de recuperación, ejecute en el NAS", "Acceso confirmado, continuar por HTTPS"},
}

func (h *handler) enrollmentDNSPage(w http.ResponseWriter, r *http.Request) {
	if h.systemHTTP == nil || h.systemHTTP.canonicalHTTPSOrigin == "" || r.URL.RawQuery != "" ||
		len(r.Header.Values("Authorization")) != 0 || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		writeProblem(w, http.StatusNotFound, "not_found", "resource was not found")
		return
	}
	origin := h.systemHTTP.canonicalHTTPSOrigin
	target, err := url.Parse(origin)
	if err != nil || target.Hostname() == "" || target.Scheme != "https" {
		writeProblem(w, http.StatusNotFound, "not_found", "resource was not found")
		return
	}
	lang := appcatalog.SelectLanguage("", r.Header.Get("Accept-Language"), "")
	var page bytes.Buffer
	if err := dnsPageTemplate.Execute(&page, map[string]any{
		"Lang": lang, "Text": dnsPageTexts[lang], "Host": target.Hostname(), "BaseDomain": strings.TrimPrefix(target.Hostname(), "anas."), "Origin": origin, "Style": template.CSS(problemPageStyle),
	}); err != nil {
		writeProblem(w, http.StatusInternalServerError, "console_asset_unavailable", "console asset is unavailable")
		return
	}
	w.Header().Add("Vary", "Accept-Language")
	writeStaticPage(w, r, http.StatusOK, &page)
}

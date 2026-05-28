# 0Spaggeties V0.3

`0Spaggeties` یک runtime ماژولار و Falafel-centered برای transport است. این پروژه gatewayهای محلی، transportهای profile-specific، diagnostics و یک GUI محلی ساده را یکپارچه می‌کند، در حالی که قراردادهای اصلی Falafel حفظ شده‌اند: `transport.StreamDialer`، `transport.Pump`، رفتار HTTP CONNECT و جداسازی profileها.

این پروژه ادعای invisibility، ناشناسی تضمینی یا bypass قطعی DPI ندارد. کار امنیتی آن به‌صورت کنترل‌های قابل اندازه‌گیری پیاده شده است: routing احراز‌شده، replay protection، stream framing رمزشده اختیاری، جداسازی endpoint DNS و target DNS، hardening در برابر active probing، بررسی سازگاری fingerprint و threat warningهای صریح.

## 1. معرفی برنامه

0Spaggeties یک local proxy gateway اجرا می‌کند و هر stream پذیرفته‌شده را از مسیر یک profile انتخاب‌شده عبور می‌دهد.

جریان‌های اصلی کاربر:

- اجرای runtime محلی از `cmd/relay`.
- اجرای GUI وب محلی از `cmd/0spaggeties-gui`.
- اجرای TeleBridge به‌صورت node مستقل relay/client از `cmd/telebridge-node`.
- استفاده از configهای نمونه در `configs/`.
- نگه‌داشتن secretها در environment variable، نه داخل YAML.

هویت کاربرنما:

- نام محصول: `0Spaggeties`
- نام سرویس در logger runtime: `0spaggeties`
- مسیر config پیش‌فرض GUI در ویندوز: `%APPDATA%\0Spaggeties\config.yaml`
- پیشوند support bundle: `0spaggeties-support-...zip`
- مسیر module داخلی Go: `falafel`، فعلاً به‌عنوان سازگاری داخلی حفظ شده است.

## 2. معماری

### Runtime

`internal/app` کنترلر runtime است. config را load می‌کند، profile فعال را validate می‌کند، dialer مربوط به profile را می‌سازد، gatewayهای فعال را start می‌کند، status/events/diagnostics را نگه می‌دارد و support bundle پاک‌سازی‌شده تولید می‌کند.

stateهای runtime:

- `stopped`
- `starting`
- `ready`
- `degraded`
- `stopping`
- `failed`

`Runtime.Start` readiness-gated است: فقط وقتی موفق برمی‌گردد که listenerهای کانفیگ‌شده bind شده و readiness گزارش کرده باشند. اگر یک listener بعد از شروع listener دیگر fail شود، gateway manager بقیه serviceها را cancel و drain می‌کند تا zombie listener باقی نماند.

### لایه Gateway

`internal/gateway` لایه ingress محلی را فراهم می‌کند:

- listener برای HTTP CONNECT.
- listener برای SOCKS5.
- هر دو اختیاری‌اند و می‌توانند همزمان اجرا شوند.
- هر دو از یک `transport.StreamDialer` فعال مشترک استفاده می‌کنند.
- در SOCKS5، پاسخ success فقط بعد از موفقیت upstream `DialStream` ارسال می‌شود.
- SOCKS5 UDP ASSOCIATE رد می‌شود؛ UDP/443 و QUIC به‌صورت پیش‌فرض خاموش/رد هستند.

کد gateway عمداً profile-neutral است. gateway چیزی درباره mhr، TeleBridge، Postchiha، Reality یا routing مخصوص CDN نمی‌داند.

### قرارداد Data Plane

قرارداد مرکزی stream این است:

```go
type StreamDialer interface {
    DialStream(ctx context.Context, target transport.Target) (io.ReadWriteCloser, error)
}
```

بعد از برقراری stream، `transport.Pump` primitive اصلی copy full-duplex باقی می‌ماند. profileها `StreamDialer` را پیاده یا wrap می‌کنند؛ gateway منطق protocol مربوط به profileها را داخل خود ندارد.

### لایه Profile

profileها پشت مرزهای runtime/factory جدا شده‌اند:

- `national_server`
- `reality_server`
- `postchiha`
- `mhr_bridge`
- `cdn_finalizer`
- زیرسیستم TeleBridge

هر profile مالک semantics transport، auth model، policy enforcement و diagnostics خودش است. GUI فقط controller/observer است و protocol شبکه پیاده نمی‌کند.

### Observability

Observability زیر `internal/observability` متمرکز است:

- eventهای runtime پاک‌سازی‌شده.
- snapshotهای health/status.
- metric بدون raw target/token/secret به‌عنوان label.
- registry مربوط به diagnostics.
- تولید support bundle fail-safe و sanitised.

## 3. جزئیات مهندسی و ابداعات معماری

### Privacy Core

Privacy Core یک record layer اختیاری، احراز‌شده و رمزشده برای مسیرهای stream سازگار است.

ویژگی‌های پیاده‌شده:

- wire version: `pc_v1`.
- رمزنگاری frame با AES-256-GCM.
- key derivation با HKDF-SHA256 برای هر session.
- کلیدها و nonce salt جدا برای جهت‌های ارسال/دریافت.
- sequence number، timestamp، tracking ID و replay guard.
- frameهای احراز‌شده `DATA`، `PAD`، `COVER`، `PING`، `PONG`، `CLOSE` و `RESET`.
- jitter scheduler اختیاری و bounded.
- padding و cover traffic اختیاری.
- close/reset امن و نوشتن frameها به‌صورت serialized.

مسیرهای سازگار:

- `cdn_finalizer`
- carrierهای H2/WebSocket در TeleBridge

مسیرهایی که عمداً داخل Privacy Core نشده‌اند:

- Reality/Xray
- internals مربوط به envelope در Postchiha
- Apps Script `legacy_gas_json`
- `direct_google`

Privacy Core پیش‌فرض خاموش است. این لایه regularity ناخواسته protocol را در مسیرهای سازگار کاهش می‌دهد؛ اثبات مقاومت در برابر traffic analysis نیست.

### DNS Control Plane

0Spaggeties DNS را به سه plane جدا تقسیم می‌کند:

- Endpoint DNS: فقط endpointهای زیرساخت خود 0Spaggeties مثل CDN، finalizer، Worker، TeleBridge relay و diagnostics endpointها را resolve می‌کند.
- Target DNS: پیش‌فرض remote resolution است؛ gateway محلی domain مقصد کاربر را حفظ می‌کند و به‌صورت پیش‌فرض locally resolve نمی‌کند.
- Diagnostic DNS: تست‌های explicit و bounded.

قابلیت‌های DNS شامل aliasهای scoped، host pin، resolver rule، `expect_ips`، `skip_fallback`، domain strategy برای endpoint/target و post-resolve private-IP rejection است. DoH/DoT پیش‌فرض خاموش‌اند و target DNS کاربر locally resolve نمی‌شود مگر با override صریح.

### Signature و Fingerprint Strategy

لایه fingerprint امضاهای ناخواسته و ناسازگار را کم می‌کند:

- TLS verification در production روشن می‌ماند.
- ALPN validate می‌شود؛ وقتی QUIC خاموش است، `h3` رد می‌شود.
- HTTP/2 settings برای ترکیب‌های profile معتبر بررسی می‌شود.
- policy مربوط به WebSocket carrier validate می‌شود.
- route token داخل URL قرار نمی‌گیرد.
- target metadata به‌صورت پیش‌فرض در header plaintext ارسال نمی‌شود.
- headerهای outbound پیش‌فرض، `User-Agent` برنددار `0Spaggeties` ندارند.

`chrome_like` فقط best-effort است و ادعای indistinguishable بودن از browser ندارد. این حالت نیازمند پشتیبانی صریح است و نباید default سراسری شود.

### پشتیبانی ECH-Aware برای Endpoint

پشتیبانی ECH شرطی است:

- ECH به پشتیبانی client و provider/CDN/domain نیاز دارد.
- رکوردهای DNS HTTPS/SVCB باید ECHConfigList معتبر منتشر کنند، یا operator باید ECHConfigList static تنظیم کند.
- 0Spaggeties وقتی ECHConfigList موجود باشد می‌تواند آن را در مسیرهای TLS سازگار inject کند.
- اگر infrastructure پشتیبانی نکند، 0Spaggeties نمی‌تواند ECH را اجبار کند.
- ECH باعث فعال شدن QUIC یا HTTP/3 نمی‌شود.

در ویندوز، از endpoint-scoped system discovery در صورت پشتیبانی، resolver صریح endpoint، یا static ECH config استفاده کنید. جزئیات در `docs/ECH_WINDOWS.md` است.

### Active-Probing Defense

endpointهای stream قبل از auth پاسخ generic می‌دهند:

- missing/invalid token جزئیات protocol را افشا نمی‌کند.
- wrong path می‌تواند بسته به config پاسخ generic 404/403 بدهد.
- uniform failure timing اختیاری.
- rate limit برای تلاش‌های invalid به‌ازای source.
- log و metric پاک‌سازی‌شده.
- بدون banner نسخه قبل از auth.

### Endpoint و Key Rotation

endpoint rotation وضعیت health و cooldown endpointها را دنبال می‌کند. خطای auth یا policy denial به‌عنوان خرابی endpoint حساب نمی‌شود. timeout شبکه می‌تواند endpoint را degraded/cooldown کند؛ خطای TLS verification hard degradation است.

keyring سطح config از active key ID، کلیدهای قدیمی open-only، کلیدهای جدید seal/open، بازه expiry و secret material از environment variable پشتیبانی می‌کند. support bundle فقط key ID را نشان می‌دهد، نه raw key material.

### GUI Threat Posture

backend مربوط به GUI warningهای deterministic تولید می‌کند:

- Blocking: TLS ناامن در production، SOCKS5 عمومی بدون auth، target header exposed، mhr mode unsupported، local target DNS در secure mode.
- High: Privacy Core خاموش، active probing خاموش، local DNS مجاز، key rotation ناموجود در production.
- Medium/info: shaping خاموش، cover خاموش، traffic profile custom، وابستگی ECH به provider.

Start وقتی validation یا warning blocking شکست بخورد، بسته می‌شود.

## 4. شروع سریع

### نیازمندی‌ها

- Go 1.26.x.
- دسترسی شبکه در اولین build/test برای دانلود moduleها.
- environment variable برای secretهای profile.
- dependencyهای Xray برای `reality_server` مگر build تشخیصی با `noxray`.

toolchain پیشنهادی ویندوز:

```powershell
go env -w GOTOOLCHAIN=go1.26.0+auto
go mod download
go test ./...
```

### اجرای Runtime محلی

```powershell
go run ./cmd/relay -config configs/national_server.yaml
```

runtime listenerهای HTTP CONNECT/SOCKS5 کانفیگ‌شده را start می‌کند و قبل از اعلام موفقیت، منتظر readiness می‌ماند.

### اجرای GUI

```powershell
go run ./cmd/0spaggeties-gui
```

GUI به localhost bind می‌شود، به‌صورت پیش‌فرض browser را باز می‌کند، در ویندوز config را در `%APPDATA%\0Spaggeties\config.yaml` ذخیره می‌کند و certificate نصب نمی‌کند یا proxy سیستم را تغییر نمی‌دهد.

### اجرای تست‌ها

```powershell
go test ./...
go test ./tests/integration/... ./tests/security/...
```

release readiness به gateهای اضافه soak/race/FD/resource نیاز دارد. جزئیات در `docs/RELEASE_SECURITY_GATE.md`.

## 5. راهنمای کلی کانفیگ

یک فایل config این بخش‌های اصلی را دارد:

```yaml
active_profile: national_server

runtime:
  readiness_timeout: 10s
  startup_grace: 5s

base:
  listen_host: 127.0.0.1
  listen_port: 10808
  public_bind_allowed: false
  http_connect:
    enabled: true
  socks5:
    enabled: false

privacy_core:
  enabled: false

dns:
  strategy: remote_by_default

profiles:
  national_server: {}
```

قواعد مهم:

- raw secret را داخل YAML نگذارید. از env-var name مثل `FALAFEL_MHR_AUTH_KEY` استفاده کنید.
- حداقل یک listener باید فعال باشد.
- bind عمومی نیازمند `public_bind_allowed: true` است.
- SOCKS5 عمومی بدون auth یک warning blocking است.
- Target DNS به‌صورت پیش‌فرض remote می‌ماند.
- `privacy_core.required=true` نیازمند پشتیبانی هر دو سمت است.
- compatibility flagهایی که target metadata را expose می‌کنند، پیش‌فرض خاموش و کم‌حریم‌تر هستند.

## 6. راهنمای Profileها

### 6.1 `national_server`

#### توضیح کلی

`national_server` پروفایل stream مبتنی بر Worker legacy است. مدل Falafel را حفظ می‌کند: gateway محلی HTTP CONNECT/SOCKS5 → profile dialer → stream HTTP/2 به Worker.

#### نیازمندی‌های استقرار

- یک یا چند endpoint Worker/edge.
- secret مشترک داخل environment variable.
- health URL اختیاری.
- policy سمت remote؛ هیچ remote component نباید open proxy باشد.

#### کانفیگ

از `configs/national_server.yaml` شروع کنید.

فیلدهای مهم:

- `profiles.national_server.base.secret_env`
- `profiles.national_server.base.workers[].edge_url`
- `profiles.national_server.base.workers[].health_url`
- `advanced.load_balancing.strategy`
- `advanced.transport.force_http2`

#### اجرای گام‌به‌گام

```powershell
$env:FALAFEL_NATIONAL_SECRET = "replace-with-secret"
go run ./cmd/relay -config configs/national_server.yaml
```

browser یا application را روی listener محلی HTTP CONNECT تنظیم کنید، یا SOCKS5 را در `base.socks5` فعال کنید.

#### نکات اجرایی

- از Worker endpointهای HTTPS استفاده کنید.
- `public_bind_allowed: false` را نگه دارید مگر با قصد صریح listener را expose کنید.
- برای چند Worker، health check و failover را فعال نگه دارید.

### 6.2 `reality_server`

#### توضیح کلی

`reality_server` رفتار lazy-start مربوط به embedded Xray/Reality را حفظ می‌کند. 0Spaggeties این مسیر را با Privacy Core wrap نمی‌کند و scanner، mhr یا Postchiha را وارد آن نمی‌کند.

#### نیازمندی‌های استقرار

- سرور Reality/Xray.
- UUID، public key، short ID، SNI و port.
- secretهای لازم در environment variable.

#### کانفیگ

از `configs/reality_server.yaml` شروع کنید.

فیلدهای مهم:

- `profiles.reality_server.base.server`
- `profiles.reality_server.base.port`
- `profiles.reality_server.base.uuid_env`
- `profiles.reality_server.base.public_key_env`
- `profiles.reality_server.base.short_id_env`
- `profiles.reality_server.base.sni`
- `profiles.reality_server.base.flow`

#### اجرای گام‌به‌گام

```powershell
$env:FALAFEL_REALITY_UUID = "uuid"
$env:FALAFEL_REALITY_PUBLIC_KEY = "public-key"
$env:FALAFEL_REALITY_SHORT_ID = "short-id"
go run ./cmd/relay -config configs/reality_server.yaml
```

#### نکات اجرایی

- SNI واقعی مورد انتظار deployment Reality را استفاده کنید.
- build tag `noxray` فقط diagnostic است، نه production.
- DNS مربوط به Reality profile-controlled می‌ماند؛ DNS strategy سراسری به Xray تحمیل نمی‌شود.

### 6.3 `postchiha`

#### توضیح کلی

`postchiha` semantics پاکت دو‌لایه را حفظ می‌کند: لایه outer مربوط به edge/national و لایه inner مربوط به final target. client نباید inner target را در سمت اشتباه resolve یا expose کند.

#### نیازمندی‌های استقرار

- endpointهای Postchi/national Worker.
- endpointهای Edge Worker.
- finalizer component اگر `finalizer_required` true باشد.
- secretهای envelope/finalizer از environment variable.

#### کانفیگ

از `configs/postchiha.yaml` شروع کنید.

فیلدهای مهم:

- `postchi_secret_env`
- `postchi_workers[]`
- `edge_workers[]`
- `finalizer_required`
- `finalizer_secret_env`
- `edge_route_id`
- `advanced.envelope.outer_ttl`
- `advanced.envelope.inner_ttl`

#### اجرای گام‌به‌گام

```powershell
$env:FALAFEL_POSTCHI_SECRET = "replace-with-secret"
$env:FALAFEL_FINALIZER_SECRET = "replace-with-secret"
go run ./cmd/relay -config configs/postchiha.yaml
```

#### نکات اجرایی

- envelope دو‌لایه را flatten نکنید.
- inner target را روی client resolve نکنید.
- تفاوت وضعیت lab/fake-tested و production certification را در deployment جدی بگیرید.

### 6.4 `mhr_bridge`

#### توضیح کلی

`mhr_bridge` مدل authentic مربوط به mhr-cfw را حفظ می‌کند:

- `google_ip`: آدرس TCP dial برای مسیرهای fronted GAS.
- `front_domain`: TLS SNI.
- `gas_host`: HTTP Host/Authority برای Apps Script.
- `script_ids`: deploymentهای Apps Script.
- SNI pool و script rotation/cooldown.
- مسیر stream با کمک Worker.

مودهای stream پشتیبانی‌شده:

- `bootstrap_worker`
- `direct_worker`

مود سازگاری Apps Script:

- `legacy_gas_json`: فقط HTTP/HTTPS request/response محدود؛ backend شفاف stream نیست.

Unsupported:

- `direct_google`
- raw TCP over Apps Script
- `raw_tcp_via_gas`
- `full_duplex_gas`
- `stream_over_gas`

#### نیازمندی‌های استقرار

برای `bootstrap_worker`:

- Apps Script مستقرشده از `apps-script/mhr_bridge/`.
- Script Properties:
  - `MHR_AUTH_KEY`
  - `MHR_TICKET_SECRET`
  - optional `MHR_ALLOWED_PORTS`
  - capهای optional برای legacy request/response
- یک یا چند Worker stream endpoint.
- verification سمت Worker برای `X-MHR-Bootstrap-Ticket`.

برای `direct_worker`:

- Worker stream endpoint.
- env var مربوط به Worker secret.
- destination policy و replay protection سمت server.

#### کانفیگ

از `configs/mhr_bridge.yaml` شروع کنید.

فیلدهای مهم:

- `mode`
- `google_ip`
- `front_domain`
- `gas_host`
- `script_ids`
- `auth_key_env`
- `worker_secret_env`
- `worker_endpoints[]`
- `advanced.worker_strategy`
- `advanced.verify_ssl`
- `advanced.legacy_target_headers`

#### اجرای گام‌به‌گام: `bootstrap_worker`

```powershell
$env:FALAFEL_MHR_AUTH_KEY = "apps-script-auth-key"
$env:FALAFEL_MHR_WORKER_SECRET = "worker-secret"
go run ./cmd/relay -config configs/mhr_bridge.yaml
```

مراحل deployment:

1. یک Apps Script project بسازید.
2. `apps-script/mhr_bridge/Code.gs` را کپی کنید.
3. Script Properties را تنظیم کنید.
4. Web App deploy کنید.
5. deployment IDها را داخل `script_ids` بگذارید.
6. Worker stream endpoint را deploy کنید.
7. مطمئن شوید Worker تیکت HMAC را verify می‌کند.
8. runtime محلی را اجرا کنید.

#### اجرای گام‌به‌گام: `direct_worker`

تغییر دهید:

```yaml
profiles:
  mhr_bridge:
    base:
      mode: direct_worker
```

`worker_secret_env` و `worker_endpoints` را تنظیم کنید و سپس `cmd/relay` را اجرا کنید.

#### نکات اجرایی

- هرگز `google_ip`، `front_domain` و `gas_host` را با هم قاطی نکنید.
- Apps Script raw TCP stream حمل نمی‌کند.
- `legacy_gas_json` فقط برای tooling سازگاری HTTP/HTTPS request/response محدود مناسب است.
- `advanced.legacy_target_headers: true` کم‌حریم‌تر و پیش‌فرض خاموش است.

### 6.5 `cdn_finalizer`

#### توضیح کلی

`cdn_finalizer` یک پروفایل stream مستقل است، نه variant از mhr. client یک route token احراز‌شده و sealed را به endpoint finalizer/relay می‌فرستد؛ server auth، replay، destination policy را verify می‌کند و سپس target را dial می‌کند.

#### نیازمندی‌های استقرار

- یک یا چند endpoint CDN/front/finalizer.
- binary سرور finalizer از `server/cdn_finalizer`.
- secret مشترک یا keyring سطح config از env var.
- destination policy روی finalizer.
- Privacy Core اختیاری روی هر دو سمت.

#### کانفیگ

از `configs/cdn_finalizer.yaml` شروع کنید.

فیلدهای مهم:

- `secret_env`
- `finalizer_id`
- `endpoints[].dial_addr`
- `endpoints[].tls_server_name`
- `endpoints[].http_authority`
- `endpoints[].stream_path`
- `advanced.auth.key_id`
- `advanced.policy.allowed_ports`
- `advanced.compat.expose_target_headers`

#### اجرای گام‌به‌گام

Client:

```powershell
$env:FALAFEL_CDN_FINALIZER_SECRET = "replace-with-secret"
go run ./cmd/relay -config configs/cdn_finalizer.yaml
```

Server:

```powershell
go run ./server/cdn_finalizer/cmd/cdn-finalizer -config <server-config.yaml>
```

#### نکات اجرایی

- host/port مقصد به‌صورت پیش‌فرض داخل route metadata مهرشده است.
- `expose_target_headers` را فقط برای interop legacy صریح فعال کنید.
- public health generic است؛ admin health باید محافظت شود.
- Privacy Core اختیاری و پیش‌فرض خاموش است.

### 6.6 TeleBridge

#### توضیح کلی

TeleBridge یک زیرسیستم مستقل برای opaque stream transport است. MTProto را decode نمی‌کند، Telegram client نیست و Web Telegram را emulate نمی‌کند. streamهای opaque را از carrierهای relay احراز‌شده عبور می‌دهد.

Carrierها:

- `h2_post`
- WebSocket fallback

Roleها:

- `relay`
- `client`
- `hybrid` فقط برای development/testing

#### نیازمندی‌های استقرار

- TeleBridge relay endpoint.
- auth secret/keyring از env var.
- listener SOCKS5 محلی سمت client برای `role=client`.
- destination policy سمت relay.
- Privacy Core اختیاری روی client و relay.

#### کانفیگ

نمونه configها زیر `deploy/telebridge/` هستند.

فیلدهای مهم:

- `role`
- host/port/auth مربوط به client SOCKS5.
- آدرس listen سمت relay.
- endpointهای H2.
- endpointهای WebSocket fallback.
- auth key env/keyring.
- Privacy Core config.
- endpoint rotation settings.

#### اجرای گام‌به‌گام

Relay:

```powershell
go run ./cmd/telebridge-node -config deploy/telebridge/config.relay.example.yaml -role relay
```

Client:

```powershell
go run ./cmd/telebridge-node -config deploy/telebridge/config.client.example.yaml -role client
```

سپس application محلی را روی listener SOCKS5 سمت client تنظیم کنید.

#### نکات اجرایی

- route token قبل از relay egress الزامی است.
- token و target metadata داخل URL قرار نمی‌گیرند.
- WebSocket fallback فقط روی network failure rotate می‌کند، نه auth/policy denial.
- mismatch در Privacy Core قبل از target dial رد می‌شود.

## 7. نکات اجرایی مهم

- secretها را در env var یا secure storage handle نگه دارید.
- gateway را public bind نکنید مگر exposure را دقیقاً فهمیده باشید.
- SOCKS5 عمومی بدون auth اجرا نکنید.
- compatibility flagهای plaintext target metadata را در production فعال نکنید.
- `verify_ssl: false` را فعال نکنید؛ validation production آن را برای mhr رد می‌کند.
- بدون پشتیبانی provider/CDN/domain، ادعای ECH نکنید.
- QUIC یا h3 را فعال نکنید؛ QUIC در این build پیاده نشده است.
- قبل از ادعای بلوغ امنیتی/حریم‌خصوصی release gateها را اجرا کنید.
- `CURRENT_LIMITATIONS.md` مرجع وضعیت واقعی محدودیت‌هاست.

## 8. نقشه مخزن

- `cmd/relay`: ورودی CLI runtime.
- `cmd/0spaggeties-gui`: GUI وب محلی.
- `cmd/telebridge-node`: node مستقل TeleBridge.
- `cmd/share-reality`: helper اشتراک Reality.
- `internal/app`: runtime/controller.
- `internal/gateway`: HTTP CONNECT و SOCKS5.
- `internal/transport`: قراردادهای stream و pump.
- `internal/privacycore`: record layer رمزشده اختیاری.
- `internal/dnsstrategy`: DNS control plane.
- `internal/fingerprint`: policy مربوط به TLS/ALPN/HTTP2/header/WebSocket.
- `internal/ech`: کشف/static loading و TLS injection برای ECH.
- `internal/{national,reality,postchiha,mhrbridge,cdnfinalizer,telebridge}`: پیاده‌سازی profileها.
- `server/cdn_finalizer`: سرور مستقل finalizer.
- `apps-script/mhr_bridge`: artifact Apps Script برای سازگاری mhr.
- `tests/integration`: تست‌های integration.
- `tests/security`: تست‌های امنیتی.

## 9. فهرست مستندات

- `CURRENT_LIMITATIONS.md`
- `docs/dev/TOOLCHAIN.md`
- `docs/RUNTIME_READINESS.md`
- `docs/GUI_MVP.md`
- `docs/PRIVACY_CORE.md`
- `docs/TRAFFIC_PROFILES.md`
- `docs/DNS_STRATEGY.md`
- `docs/SIGNATURE_FINGERPRINT_STRATEGY.md`
- `docs/ECH_GUIDE.md`
- `docs/ECH_IMPLEMENTATION.md`
- `docs/ECH_WINDOWS.md`
- `docs/ACTIVE_PROBING_DEFENSE.md`
- `docs/REPLAY_BACKENDS.md`
- `docs/TELEBRIDGE_WEBSOCKET.md`
- `docs/mhr_bridge/BOOTSTRAP_TICKET_SPEC.md`
- `docs/mhr_bridge/LEGACY_GAS_JSON.md`
- `docs/mhr_bridge/RAW_TCP_LIMITATION.md`
- `docs/SECURE_ALIGNMENT.md`
- `docs/THREAT_MODEL.md`
- `docs/RELEASE_SECURITY_GATE.md`

## 10. محدودیت‌های فعلی

- Apps Script نمی‌تواند raw TCP حمل کند.
- `legacy_gas_json` فقط request/response است.
- `direct_google` عملیاتی نیست.
- ECH وابسته به provider/CDN/domain است.
- QUIC پیاده نشده است.
- adaptive shaping اختیاری و bounded است؛ adaptive evasion نیست.
- production readiness به soak/race/FD/resource gateهایی نیاز دارد که operator باید اجرا کند.
- 0Spaggeties leakage و signatureهای ناسازگار را کاهش می‌دهد؛ invisibility، anonymity یا مقاومت کامل در برابر DPI را تضمین نمی‌کند.

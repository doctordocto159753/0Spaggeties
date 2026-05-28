# DNS Profile Matrix

| Profile | Endpoint DNS | Target DNS | Notes |
| --- | --- | --- | --- |
| `cdn_finalizer` | static/system/pinned endpoint resolution | remote finalizer resolution | client must not resolve user target domains |
| TeleBridge | static/system/pinned relay endpoint resolution | remote relay resolution | SOCKS5 domain targets are forwarded as domains |
| `mhr_bridge` | profile controlled | profile controlled | `google_ip`, `front_domain`, and `gas_host` remain separate |
| `postchiha` | worker/edge endpoint only | remote finalizer resolution | inner target is not resolved on client |
| `reality_server` | static IP + SNI supported | Xray controlled when explicitly configured | global DNS is not injected by default |


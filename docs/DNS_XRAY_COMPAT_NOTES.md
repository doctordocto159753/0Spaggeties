# DNS Xray Compatibility Notes

`0Spaggeties` borrows Xray/V2Ray DNS concepts but does not inject global DNS behavior into Reality/Xray by default.

- `hosts` aliases and pins are scoped.
- resolver `rules` support expected IP classes and skip-fallback behavior.
- `domainStrategy` maps target domains to remote resolution by default.
- Reality keeps Xray-controlled DNS behavior unless explicitly configured later.
- Static server IP plus SNI remains supported.


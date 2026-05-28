package auth

type RouteMeta struct {
	Version    int    `json:"v"`
	SessionID  string `json:"sid"`
	TargetHost string `json:"th"`
	TargetPort int    `json:"tp"`
	ClientID   string `json:"cid"`
	Purpose    string `json:"pur,omitempty"`
	Audience   string `json:"aud,omitempty"`
	Profile    string `json:"profile,omitempty"`

	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	NonceID   string `json:"nonce"`

	KeyID      string `json:"kid"`
	PolicyHint string `json:"policy,omitempty"`
}

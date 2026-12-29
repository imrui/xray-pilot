package types

// Protocol 协议类型常量
const (
	ProtocolVlessReality = "vless-reality"
	ProtocolVlessWSTLS   = "vless-ws-tls"
	ProtocolTrojan       = "trojan"
	ProtocolHysteria2    = "hysteria2"
	// http / socks 是面向运行时程序的明文代理入站（IP 白名单 + 可选认证），
	// 不面向订阅用户：订阅 URI / Clash / sing-box 输出一律不包含这两种协议。
	ProtocolHTTP  = "http"
	ProtocolSocks = "socks"
)

// 传输层常量，用于节点内端口冲突判定
const (
	TransportTCP = "tcp"
	TransportUDP = "udp"
)

// ProtocolTransport 返回协议占用的传输层。
// TCP 与 UDP 各自独立编址：同一端口号在不同传输层互不冲突
// （如 Reality 占 TCP 443，Hysteria2 可同时占 UDP 443）。
func ProtocolTransport(protocol string) string {
	switch protocol {
	case ProtocolHysteria2:
		return TransportUDP
	default:
		return TransportTCP
	}
}

// VlessRealitySettings VLESS+Reality 协议共享配置
// PrivateKey/PublicKey/ShortIds 为可选默认值，各节点可通过 NodeProfileKey 覆盖
type VlessRealitySettings struct {
	AllowEmptyShortID bool     `json:"allow_empty_short_id,omitempty"`
	SNI               string   `json:"sni"`
	Fingerprint       string   `json:"fingerprint"`            // TLS 指纹，如 chrome
	PrivateKey        string   `json:"private_key,omitempty"`  // 默认私钥（AES-GCM 加密存储）
	PublicKey         string   `json:"public_key,omitempty"`   // 默认公钥
	ShortIds          []string `json:"short_ids,omitempty"`    // 默认 short_id 列表
	MinClientVer      string   `json:"minClientVer,omitempty"` // 允许的最低 Xray 客户端版本（如 1.8.2）
	MaxClientVer      string   `json:"maxClientVer,omitempty"` // 允许的最高 Xray 客户端版本
	MaxTimeDiff       uint64   `json:"maxTimeDiff,omitempty"`  // 允许的最大客户端时间差（毫秒）
}

// VlessWSTLSSettings VLESS+WebSocket+TLS 协议共享配置
type VlessWSTLSSettings struct {
	Host string `json:"host"` // CDN 域名
	Path string `json:"path"` // WebSocket 路径
}

// TrojanSettings Trojan 协议共享配置
type TrojanSettings struct {
	SNI string `json:"sni"`
}

// Hysteria2Settings Hysteria2 协议共享配置
type Hysteria2Settings struct {
	SNI      string `json:"sni"`
	UpMbps   int    `json:"up_mbps"`
	DownMbps int    `json:"down_mbps"`
}

// Reality 默认参数：节点密钥与协议模板都未提供时的兜底值
const (
	DefaultRealitySNI         = "www.apple.com"
	DefaultRealityFingerprint = "chrome"
)

// RealityKeyMaterial 节点 Reality 密钥材料（per-node 覆盖，为空则 fallback 到 VlessRealitySettings）
type RealityKeyMaterial struct {
	AllowEmptyShortID bool     `json:"allow_empty_short_id,omitempty"`
	PrivateKey        string   `json:"private_key"` // AES-GCM 加密存储
	PublicKey         string   `json:"public_key"`
	ShortIds          []string `json:"short_ids"`              // short_id 列表，Xray 要求数组格式
	SNI               string   `json:"sni,omitempty"`          // 节点级 SNI 覆盖，空则继承协议模板
	Fingerprint       string   `json:"fingerprint,omitempty"`  // 节点级 TLS 指纹覆盖，空则继承协议模板
	MinClientVer      string   `json:"minClientVer,omitempty"` // 节点级最低客户端版本覆盖
	MaxClientVer      string   `json:"maxClientVer,omitempty"` // 节点级最高客户端版本覆盖
	MaxTimeDiff       uint64   `json:"maxTimeDiff,omitempty"`  // 节点级最大时间差（毫秒）覆盖
}

// EffectiveRealitySNI 返回 Reality 实际使用的 SNI：节点密钥覆盖 > 协议模板 > 默认。
// 订阅 URI / Clash / sing-box / xray inbound 生成必须统一走此 helper，
// 否则节点级 SNI 覆盖只在部分输出生效，客户端握手用错 SNI。
func EffectiveRealitySNI(profile *VlessRealitySettings, key *RealityKeyMaterial) string {
	if key != nil && key.SNI != "" {
		return key.SNI
	}
	if profile != nil && profile.SNI != "" {
		return profile.SNI
	}
	return DefaultRealitySNI
}

// EffectiveRealityFingerprint 返回 Reality 实际使用的 TLS 指纹：节点密钥覆盖 > 协议模板 > 默认。
func EffectiveRealityFingerprint(profile *VlessRealitySettings, key *RealityKeyMaterial) string {
	if key != nil && key.Fingerprint != "" {
		return key.Fingerprint
	}
	if profile != nil && profile.Fingerprint != "" {
		return profile.Fingerprint
	}
	return DefaultRealityFingerprint
}

// EffectiveRealityMinClientVer 返回 Reality 实际使用的 minClientVer：节点覆盖 > 协议模板 > 空。
func EffectiveRealityMinClientVer(profile *VlessRealitySettings, key *RealityKeyMaterial) string {
	if key != nil && key.MinClientVer != "" {
		return key.MinClientVer
	}
	if profile != nil && profile.MinClientVer != "" {
		return profile.MinClientVer
	}
	return ""
}

// EffectiveRealityMaxClientVer 返回 Reality 实际使用的 maxClientVer：节点覆盖 > 协议模板 > 空。
func EffectiveRealityMaxClientVer(profile *VlessRealitySettings, key *RealityKeyMaterial) string {
	if key != nil && key.MaxClientVer != "" {
		return key.MaxClientVer
	}
	if profile != nil && profile.MaxClientVer != "" {
		return profile.MaxClientVer
	}
	return ""
}

// EffectiveRealityMaxTimeDiff 返回 Reality 实际使用的 maxTimeDiff：节点覆盖 > 协议模板 > 0。
func EffectiveRealityMaxTimeDiff(profile *VlessRealitySettings, key *RealityKeyMaterial) uint64 {
	if key != nil && key.MaxTimeDiff > 0 {
		return key.MaxTimeDiff
	}
	if profile != nil && profile.MaxTimeDiff > 0 {
		return profile.MaxTimeDiff
	}
	return 0
}

// TLSCertMaterial 节点 TLS 证书材料
type TLSCertMaterial struct {
	CertPath string `json:"cert_path"`
	KeyPath  string `json:"key_path"`
}

// ProxyAccount http/socks 代理的认证账号
type ProxyAccount struct {
	User string `json:"user"`
	Pass string `json:"pass"`
}

// ProxyInboundSettings http/socks 代理协议配置（协议模板与节点密钥共用同一结构）。
// AllowedIPs 为来源 IP 白名单（支持单 IP 与 CIDR），通过 xray routing 规则实现：
// 白名单内 → direct，其余同 inbound 流量 → blackhole。
// AllowedIPs 与 Accounts 至少配置一项，否则配置生成会拒绝（防止公网开放代理）。
// AllowPrivate 控制白名单来源能否通过代理访问内网目标（geoip:private），
// 默认 false——放开意味着被入侵的白名单程序可触达云元数据地址与节点本机服务。
// 用指针以区分"未设置（继承模板）"与"显式 false（覆盖模板的 true）"。
type ProxyInboundSettings struct {
	AllowedIPs   []string       `json:"allowed_ips,omitempty"`
	Accounts     []ProxyAccount `json:"accounts,omitempty"`
	AllowPrivate *bool          `json:"allow_private,omitempty"`
}

// EffectiveProxyAllowedIPs 返回代理实际使用的白名单：节点密钥覆盖 > 协议模板。
// 所有消费方（xray inbound 生成、routing 规则生成）必须统一走此 helper。
func EffectiveProxyAllowedIPs(profile, key *ProxyInboundSettings) []string {
	if key != nil && len(key.AllowedIPs) > 0 {
		return key.AllowedIPs
	}
	if profile != nil {
		return profile.AllowedIPs
	}
	return nil
}

// EffectiveProxyAccounts 返回代理实际使用的认证账号：节点密钥覆盖 > 协议模板。
func EffectiveProxyAccounts(profile, key *ProxyInboundSettings) []ProxyAccount {
	if key != nil && len(key.Accounts) > 0 {
		return key.Accounts
	}
	if profile != nil {
		return profile.Accounts
	}
	return nil
}

// EffectiveProxyAllowPrivate 返回代理是否放行内网目标：节点密钥覆盖 > 协议模板 > 默认 false。
func EffectiveProxyAllowPrivate(profile, key *ProxyInboundSettings) bool {
	if key != nil && key.AllowPrivate != nil {
		return *key.AllowPrivate
	}
	if profile != nil && profile.AllowPrivate != nil {
		return *profile.AllowPrivate
	}
	return false
}

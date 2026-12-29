package service

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/imrui/xray-pilot/internal/dto"
	"github.com/imrui/xray-pilot/internal/entity"
	"github.com/imrui/xray-pilot/internal/repository"
	"github.com/imrui/xray-pilot/internal/xray"
	"github.com/imrui/xray-pilot/pkg/crypto"
	"github.com/imrui/xray-pilot/pkg/types"
)

// ProfileService 协议接入配置管理服务
type ProfileService struct {
	profileRepo *repository.InboundProfileRepository
}

func NewProfileService() *ProfileService {
	return &ProfileService{
		profileRepo: repository.NewInboundProfileRepository(),
	}
}

func (s *ProfileService) Create(req *dto.CreateProfileRequest) (*dto.ProfileResponse, error) {
	active := true
	if req.Active != nil {
		active = *req.Active
	}
	p := &entity.InboundProfile{
		Name:     req.Name,
		Protocol: req.Protocol,
		Port:     req.Port,
		Settings: normalizeSettingsJSON(req.Settings),
		Active:   active,
		Remark:   req.Remark,
	}
	if p.Protocol == types.ProtocolVlessReality {
		var err error
		p.Settings, err = normalizeRealityShortIDs(p.Settings, "")
		if err != nil {
			return nil, err
		}
	}
	if err := s.profileRepo.Create(p); err != nil {
		return nil, fmt.Errorf("创建协议配置失败: %w", err)
	}
	return toProfileResponse(p), nil
}

func (s *ProfileService) Update(id uint, req *dto.UpdateProfileRequest) (*dto.ProfileResponse, error) {
	p, err := s.profileRepo.FindByID(id)
	if err != nil {
		return nil, errors.New("协议配置不存在")
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		p.Name = *req.Name
	}
	if req.Protocol != nil && *req.Protocol != "" {
		p.Protocol = *req.Protocol
	}
	if req.Port != nil && *req.Port != 0 {
		p.Port = *req.Port
	}
	if len(req.Settings) > 0 {
		raw := normalizeSettingsJSON(req.Settings)
		if p.Protocol == types.ProtocolVlessReality {
			raw, err = normalizeRealityShortIDs(raw, p.Settings)
			if err != nil {
				return nil, err
			}
		}
		p.Settings = raw
	}
	if req.Active != nil {
		p.Active = *req.Active
	}
	if req.Remark != nil {
		p.Remark = *req.Remark
	}
	if err := s.profileRepo.Update(p); err != nil {
		return nil, err
	}
	return toProfileResponse(p), nil
}

func (s *ProfileService) Delete(id uint) error {
	if err := s.profileRepo.Delete(id); err != nil {
		return err
	}
	return nil
}

func (s *ProfileService) List(page, pageSize int, keyword, protocol string, keywordProtocols []string) ([]dto.ProfileResponse, int64, error) {
	profiles, total, err := s.profileRepo.List(page, pageSize, keyword, protocol, keywordProtocols)
	if err != nil {
		return nil, 0, err
	}
	result := make([]dto.ProfileResponse, 0, len(profiles))
	for i := range profiles {
		result = append(result, *toProfileResponse(&profiles[i]))
	}
	return result, total, nil
}

func (s *ProfileService) GetByID(id uint) (*dto.ProfileResponse, error) {
	p, err := s.profileRepo.FindByID(id)
	if err != nil {
		return nil, errors.New("协议配置不存在")
	}
	return toProfileResponse(p), nil
}

// ensureNoPortConflict 校验在指定节点上、给定传输层与端口未被其他协议占用。
// 排除 profileID 自身（覆盖保存场景）。TCP 与 UDP 各自独立编址，互不冲突。
func (s *ProfileService) ensureNoPortConflict(nodeID, profileID uint, transport string, port int) error {
	keys, err := s.profileRepo.FindKeysForNode(nodeID)
	if err != nil {
		return fmt.Errorf("校验端口冲突失败: %w", err)
	}
	for i := range keys {
		k := keys[i]
		if k.ProfileID == profileID || k.Profile == nil {
			continue
		}
		if types.ProtocolTransport(k.Profile.Protocol) == transport && k.EffectivePort() == port {
			return fmt.Errorf("端口冲突：%s 端口 %d 已被协议[%s]占用，请改用其他端口", transport, port, k.Profile.Name)
		}
	}
	return nil
}

// UpsertNodeKey 创建或更新节点密钥材料，对 Reality 私钥进行 AES-GCM 加密
func (s *ProfileService) UpsertNodeKey(nodeID, profileID uint, req *dto.UpsertNodeKeyRequest) (*dto.NodeKeyResponse, error) {
	profile, err := s.profileRepo.FindByID(profileID)
	if err != nil {
		return nil, errors.New("协议配置不存在")
	}

	// 计算实际监听端口（节点覆盖优先）并校验同节点端口冲突
	portOverride := 0
	if req.Port != nil && *req.Port > 0 {
		portOverride = *req.Port
	}
	effPort := profile.Port
	if portOverride > 0 {
		effPort = portOverride
	}
	if err := s.ensureNoPortConflict(nodeID, profileID, types.ProtocolTransport(profile.Protocol), effPort); err != nil {
		return nil, err
	}

	settingsJSON := normalizeSettingsJSON(req.Settings)
	// 对 Reality 私钥加密存储
	if profile.Protocol == types.ProtocolVlessReality {
		previous := ""
		if keys, readErr := s.profileRepo.FindKeysForNode(nodeID); readErr != nil {
			return nil, readErr
		} else {
			for _, key := range keys {
				if key.ProfileID == profileID {
					previous = key.Settings
				}
			}
		}
		settingsJSON, err = normalizeRealityShortIDs(settingsJSON, previous)
		if err != nil {
			return nil, err
		}
		settingsJSON, err = encryptRealityKey(settingsJSON)
		if err != nil {
			return nil, fmt.Errorf("加密私钥失败: %w", err)
		}
	}

	key := &entity.NodeProfileKey{
		NodeID:    nodeID,
		ProfileID: profileID,
		Settings:  settingsJSON,
		Port:      portOverride,
	}
	if err := s.profileRepo.UpsertKey(key); err != nil {
		if errors.Is(err, repository.ErrNodeKeyLocked) {
			return nil, err
		}
		return nil, fmt.Errorf("保存节点密钥失败: %w", err)
	}
	return toNodeKeyResponse(key), nil
}

func normalizeRealityShortIDs(raw, previous string) (string, error) {
	if raw == "" {
		return raw, nil
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return "", fmt.Errorf("Reality 设置必须是 JSON 对象")
	}
	var next, old types.RealityKeyMaterial
	if err := json.Unmarshal([]byte(raw), &next); err != nil {
		return "", err
	}
	_ = json.Unmarshal([]byte(previous), &old)
	legacyEmpty := previous != "" && old.PrivateKey != "" && len(old.ShortIds) == 0
	for _, sid := range old.ShortIds {
		if sid == "" {
			legacyEmpty = true
		}
	}
	if len(next.ShortIds) == 0 && next.PrivateKey != "" {
		if next.AllowEmptyShortID || legacyEmpty {
			next.ShortIds = []string{""}
		} else {
			sid, err := xray.GenerateShortID()
			if err != nil {
				return "", err
			}
			next.ShortIds = []string{sid}
		}
	}
	for _, sid := range next.ShortIds {
		if sid == "" {
			if !next.AllowEmptyShortID && !legacyEmpty {
				return "", fmt.Errorf("空 shortId 需要显式设置 allow_empty_short_id；默认关闭")
			}
			continue
		}
		if _, err := hex.DecodeString(sid); err != nil || len(sid) > 16 {
			return "", fmt.Errorf("shortId 必须是最多 16 位的偶数长度十六进制")
		}
	}
	if err := validateRealityClientVer("minClientVer", next.MinClientVer); err != nil {
		return "", err
	}
	if err := validateRealityClientVer("maxClientVer", next.MaxClientVer); err != nil {
		return "", err
	}
	if len(next.ShortIds) > 0 {
		data, _ := json.Marshal(next.ShortIds)
		values["short_ids"] = data
	}
	data, err := json.Marshal(values)
	return string(data), err
}

func validateRealityClientVer(field, v string) error {
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ".")
	if len(parts) > 3 {
		return fmt.Errorf("%s 格式无效，应为 x.y.z（如 1.8.2）", field)
	}
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > 255 {
			return fmt.Errorf("%s 格式无效，每段须为 0-255 的数字（如 1.8.2）", field)
		}
	}
	return nil
}

// GetNodeKeys 获取节点关联的所有协议密钥（编辑场景返回可编辑明文）
func (s *ProfileService) GetNodeKeys(nodeID uint) ([]dto.NodeKeyResponse, error) {
	keys, err := s.profileRepo.FindKeysForNode(nodeID)
	if err != nil {
		return nil, err
	}
	result := make([]dto.NodeKeyResponse, 0, len(keys))
	for i := range keys {
		result = append(result, *toNodeKeyResponse(&keys[i]))
	}
	return result, nil
}

// DeleteNodeKey 删除节点与协议的关联密钥
func (s *ProfileService) DeleteNodeKey(nodeID, profileID uint) error {
	if err := s.profileRepo.DeleteKey(nodeID, profileID); err != nil {
		if errors.Is(err, repository.ErrNodeKeyLocked) {
			return err
		}
		return err
	}
	return nil
}

// KeygenForNode 为节点+协议自动生成并存储密钥对（仅支持 vless-reality）
func (s *ProfileService) KeygenForNode(nodeID, profileID uint) (*dto.NodeKeyResponse, error) {
	profile, err := s.profileRepo.FindByID(profileID)
	if err != nil {
		return nil, errors.New("协议配置不存在")
	}
	if profile.Protocol != types.ProtocolVlessReality {
		return nil, errors.New("仅支持 vless-reality 协议自动生成密钥")
	}

	// 自动生成走协议模板端口，校验同节点端口冲突
	if err := s.ensureNoPortConflict(nodeID, profileID, types.ProtocolTransport(profile.Protocol), profile.Port); err != nil {
		return nil, err
	}

	privKey, pubKey, err := xray.GenerateX25519KeyPair()
	if err != nil {
		return nil, fmt.Errorf("生成密钥对失败: %w", err)
	}
	shortIDs := make([]string, 0, 6)
	for i := 0; i < 6; i++ {
		shortID, genErr := xray.GenerateShortID()
		if genErr != nil {
			return nil, fmt.Errorf("生成 short_id 失败: %w", genErr)
		}
		shortIDs = append(shortIDs, shortID)
	}

	// 加密私钥后存储
	encPrivKey, err := crypto.Encrypt(privKey)
	if err != nil {
		return nil, fmt.Errorf("加密私钥失败: %w", err)
	}

	km := types.RealityKeyMaterial{
		PrivateKey: encPrivKey,
		PublicKey:  pubKey,
		ShortIds:   shortIDs,
	}
	settingsJSON, err := json.Marshal(km)
	if err != nil {
		return nil, fmt.Errorf("序列化密钥材料失败: %w", err)
	}

	key := &entity.NodeProfileKey{
		NodeID:    nodeID,
		ProfileID: profileID,
		Settings:  string(settingsJSON),
	}
	if err := s.profileRepo.UpsertKey(key); err != nil {
		if errors.Is(err, repository.ErrNodeKeyLocked) {
			return nil, err
		}
		return nil, fmt.Errorf("保存节点密钥失败: %w", err)
	}
	return toNodeKeyResponse(key), nil
}

// SetNodeKeyLocked 更新节点协议锁定状态
func (s *ProfileService) SetNodeKeyLocked(nodeID, profileID uint, locked bool) error {
	keys, err := s.profileRepo.FindKeysForNode(nodeID)
	if err != nil {
		return err
	}
	found := false
	for _, key := range keys {
		if key.ProfileID == profileID {
			found = true
			break
		}
	}
	if !found {
		return errors.New("节点协议不存在，请先保存节点密钥")
	}
	return s.profileRepo.SetKeyLocked(nodeID, profileID, locked)
}

// ---- 内部工具 ----

func toProfileResponse(p *entity.InboundProfile) *dto.ProfileResponse {
	var settings json.RawMessage
	if p.Settings != "" {
		settings = json.RawMessage(p.Settings)
	}
	return &dto.ProfileResponse{
		ID:        p.ID,
		Name:      p.Name,
		Protocol:  p.Protocol,
		Port:      p.Port,
		Settings:  settings,
		Active:    p.Active,
		Remark:    p.Remark,
		CreatedAt: p.CreatedAt.Format(time.RFC3339),
		UpdatedAt: p.UpdatedAt.Format(time.RFC3339),
	}
}

// toNodeKeyResponse 返回节点密钥响应；Reality 私钥在返回前解密，供编辑界面直接使用
func toNodeKeyResponse(k *entity.NodeProfileKey) *dto.NodeKeyResponse {
	var settings json.RawMessage
	decoded := decryptRealityKey(k.Settings)
	if decoded != "" {
		settings = json.RawMessage(decoded)
	}
	return &dto.NodeKeyResponse{
		NodeID:    k.NodeID,
		ProfileID: k.ProfileID,
		Settings:  settings,
		Port:      k.Port,
		Locked:    k.Locked,
		CreatedAt: k.CreatedAt.Format(time.RFC3339),
		UpdatedAt: k.UpdatedAt.Format(time.RFC3339),
	}
}

// normalizeSettingsJSON 规范化 settings 存储格式
// 若前端将 JSON 作为字符串值发送（二次编码），先展开为 JSON 对象字符串
func normalizeSettingsJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	// 如果是 JSON string（首字节为引号），展开内层字符串
	if raw[0] == '"' {
		var unwrapped string
		if err := json.Unmarshal(raw, &unwrapped); err == nil {
			return unwrapped
		}
	}
	return string(raw)
}

// decryptRealityKey 将 settings JSON 中的 private_key 从密文还原为明文，保留其余字段。
// 若不是 Reality 密钥材料或解密失败，则返回原始 settings，避免影响非加密协议。
func decryptRealityKey(settings string) string {
	if settings == "" {
		return settings
	}

	var values map[string]json.RawMessage
	if err := json.Unmarshal([]byte(settings), &values); err != nil {
		return settings
	}
	rawKey, ok := values["private_key"]
	if !ok {
		return settings
	}
	var encKey string
	if err := json.Unmarshal(rawKey, &encKey); err != nil || encKey == "" {
		return settings
	}
	plain, err := crypto.Decrypt(encKey)
	if err != nil {
		return settings
	}
	plainJSON, err := json.Marshal(plain)
	if err != nil {
		return settings
	}
	values["private_key"] = plainJSON
	decoded, err := json.Marshal(values)
	if err != nil {
		return settings
	}
	return string(decoded)
}

// encryptRealityKey 对 Reality settings JSON 中的 private_key 字段加密，保留其余字段。
func encryptRealityKey(settingsJSON string) (string, error) {
	var values map[string]json.RawMessage
	if err := json.Unmarshal([]byte(settingsJSON), &values); err != nil {
		return "", fmt.Errorf("解析密钥材料失败: %w", err)
	}
	rawKey, ok := values["private_key"]
	if !ok {
		return settingsJSON, nil
	}
	var privKey string
	if err := json.Unmarshal(rawKey, &privKey); err != nil {
		return "", fmt.Errorf("解析私钥字段失败: %w", err)
	}
	if privKey == "" {
		return settingsJSON, nil
	}
	encKey, err := crypto.Encrypt(privKey)
	if err != nil {
		return "", err
	}
	encJSON, err := json.Marshal(encKey)
	if err != nil {
		return "", err
	}
	values["private_key"] = encJSON
	data, err := json.Marshal(values)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

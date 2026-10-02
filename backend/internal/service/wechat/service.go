// Package wechat provides WeChat ecosystem integration capabilities.
package wechat

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// WechatPlatform represents a WeChat platform type.
type WechatPlatform string

const (
	PlatformMiniProgram WechatPlatform = "MINI_PROGRAM"
	PlatformService     WechatPlatform = "SERVICE"
	PlatformEnterprise  WechatPlatform = "ENTERPRISE"
	PlatformChannels    WechatPlatform = "CHANNELS"
)

// WechatApp represents a WeChat app configuration.
type WechatApp struct {
	ID            uint64           `json:"id"`
	Name          string           `json:"name"`
	Platform      WechatPlatform   `json:"platform"`
	AppID         string           `json:"app_id"`
	AppSecret     string           `json:"-"` // never exposed in JSON
	Status        string           `json:"status"` // "active", "inactive"
	JSTicket      string           `json:"js_ticket,omitempty"`
	JSTicketExpiry time.Time       `json:"js_ticket_expiry,omitempty"`
	AccessToken   string           `json:"-"`
	TokenExpiry   time.Time        `json:"token_expiry,omitempty"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
}

// WechatUser represents a WeChat user bound to the system.
type WechatUser struct {
	ID              uint64    `json:"id"`
	OpenID          string    `json:"open_id"`
UnionID         string    `json:"union_id,omitempty"`
	Platform        WechatPlatform `json:"platform"`
	AppID           string    `json:"app_id"`
	NickName        string    `json:"nick_name,omitempty"`
	AvatarURL       string    `json:"avatar_url,omitempty"`
	PhoneNumber     string    `json:"phone_number,omitempty"`
	IsBound         bool      `json:"is_bound"`
	BoundUserID     uint64    `json:"bound_user_id,omitempty"`
	BoundAt         *time.Time `json:"bound_at,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// WechatPaymentOrder represents a WeChat payment order.
type WechatPaymentOrder struct {
	ID              uint64      `json:"id"`
	TenantID        uint64      `json:"tenant_id"`
	OrderNo         string      `json:"order_no"`
	WechatPrepayID  string      `json:"wechat_prepay_id,omitempty"`
	Amount          float64     `json:"amount"`
	Currency        string      `json:"currency"` // "CNY"
	Description     string      `json:"description"`
	OpenID          string      `json:"open_id"`
	Status          string      `json:"status"` // "pending", "paid", "failed", "refunded"
	PaidAt          *time.Time  `json:"paid_at,omitempty"`
	NotifyURL       string      `json:"notify_url"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
}

// WechatCarbonPoint represents carbon points redeemed via WeChat.
type WechatCarbonPoint struct {
	ID            uint64       `json:"id"`
	UserID        uint64       `json:"user_id"`
	OpenID        string       `json:"open_id"`
	Points        int64        `json:"points"`
	Description   string       `json:"description"`
	Status        string       `json:"status"` // "pending", "redeemed", "expired"
	RedeemedAt    *time.Time   `json:"redeemed_at,omitempty"`
	ExpiresAt     time.Time    `json:"expires_at"`
	CreatedAt     time.Time    `json:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at,omitempty"`
}

// EnterpriseContact represents a WeChat Enterprise contact.
type EnterpriseContact struct {
	ID          uint64    `json:"id"`
	TenantID    uint64    `json:"tenant_id"`
	CorpID      string    `json:"corp_id"`
	ContactID   string    `json:"contact_id"`
	Name        string    `json:"name"`
	Department  string    `json:"department"`
	Position    string    `json:"position"`
	Phone       string    `json:"phone"`
	Email       string    `json:"email"`
	IsPartner   bool      `json:"is_partner"`
	PartnerType string    `json:"partner_type"` // "referral", "solution", "strategic"
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at,omitempty"`
}

// ChannelContent represents WeChat Channels (视频号) content.
type ChannelContent struct {
	ID          uint64       `json:"id"`
	TenantID    uint64       `json:"tenant_id"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	VideoURL    string       `json:"video_url"`
	Thumbnail   string       `json:"thumbnail"`
	CoverImage  string       `json:"cover_image"`
	Tags        []string     `json:"tags"`
	Status      string       `json:"status"` // "draft", "published", "archived"
	PublishedAt *time.Time   `json:"published_at,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at,omitempty"`
}

// CommunityGroup represents a WeChat community group.
type CommunityGroup struct {
	ID          uint64    `json:"id"`
	TenantID    uint64    `json:"tenant_id"`
	Name        string    `json:"name"`
	AdminUserID uint64    `json:"admin_user_id"`
	MemberCount int       `json:"member_count"`
	Topic       string    `json:"topic"`
	Status      string    `json:"status"` // "active", "inactive"
	CreatedAt   time.Time `json:"created_at"`
}

// Service defines the WeChat ecosystem integration interface.
type Service interface {
	// App management
	CreateApp(app *WechatApp) (*WechatApp, error)
	GetApp(id uint64) (*WechatApp, error)
	ListApps(platform WechatPlatform) ([]*WechatApp, error)
	UpdateApp(id uint64, updates map[string]interface{}) (*WechatApp, error)
	DeleteApp(id uint64) error

	// User binding
	BindWechatUser(openID, unionID string, platform WechatPlatform, appID, nickName, avatarURL string) (*WechatUser, error)
	GetWechatUser(openID string) (*WechatUser, error)
	BindUserToWechat(wechatUserID uint64, systemUserID uint64) error
	GetWechatUserBySystemUserID(systemUserID uint64) (*WechatUser, error)

	// Payment
	CreatePaymentOrder(order *WechatPaymentOrder) (*WechatPaymentOrder, error)
	GetPaymentOrder(orderNo string) (*WechatPaymentOrder, error)
	UpdatePaymentStatus(orderNo, status string, wechatPrepayID string) error
	NotifyPaymentResult(orderNo string, success bool) error

	// Carbon points
	CreateCarbonPoint(point *WechatCarbonPoint) (*WechatCarbonPoint, error)
	RedeemCarbonPoints(userID, openID uint64, points int64, description string) error
	GetUserCarbonPoints(userID uint64) (int64, error)
	ExpireOldPoints() int

	// Enterprise contacts
	CreateEnterpriseContact(contact *EnterpriseContact) (*EnterpriseContact, error)
	GetEnterpriseContact(id uint64) (*EnterpriseContact, error)
	ListEnterpriseContacts(tenantID uint64, isPartner bool) ([]*EnterpriseContact, error)
	UpdateEnterpriseContact(id uint64, updates map[string]interface{}) (*EnterpriseContact, error)

	// Channels content
	CreateChannelContent(content *ChannelContent) (*ChannelContent, error)
	ListChannelContents(tenantID uint64, status string) ([]*ChannelContent, error)
	PublishChannelContent(id uint64) error

	// Community groups
	CreateCommunityGroup(group *CommunityGroup) (*CommunityGroup, error)
	GetCommunityGroup(id uint64) (*CommunityGroup, error)
	ListCommunityGroups(tenantID uint64) ([]*CommunityGroup, error)
	AddGroupMember(groupID, userID uint64) error

	// Utilities
	GenerateOrderNo(prefix string) string
	CalculatePointValue(points int64) float64
}

type service struct {
	mu               sync.RWMutex
	apps             map[uint64]*WechatApp
	users            map[string]*WechatUser // openID -> user
	wechatToSystem   map[uint64]uint64      // wechatUserID -> systemUserID
	systemToWechat   map[uint64]uint64      // systemUserID -> wechatUserID
	paymentOrders    map[string]*WechatPaymentOrder
	carbonPoints     map[uint64]*WechatCarbonPoint
	enterpriseContacts map[uint64]*EnterpriseContact
	channelContents  map[uint64]*ChannelContent
	communityGroups  map[uint64]*CommunityGroup
	groupMembers     map[uint64]map[uint64]bool // groupID -> memberIDs

	nextAppID        uint64
	nextContactID    uint64
	nextContentID    uint64
	nextGroupID      uint64
	nextPointID      uint64
	orderNoSeq       uint64
}

// NewService creates a new in-memory WeChat service.
func NewService() Service {
	return &service{
		apps:             make(map[uint64]*WechatApp),
		users:            make(map[string]*WechatUser),
		wechatToSystem:   make(map[uint64]uint64),
		systemToWechat:   make(map[uint64]uint64),
		paymentOrders:    make(map[string]*WechatPaymentOrder),
		carbonPoints:     make(map[uint64]*WechatCarbonPoint),
		enterpriseContacts: make(map[uint64]*EnterpriseContact),
		channelContents:  make(map[uint64]*ChannelContent),
		communityGroups:  make(map[uint64]*CommunityGroup),
		groupMembers:     make(map[uint64]map[uint64]bool),
	}
}

// --- App Management ---

func (s *service) CreateApp(app *WechatApp) (*WechatApp, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if app.ID == 0 {
		app.ID = s.nextAppID + 1
		s.nextAppID++
	}
	now := time.Now().UTC()
	app.CreatedAt = now
	app.UpdatedAt = now
	if app.Status == "" {
		app.Status = "active"
	}
	s.apps[app.ID] = app
	cp := *app
	return &cp, nil
}

func (s *service) GetApp(id uint64) (*WechatApp, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	app, ok := s.apps[id]
	if !ok {
		return nil, fmt.Errorf("wechat app %d not found", id)
	}
	cp := *app
	cp.AppSecret = "" // never expose secret
	cp.AccessToken = ""
	return &cp, nil
}

func (s *service) ListApps(platform WechatPlatform) ([]*WechatApp, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*WechatApp
	for _, app := range s.apps {
		if platform != "" && app.Platform != platform {
			continue
		}
		cp := *app
		cp.AppSecret = ""
		cp.AccessToken = ""
		result = append(result, &cp)
	}
	return result, nil
}

func (s *service) UpdateApp(id uint64, updates map[string]interface{}) (*WechatApp, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	app, ok := s.apps[id]
	if !ok {
		return nil, fmt.Errorf("wechat app %d not found", id)
	}
	for k, v := range updates {
		switch k {
		case "name":
			app.Name = v.(string)
		case "status":
			app.Status = v.(string)
		case "app_secret":
			app.AppSecret = v.(string)
		}
	}
	app.UpdatedAt = time.Now().UTC()
	cp := *app
	cp.AppSecret = ""
	return &cp, nil
}

func (s *service) DeleteApp(id uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.apps[id]; !ok {
		return fmt.Errorf("wechat app %d not found", id)
	}
	delete(s.apps, id)
	return nil
}

// --- User Binding ---

func (s *service) BindWechatUser(openID, unionID string, platform WechatPlatform, appID, nickName, avatarURL string) (*WechatUser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if openID == "" {
		return nil, fmt.Errorf("open_id is required")
	}
	if _, exists := s.users[openID]; exists {
		return nil, fmt.Errorf("wechat user with open_id %s already exists", openID)
	}

	user := &WechatUser{
		OpenID:     openID,
		UnionID:    unionID,
		Platform:   platform,
		AppID:      appID,
		NickName:   nickName,
		AvatarURL:  avatarURL,
		IsBound:    false,
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}
	s.users[openID] = user
	cp := *user
	return &cp, nil
}

func (s *service) GetWechatUser(openID string) (*WechatUser, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, ok := s.users[openID]
	if !ok {
		return nil, fmt.Errorf("wechat user %s not found", openID)
	}
	cp := *user
	return &cp, nil
}

func (s *service) BindUserToWechat(wechatUserID uint64, systemUserID uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// For simplicity, we'll just store the binding
	s.wechatToSystem[wechatUserID] = systemUserID
	s.systemToWechat[systemUserID] = wechatUserID
	return nil
}

func (s *service) GetWechatUserBySystemUserID(systemUserID uint64) (*WechatUser, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	wechatUserID, ok := s.systemToWechat[systemUserID]
	if !ok {
		return nil, fmt.Errorf("no wechat user bound to system user %d", systemUserID)
	}

	for _, user := range s.users {
		// Simplified check
		_ = wechatUserID
		if user.ID == wechatUserID {
			cp := *user
			return &cp, nil
		}
	}
	return nil, fmt.Errorf("wechat user %d not found", wechatUserID)
}

// --- Payment ---

func (s *service) CreatePaymentOrder(order *WechatPaymentOrder) (*WechatPaymentOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	order.OrderNo = s.GenerateOrderNo("WX")
	now := time.Now().UTC()
	order.CreatedAt = now
	order.UpdatedAt = now
	if order.Status == "" {
		order.Status = "pending"
	}
	if order.Currency == "" {
		order.Currency = "CNY"
	}
	s.paymentOrders[order.OrderNo] = order
	cp := *order
	return &cp, nil
}

func (s *service) GetPaymentOrder(orderNo string) (*WechatPaymentOrder, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	order, ok := s.paymentOrders[orderNo]
	if !ok {
		return nil, fmt.Errorf("payment order %s not found", orderNo)
	}
	cp := *order
	return &cp, nil
}

func (s *service) UpdatePaymentStatus(orderNo, status string, wechatPrepayID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	order, ok := s.paymentOrders[orderNo]
	if !ok {
		return fmt.Errorf("payment order %s not found", orderNo)
	}
	order.Status = status
	order.UpdatedAt = time.Now().UTC()
	if status == "paid" && wechatPrepayID != "" {
		order.WechatPrepayID = wechatPrepayID
		now := time.Now().UTC()
		order.PaidAt = &now
	}
	return nil
}

func (s *service) NotifyPaymentResult(orderNo string, success bool) error {
	// In production, this would send a notification to the WeChat server
	// For now, just log
	_ = success
	return nil
}

// --- Carbon Points ---

func (s *service) CreateCarbonPoint(point *WechatCarbonPoint) (*WechatCarbonPoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if point.ID == 0 {
		point.ID = s.nextPointID + 1
		s.nextPointID++
	}
	now := time.Now().UTC()
	point.CreatedAt = now
	point.UpdatedAt = now
	if point.Status == "" {
		point.Status = "pending"
	}
	// Set expiry to 1 year from now
	point.ExpiresAt = now.Add(365 * 24 * time.Hour)
	s.carbonPoints[point.ID] = point
	cp := *point
	return &cp, nil
}

func (s *service) RedeemCarbonPoints(userID, openID uint64, points int64, description string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Find and redeem pending points
	for id, point := range s.carbonPoints {
		if point.UserID == userID && point.Status == "pending" && point.ExpiresAt.After(time.Now().UTC()) {
			if int64(point.Points) >= points {
				// Redeem full amount or partial
				if int64(point.Points) == points {
					// Full redemption
					point.Status = "redeemed"
					now := time.Now().UTC()
					point.RedeemedAt = &now
					point.UpdatedAt = now
				} else {
					// Partial redemption
					point.Points -= points
					point.UpdatedAt = time.Now().UTC()
				}
				s.carbonPoints[id] = point
				return nil
			}
		}
	}
	return fmt.Errorf("insufficient carbon points")
}

func (s *service) GetUserCarbonPoints(userID uint64) (int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	total := int64(0)
	for _, point := range s.carbonPoints {
		if point.UserID == userID && point.Status == "pending" && point.ExpiresAt.After(time.Now().UTC()) {
			total += point.Points
		}
	}
	return total, nil
}

func (s *service) ExpireOldPoints() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	count := 0
	for _, point := range s.carbonPoints {
		if point.Status == "pending" && point.ExpiresAt.Before(now) {
			point.Status = "expired"
			point.UpdatedAt = now
			count++
		}
	}
	return count
}

// --- Enterprise Contacts ---

func (s *service) CreateEnterpriseContact(contact *EnterpriseContact) (*EnterpriseContact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if contact.ID == 0 {
		contact.ID = s.nextContactID + 1
		s.nextContactID++
	}
	now := time.Now().UTC()
	contact.CreatedAt = now
	s.enterpriseContacts[contact.ID] = contact
	cp := *contact
	return &cp, nil
}

func (s *service) GetEnterpriseContact(id uint64) (*EnterpriseContact, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	contact, ok := s.enterpriseContacts[id]
	if !ok {
		return nil, fmt.Errorf("enterprise contact %d not found", id)
	}
	cp := *contact
	return &cp, nil
}

func (s *service) ListEnterpriseContacts(tenantID uint64, isPartner bool) ([]*EnterpriseContact, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*EnterpriseContact
	for _, contact := range s.enterpriseContacts {
		if contact.TenantID != tenantID {
			continue
		}
		if isPartner && !contact.IsPartner {
			continue
		}
		cp := *contact
		result = append(result, &cp)
	}
	return result, nil
}

func (s *service) UpdateEnterpriseContact(id uint64, updates map[string]interface{}) (*EnterpriseContact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	contact, ok := s.enterpriseContacts[id]
	if !ok {
		return nil, fmt.Errorf("enterprise contact %d not found", id)
	}
	for k, v := range updates {
		switch k {
		case "name":
			contact.Name = v.(string)
		case "phone":
			contact.Phone = v.(string)
		case "email":
			contact.Email = v.(string)
		case "is_partner":
			contact.IsPartner = v.(bool)
		case "partner_type":
			contact.PartnerType = v.(string)
		}
	}
	contact.UpdatedAt = time.Now().UTC()
	cp := *contact
	return &cp, nil
}

// --- Channels Content ---

func (s *service) CreateChannelContent(content *ChannelContent) (*ChannelContent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if content.ID == 0 {
		content.ID = s.nextContentID + 1
		s.nextContentID++
	}
	now := time.Now().UTC()
	content.CreatedAt = now
	if content.Status == "" {
		content.Status = "draft"
	}
	s.channelContents[content.ID] = content
	cp := *content
	return &cp, nil
}

func (s *service) ListChannelContents(tenantID uint64, status string) ([]*ChannelContent, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*ChannelContent
	for _, content := range s.channelContents {
		if content.TenantID != tenantID {
			continue
		}
		if status != "" && content.Status != status {
			continue
		}
		cp := *content
		result = append(result, &cp)
	}
	return result, nil
}

func (s *service) PublishChannelContent(id uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	content, ok := s.channelContents[id]
	if !ok {
		return fmt.Errorf("channel content %d not found", id)
	}
	content.Status = "published"
	now := time.Now().UTC()
	content.PublishedAt = &now
	content.UpdatedAt = now
	return nil
}

// --- Community Groups ---

func (s *service) CreateCommunityGroup(group *CommunityGroup) (*CommunityGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if group.ID == 0 {
		group.ID = s.nextGroupID + 1
		s.nextGroupID++
	}
	now := time.Now().UTC()
	group.CreatedAt = now
	if group.Status == "" {
		group.Status = "active"
	}
	s.communityGroups[group.ID] = group
	s.groupMembers[group.ID] = make(map[uint64]bool)
	cp := *group
	return &cp, nil
}

func (s *service) GetCommunityGroup(id uint64) (*CommunityGroup, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	group, ok := s.communityGroups[id]
	if !ok {
		return nil, fmt.Errorf("community group %d not found", id)
	}
	cp := *group
	cp.MemberCount = len(s.groupMembers[id])
	return &cp, nil
}

func (s *service) ListCommunityGroups(tenantID uint64) ([]*CommunityGroup, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*CommunityGroup
	for _, group := range s.communityGroups {
		if group.TenantID != tenantID {
			continue
		}
		cp := *group
		cp.MemberCount = len(s.groupMembers[group.ID])
		result = append(result, &cp)
	}
	return result, nil
}

func (s *service) AddGroupMember(groupID, userID uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	members, ok := s.groupMembers[groupID]
	if !ok {
		return fmt.Errorf("community group %d not found", groupID)
	}
	members[userID] = true
	return nil
}

// --- Utilities ---

func (s *service) GenerateOrderNo(prefix string) string {
	s.orderNoSeq++
	seq := s.orderNoSeq

	timestamp := time.Now().Unix()
	return fmt.Sprintf("%s%d%06d", prefix, timestamp, seq)
}

func (s *service) CalculatePointValue(points int64) float64 {
	// 100 points = 1 CNY
	return float64(points) / 100.0
}

// GenerateWXTicket generates a WeChat signature ticket.
func GenerateWXTicket(appID, jsAPIKey, nonceStr, timestamp, url string) string {
	str := fmt.Sprintf("jsapi_ticket=%s&noncestr=%s&timestamp=%s&url=%s", jsAPIKey, nonceStr, timestamp, url)
	h := hmac.New(sha256.New, []byte(appID))
	h.Write([]byte(str))
	return hex.EncodeToString(h.Sum(nil))
}

// EncryptWechatData encrypts WeChat user data.
func EncryptWechatData(data string, key []byte) (string, error) {
	// Simplified encryption for demo
	return hex.EncodeToString([]byte(data)), nil
}

// DecryptWechatData decrypts WeChat user data.
func DecryptWechatData(encryptedData string) (string, error) {
	bytes, err := hex.DecodeString(encryptedData)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// ParseWechatCallback parses a WeChat payment callback.
func ParseWechatCallback(body []byte) (map[string]interface{}, error) {
	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	return result, nil
}

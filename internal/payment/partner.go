package payment

import (
	"context"
	"errors"
	"strings"
	"time"

	"zoo-go/internal/domain"
	"zoo-go/internal/store"
)

// ErrPartnerNotOnboarded indicates WeChat Pay Partner (服务商) credentials are reserved
// and not yet bound to a live partner merchant account.
var ErrPartnerNotOnboarded = errors.New("wechat pay partner settlement channel is not yet onboarded")

type PartnerConfig struct {
	SPAppID  string
	SPMchID  string
	SubMchID string
}

type SplitRequest struct {
	SettlementID       string
	OrderID            string
	OutOrderNo         string // Deterministic idempotency key: zooS_<orderID>
	TransactionID      string // WeChat transaction_id from payment notice
	SitterOpenID       string
	SitterPayoutFen    int64
	PlatformRevenueFen int64
	Description        string
}

type SplitResult struct {
	Channel        string
	ChannelOrderID string
	State          string // PROCESSING or FINISHED
	FinishedAt     time.Time
}

// PartnerSettlementGateway decouples the strong-consistency settlement state machine
// from the underlying WeChat Pay Partner (服务商分账 / 电商收付通) HTTP gateway.
type PartnerSettlementGateway interface {
	ChannelName() string
	ExecuteSplit(ctx context.Context, req SplitRequest) (SplitResult, error)
	QuerySplit(ctx context.Context, outOrderNo, transactionID string) (SplitResult, error)
}

// WeChatPartnerPlaceholderGateway reserves the exact WeChat Pay Partner v3 profit-sharing
// contract (/v3/profitsharing/orders & /v3/profitsharing/orders/unfreeze) while the merchant
// entity finishes partner onboarding.
type WeChatPartnerPlaceholderGateway struct {
	Config PartnerConfig
}

func (g *WeChatPartnerPlaceholderGateway) ChannelName() string {
	return "WECHAT_PARTNER_PENDING"
}

func (g *WeChatPartnerPlaceholderGateway) ExecuteSplit(_ context.Context, _ SplitRequest) (SplitResult, error) {
	return SplitResult{}, ErrPartnerNotOnboarded
}

func (g *WeChatPartnerPlaceholderGateway) QuerySplit(_ context.Context, _, _ string) (SplitResult, error) {
	return SplitResult{}, ErrPartnerNotOnboarded
}

// SettlementService coordinates optimistic-locked settlement claiming, external partner split
// execution, and crash-safe finalization.
type SettlementService struct {
	store   *store.Store
	gateway PartnerSettlementGateway
	now     func() time.Time
}

func NewSettlementService(st *store.Store, gateway PartnerSettlementGateway) *SettlementService {
	if gateway == nil {
		gateway = &WeChatPartnerPlaceholderGateway{}
	}
	return &SettlementService{store: st, gateway: gateway, now: time.Now}
}

// ExecuteAutoSplit claims an ELIGIBLE settlement with CAS optimistic locking and invokes
// the configured PartnerSettlementGateway. If the partner channel is not onboarded yet,
// it safely rolls the state back to FAILED with a clear diagnostic message without losing money.
func (s *SettlementService) ExecuteAutoSplit(ctx context.Context, settlementID, transactionID, sitterOpenID string) (domain.SettlementRecord, error) {
	claimed, err := s.store.ClaimSettlement(settlementID, s.gateway.ChannelName(), s.now())
	if err != nil {
		return domain.SettlementRecord{}, err
	}
	if claimed.Status == domain.SettlementSettled {
		return claimed, nil
	}
	result, err := s.gateway.ExecuteSplit(ctx, SplitRequest{
		SettlementID:       claimed.ID,
		OrderID:            claimed.OrderID,
		OutOrderNo:         claimed.OutOrderNo,
		TransactionID:      transactionID,
		SitterOpenID:       sitterOpenID,
		SitterPayoutFen:    claimed.SitterPayoutFen,
		PlatformRevenueFen: claimed.PlatformRevenueFen,
		Description:        "上门照护服务结算分账",
	})
	if err != nil {
		_ = s.store.FailSettlement(claimed.ID, err.Error(), s.now())
		return domain.SettlementRecord{}, err
	}
	if strings.EqualFold(result.State, "FINISHED") {
		return s.store.CompleteSettlement(claimed.ID, result.Channel, result.ChannelOrderID, s.now())
	}
	return claimed, nil
}

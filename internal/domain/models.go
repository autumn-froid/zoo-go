package domain

import "time"

const (
	TaskBidding        = "BIDDING"
	TaskPendingPayment = "PENDING_PAYMENT"
	TaskBooked         = "BOOKED"
	TaskInService      = "IN_SERVICE"
	TaskPendingConfirm = "PENDING_CONFIRM"
	TaskCompleted      = "COMPLETED"
	TaskSettled        = "SETTLED"
	TaskDisputed       = "DISPUTED"
	TaskRefunding      = "REFUNDING"
	TaskExpired        = "EXPIRED"
	TaskCancelled      = "CANCELLED"

	BidActive      = "ACTIVE"
	BidWon         = "WON"
	BidLost        = "LOST"
	BidInvalidated = "INVALIDATED"
	BidWithdrawn   = "WITHDRAWN"
	BidExpired     = "EXPIRED"

	OrderUnpaid         = "UNPAID"
	OrderPaid           = "PAID"
	OrderInService      = "IN_SERVICE"
	OrderPendingConfirm = "PENDING_CONFIRM"
	OrderCompleted      = "COMPLETED"
	OrderSettled        = "SETTLED"
	OrderDisputed       = "DISPUTED"
	OrderRefunding      = "REFUNDING"
	OrderCancelled      = "CANCELLED"
	OrderRefunded       = "REFUNDED"

	SettlementNotReady   = "NOT_READY"
	SettlementEligible   = "ELIGIBLE"
	SettlementOnHold     = "ON_HOLD"
	SettlementProcessing = "PROCESSING"
	SettlementSettled    = "SETTLED"
	SettlementFailed     = "FAILED"
	SettlementCancelled  = "CANCELLED"

	WithdrawalPending  = "PENDING"
	WithdrawalPaid     = "PAID"
	WithdrawalRejected = "REJECTED"

	DisputeOpen            = "OPEN"
	DisputeUnderReview     = "UNDER_REVIEW"
	DisputeResolvedRefund  = "RESOLVED_REFUND"
	DisputeResolvedRelease = "RESOLVED_RELEASE"
	DisputeClosed          = "CLOSED"

	ServiceCategoryFeeding = "FEEDING"
	ServiceCategoryWalking = "WALKING"

	BadgeIdentityVerified = "IDENTITY_VERIFIED"
	BadgeCollegeVerified  = "COLLEGE_VERIFIED"
	BadgeEarlyBird        = "EARLY_BIRD"
	BadgeGoldSitter       = "GOLD_SITTER"

	PaymentPreparing = "PREPARING"
	PaymentPrepared  = "PREPARED"
	PaymentPaid      = "PAID"
	PaymentPaidLate  = "PAID_LATE"
	PaymentFailed    = "FAILED"
	PaymentClosed    = "CLOSED"
	RefundRequested  = "REQUESTED"
	RefundProcessing = "PROCESSING"
	RefundSucceeded  = "SUCCESS"
	RefundFailed     = "FAILED"
	RefundRejected   = "REJECTED"

	StudentUnverified = "UNVERIFIED"
	StudentPending    = "PENDING"
	StudentVerified   = "VERIFIED"
	StudentRejected   = "REJECTED"
	StudentExpired    = "EXPIRED"

	IdentityUnverified = "UNVERIFIED"
	IdentityPending    = "PENDING"
	IdentityVerified   = "VERIFIED"
	IdentityRejected   = "REJECTED"

	PostPending          = "PENDING"
	PostApproved         = "APPROVED"
	PostRejected         = "REJECTED"
	PostMachineReviewing = "MACHINE_REVIEWING"

	MoodDaily       = "DAILY"
	MoodBirthday    = "BIRTHDAY"
	MoodAnniversary = "ANNIVERSARY"
	MoodHappy       = "HAPPY"
	MoodSad         = "SAD"
	MoodSick        = "SICK"
	MoodLow         = "LOW"

	VisibilityPublic  = "PUBLIC"
	VisibilityPrivate = "PRIVATE"

	AccountActive   = "ACTIVE"
	AccountDisabled = "DISABLED"

	ModeBid    = "bid"
	ModeFixed  = "fixed"
	ModeDirect = "direct"
)

type Profile struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Avatar          string  `json:"avatar"`
	PhoneMask       string  `json:"phoneMask"`
	Verified        bool    `json:"verified"`
	IdentityStatus  string  `json:"identityStatus"`
	IdentityMasked  string  `json:"identityMasked,omitempty"`
	CompletedOrders int     `json:"completedOrders"`
	StudentVerified bool    `json:"studentVerified"`
	StudentStatus   string  `json:"studentStatus"`
	School          string  `json:"school"`
	Rating          float64  `json:"rating"`
	DoneCount       int      `json:"doneCount"`
	ServiceRadiusKM float64  `json:"serviceRadiusKm"`
	Intro           string   `json:"intro,omitempty"`
	EarlyBird       bool     `json:"earlyBird"`
	EarlyBirdQuota  int      `json:"earlyBirdQuota,omitempty"`
	EarlyBirdUsed   int      `json:"earlyBirdUsed,omitempty"`
	Badges          []string `json:"badges,omitempty"`
}

type IdentityVerification struct {
	ID             string     `json:"id"`
	UserID         string     `json:"userId"`
	UserName       string     `json:"userName"`
	RealName       string     `json:"realName"`
	IDNumber       string     `json:"idNumber,omitempty"`
	IDNumberMasked string     `json:"idNumberMasked"`
	Provider       string     `json:"provider"`
	BizToken       string     `json:"bizToken,omitempty"`
	FaceVerifyURL  string     `json:"faceVerifyUrl,omitempty"`
	Status         string     `json:"status"`
	ReviewNote     string     `json:"reviewNote,omitempty"`
	SubmittedAt    time.Time  `json:"submittedAt"`
	ReviewedAt     *time.Time `json:"reviewedAt,omitempty"`
	VerifiedAt     *time.Time `json:"verifiedAt,omitempty"`
}

type AgreementAcceptance struct {
	ID            string    `json:"id"`
	UserID        string    `json:"userId"`
	Role          string    `json:"role"`
	ContentHash   string    `json:"contentHash"`
	RequiredItems []string  `json:"requiredItems"`
	AcceptedAt    time.Time `json:"acceptedAt"`
	ClientIP      string    `json:"clientIp,omitempty"`
	UserAgent     string    `json:"userAgent,omitempty"`
}

type OrderAgreementSnapshot struct {
	Version     string               `json:"version"`
	Title       string               `json:"title"`
	Content     string               `json:"content"`
	ContentHash string               `json:"contentHash"`
	Owner       *AgreementAcceptance `json:"owner,omitempty"`
	Sitter      *AgreementAcceptance `json:"sitter,omitempty"`
}

type Pet struct {
	ID      string   `json:"id"`
	OwnerID string   `json:"ownerId"`
	Name    string   `json:"name"`
	Species string   `json:"species"`
	Breed   string   `json:"breed"`
	Age     string   `json:"age"`
	Image   string   `json:"image"`
	Note    string   `json:"note"`
	Flags   []string `json:"flags"`
}

type Student struct {
	ID                    string     `json:"id"`
	Name                  string     `json:"name"`
	Avatar                string     `json:"avatar"`
	Rating                float64    `json:"rating"`
	DoneCount             int        `json:"doneCount"`
	DistanceKM            float64    `json:"distanceKm"`
	Intro                 string     `json:"intro"`
	Verified              bool       `json:"verified"`
	Verification          string     `json:"verification"`
	VerificationStatus    string     `json:"verificationStatus"`
	VerificationNote      string     `json:"verificationNote,omitempty"`
	VerificationExpiresAt *time.Time `json:"verificationExpiresAt,omitempty"`
	School                string     `json:"school"`
	ServiceRadius         float64    `json:"serviceRadiusKm"`
	LocationEnabled       bool       `json:"locationEnabled"`
	EarlyBird             bool       `json:"earlyBird"`
	EarlyBirdRemaining    int        `json:"earlyBirdRemaining,omitempty"`
	AcceptedCategories    []string   `json:"acceptedCategories,omitempty"`
	MaxDogWeightKG        float64    `json:"maxDogWeightKg,omitempty"`
	Badges                []string   `json:"badges,omitempty"`
}

type StudentVerificationApplication struct {
	ID             string     `json:"id"`
	UserID         string     `json:"userId"`
	UserName       string     `json:"userName"`
	RealName       string     `json:"realName"`
	School         string     `json:"school"`
	StudentNo      string     `json:"studentNo"`
	Major          string     `json:"major"`
	EnrollmentYear int        `json:"enrollmentYear"`
	ChsiCode       string     `json:"chsiCode"`
	Status         string     `json:"status"`
	ReviewNote     string     `json:"reviewNote,omitempty"`
	SubmittedAt    time.Time  `json:"submittedAt"`
	ReviewedAt     *time.Time `json:"reviewedAt,omitempty"`
	ValidUntil     *time.Time `json:"validUntil,omitempty"`
}

type AdminOverview struct {
	Users                int   `json:"users"`
	DisabledUsers        int   `json:"disabledUsers"`
	VerifiedStudents     int   `json:"verifiedStudents"`
	PendingIdentities    int   `json:"pendingIdentities"`
	PendingVerifications int   `json:"pendingVerifications"`
	PendingRefunds       int   `json:"pendingRefunds"`
	PendingCommunity     int   `json:"pendingCommunity"`
	OpenDisputes         int   `json:"openDisputes"`
	EligibleSettlements  int   `json:"eligibleSettlements"`
	FrozenSettlementFen  int64 `json:"frozenSettlementFen"`
	ActiveOrders         int   `json:"activeOrders"`
	CompletedOrders      int   `json:"completedOrders"`
	TodayOrders          int   `json:"todayOrders"`
	GrossPaidFen         int64 `json:"grossPaidFen"`
	PlatformRevenueFen   int64 `json:"platformRevenueFen"`
}

type AdminUser struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Avatar          string    `json:"avatar"`
	PhoneMask       string    `json:"phoneMask"`
	OwnerVerified   bool      `json:"ownerVerified"`
	StudentVerified bool      `json:"studentVerified"`
	StudentStatus   string    `json:"studentStatus"`
	School          string    `json:"school"`
	AccountStatus   string    `json:"accountStatus"`
	DisabledReason  string    `json:"disabledReason,omitempty"`
	Rating          float64   `json:"rating"`
	DoneCount       int       `json:"doneCount"`
	ActiveOrders    int       `json:"activeOrders"`
	CreatedAt       time.Time `json:"createdAt"`
}

type AdminOrder struct {
	ID            string    `json:"id"`
	TaskID        string    `json:"taskId"`
	Status        string    `json:"status"`
	TaskStatus    string    `json:"taskStatus"`
	OwnerID       string    `json:"ownerId"`
	OwnerName     string    `json:"ownerName"`
	StudentID     string    `json:"studentId"`
	StudentName   string    `json:"studentName"`
	PetName       string    `json:"petName"`
	ServiceDate   string    `json:"serviceDate"`
	TimeWindow    string    `json:"timeWindow"`
	Community     string    `json:"community"`
	AmountFen     int64     `json:"amountFen"`
	FeeFen        int64     `json:"feeFen"`
	StudentFen    int64     `json:"studentFen"`
	PaymentStatus string    `json:"paymentStatus,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

type AdminAuditLog struct {
	ID           string    `json:"id"`
	Actor        string    `json:"actor"`
	Action       string    `json:"action"`
	ResourceType string    `json:"resourceType"`
	ResourceID   string    `json:"resourceId"`
	Detail       string    `json:"detail"`
	CreatedAt    time.Time `json:"createdAt"`
}

type PetSnapshot struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Species string   `json:"species"`
	Breed   string   `json:"breed"`
	Age     string   `json:"age"`
	Image   string   `json:"image"`
	Note    string   `json:"note"`
	Flags   []string `json:"flags"`
}

type Task struct {
	ID              string      `json:"id"`
	OwnerID         string      `json:"ownerId"`
	PetID           string        `json:"petId"`
	PetIDs          []string      `json:"petIds,omitempty"`
	Pet             PetSnapshot   `json:"pet"`
	Pets            []PetSnapshot `json:"pets,omitempty"`
	ServiceCategory string        `json:"serviceCategory"`
	Mode            string        `json:"mode"`
	Status          string        `json:"status"`
	BudgetFen       int64         `json:"budgetFen"`
	PriceFen        int64         `json:"priceFen"`
	ServiceDate     string        `json:"serviceDate"`
	ServiceDateText string        `json:"serviceDateText"`
	VisitDays       int           `json:"visitDays"`
	TimeWindow      string        `json:"timeWindow"`
	StartAt         time.Time     `json:"startAt"`
	Services        []string      `json:"services"`
	WalkDurationMin int           `json:"walkDurationMinutes,omitempty"`
	DogWeightKG     float64       `json:"dogWeightKg,omitempty"`
	TargetSitterID  string        `json:"targetSitterId,omitempty"`
	Community       string      `json:"community"`
	LocationName    string      `json:"locationName"`
	Latitude        float64     `json:"-"`
	Longitude       float64     `json:"-"`
	AddressMasked   string      `json:"addressMasked"`
	AddressDetail   string      `json:"addressDetail"`
	Note            string      `json:"note"`
	Checklist       []string    `json:"checklist"`
	BidDeadlineAt   time.Time   `json:"bidDeadlineAt"`
	PayDeadlineAt   *time.Time  `json:"payDeadlineAt,omitempty"`
	WinnerBidID     string      `json:"winnerBidId,omitempty"`
	OrderID         string      `json:"orderId,omitempty"`
	Photos          []string    `json:"photos"`
	Rated           bool        `json:"rated"`
	Version         int         `json:"version"`
	CreatedAt       time.Time   `json:"createdAt"`
}

type Bid struct {
	ID        string    `json:"id"`
	TaskID    string    `json:"taskId"`
	StudentID string    `json:"studentId"`
	PriceFen  int64     `json:"priceFen"`
	Message   string    `json:"message"`
	Revision  int       `json:"revision"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Order struct {
	ID              string     `json:"id"`
	TaskID          string     `json:"taskId"`
	BidID           string     `json:"bidId"`
	OwnerID         string     `json:"ownerId"`
	StudentID       string     `json:"studentId"`
	ServiceCategory string     `json:"serviceCategory"`
	BaseAmountFen   int64      `json:"baseAmountFen"`
	OwnerFeeFen     int64      `json:"ownerFeeFen"`
	SitterFeeFen    int64      `json:"sitterFeeFen"`
	AmountFen       int64      `json:"amountFen"`
	FeeFen          int64      `json:"feeFen"`
	StudentFen      int64      `json:"studentFen"`
	FeeRuleSnapshot string     `json:"feeRuleSnapshot,omitempty"`
	Status          string     `json:"status"`
	PaymentKey      string     `json:"paymentKey,omitempty"`
	PaymentStatus   string     `json:"paymentStatus,omitempty"`
	OutTradeNo      string     `json:"outTradeNo,omitempty"`
	Version         int        `json:"version"`
	CreatedAt       time.Time  `json:"createdAt"`
	PaidAt          *time.Time `json:"paidAt,omitempty"`
	CheckInAt       *time.Time `json:"checkInAt,omitempty"`
	CompletedAt     *time.Time `json:"completedAt,omitempty"`
	ConfirmedAt     *time.Time `json:"confirmedAt,omitempty"`
	RatingStars     int        `json:"ratingStars,omitempty"`
}

type BidView struct {
	ID        string    `json:"id"`
	TaskID    string    `json:"taskId"`
	Student   Student   `json:"student"`
	PriceFen  int64     `json:"priceFen"`
	Message   string    `json:"message"`
	Revision  int       `json:"revision"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type TaskView struct {
	ID              string            `json:"id"`
	OwnerID         string            `json:"ownerId"`
	Pet             PetSnapshot       `json:"pet"`
	Pets            []PetSnapshot     `json:"pets,omitempty"`
	ServiceCategory string            `json:"serviceCategory"`
	Mode            string            `json:"mode"`
	Status          string            `json:"status"`
	BudgetFen       int64             `json:"budgetFen"`
	PriceFen        int64             `json:"priceFen"`
	ServiceDate     string            `json:"serviceDate"`
	ServiceDateText string            `json:"serviceDateText"`
	VisitDays       int               `json:"visitDays"`
	TimeWindow      string            `json:"timeWindow"`
	StartAt         time.Time         `json:"startAt"`
	Services        []string          `json:"services"`
	WalkDurationMin int               `json:"walkDurationMinutes,omitempty"`
	DogWeightKG     float64           `json:"dogWeightKg,omitempty"`
	TargetSitterID  string            `json:"targetSitterId,omitempty"`
	Community       string            `json:"community"`
	LocationName    string            `json:"locationName,omitempty"`
	DistanceKM      float64           `json:"distanceKm"`
	AddressMasked   string            `json:"addressMasked"`
	AddressDetail   string            `json:"addressDetail,omitempty"`
	Note            string            `json:"note"`
	Checklist       []string          `json:"checklist"`
	BidDeadlineAt   time.Time         `json:"bidDeadlineAt"`
	PayDeadlineAt   *time.Time        `json:"payDeadlineAt,omitempty"`
	RemainingSec    int64             `json:"remainingSec"`
	PayRemainingSec int64             `json:"payRemainingSec"`
	WinnerBidID     string            `json:"winnerBidId,omitempty"`
	OrderID         string            `json:"orderId,omitempty"`
	Photos          []string          `json:"photos"`
	Fulfillment     *FulfillmentProof `json:"fulfillment,omitempty"`
	Rated           bool              `json:"rated"`
	BidCount        int               `json:"bidCount"`
	Bids            []BidView         `json:"bids,omitempty"`
	MyBid           *BidView          `json:"myBid,omitempty"`
	Winner          *Student          `json:"winner,omitempty"`
	Order           *Order            `json:"order,omitempty"`
	Refund          *Refund           `json:"refund,omitempty"`
	Settlement      *SettlementRecord `json:"settlement,omitempty"`
	Dispute         *Dispute          `json:"dispute,omitempty"`
	Pricing         *PricingBreakdown `json:"pricing,omitempty"`
	Visits          []TaskVisit       `json:"visits,omitempty"`
	Version         int               `json:"version"`
	CreatedAt       time.Time         `json:"createdAt"`
}

type PaymentAttempt struct {
	ID            string    `json:"id"`
	OrderID       string    `json:"orderId"`
	OutTradeNo    string    `json:"outTradeNo"`
	Description   string    `json:"description"`
	PayerOpenID   string    `json:"-"`
	AmountFen     int64     `json:"amountFen"`
	ProfitSharing bool      `json:"profitSharing"`
	ExpireAt      time.Time `json:"expireAt"`
}

type PaymentRef struct {
	ID         string `json:"id"`
	OrderID    string `json:"orderId"`
	OutTradeNo string `json:"outTradeNo"`
	Status     string `json:"status"`
}

type PaymentParams struct {
	TimeStamp string `json:"timeStamp"`
	NonceStr  string `json:"nonceStr"`
	Package   string `json:"package"`
	SignType  string `json:"signType"`
	PaySign   string `json:"paySign"`
}

type PaymentChallenge struct {
	PaymentID  string        `json:"paymentId"`
	OrderID    string        `json:"orderId"`
	OutTradeNo string        `json:"outTradeNo"`
	Params     PaymentParams `json:"params"`
}

type PaymentSmokeOrder struct {
	ID                  string     `json:"id"`
	UserID              string     `json:"userId"`
	OutTradeNo          string     `json:"outTradeNo"`
	AmountFen           int64      `json:"amountFen"`
	Status              string     `json:"status"`
	PrepayID            string     `json:"prepayId,omitempty"`
	WeChatTransactionID string     `json:"wechatTransactionId,omitempty"`
	NotifyVerified      bool       `json:"notifyVerified"`
	CreatedAt           time.Time  `json:"createdAt"`
	PaidAt              *time.Time `json:"paidAt,omitempty"`
	NotifiedAt          *time.Time `json:"notifiedAt,omitempty"`
}

type PaymentSmokeChallenge struct {
	Smoke  PaymentSmokeOrder `json:"smoke"`
	Params PaymentParams     `json:"params"`
}

type PaymentNotice struct {
	OutTradeNo    string
	TransactionID string
	TradeState    string
	AppID         string
	MchID         string
	AmountFen     int64
	SuccessAt     time.Time
}

type Refund struct {
	ID             string     `json:"id"`
	OrderID        string     `json:"orderId"`
	PaymentID      string     `json:"paymentId"`
	OutRefundNo    string     `json:"outRefundNo"`
	WeChatRefundID string     `json:"wechatRefundId,omitempty"`
	AmountFen      int64      `json:"amountFen"`
	TotalFen       int64      `json:"totalFen"`
	Reason         string     `json:"reason"`
	Status         string     `json:"status"`
	CreatedAt      time.Time  `json:"createdAt"`
	SucceededAt    *time.Time `json:"succeededAt,omitempty"`
}

type RefundNotice struct {
	OutRefundNo    string
	WeChatRefundID string
	Status         string
	AmountFen      int64
	SuccessAt      time.Time
}

type OwnerHome struct {
	Profile     Profile             `json:"profile"`
	Area        Area                `json:"area"`
	Tasks       []TaskView          `json:"tasks"`
	Pets        []Pet               `json:"pets"`
	Address     *OwnerAddress       `json:"address,omitempty"`
	DailyTip    *DailyPetTip        `json:"dailyTip,omitempty"`
	DailyTips   []DailyPetTip       `json:"dailyTips,omitempty"`
	ActiveTrack *ActiveServiceTrack `json:"activeTrack,omitempty"`
	Steps       []Step              `json:"steps"`
	Guarantees  []Guarantee         `json:"guarantees"`
	Community   CommunitySummary    `json:"community"`
}

type DailyPetTip struct {
	Date         string   `json:"date"`
	PetID        string   `json:"petId,omitempty"`
	PetName      string   `json:"petName,omitempty"`
	Species      string   `json:"species"`
	Weather      string   `json:"weather"`
	TemperatureC int      `json:"temperatureC"`
	HumidityPct  int      `json:"humidityPct"`
	Title        string   `json:"title"`
	Tip          string   `json:"tip"`
	Tags         []string `json:"tags"`
}

type ActiveServiceTrack struct {
	OrderID          string     `json:"orderId"`
	TaskID           string     `json:"taskId"`
	Status           string     `json:"status"`
	StatusText       string     `json:"statusText"`
	PetName          string     `json:"petName"`
	PetImage         string     `json:"petImage,omitempty"`
	CategoryLabel    string     `json:"categoryLabel"`
	SitterID         string     `json:"sitterId"`
	SitterName       string     `json:"sitterName"`
	SitterAvatar     string     `json:"sitterAvatar"`
	HomeLatitude     float64    `json:"homeLatitude"`
	HomeLongitude    float64    `json:"homeLongitude"`
	SitterLatitude   float64    `json:"sitterLatitude"`
	SitterLongitude  float64    `json:"sitterLongitude"`
	DistanceKM       float64    `json:"distanceKm"`
	ProgressPercent  int        `json:"progressPercent"`
	ProgressStepText string     `json:"progressStepText"`
	CheckedInAt      *time.Time `json:"checkedInAt,omitempty"`
}

type SitterReviewSnippet struct {
	ReviewerName string `json:"reviewerName"`
	Stars        int    `json:"stars"`
	Comment      string `json:"comment"`
	DateText     string `json:"dateText"`
}

type MatchedSitter struct {
	ID                 string                `json:"id"`
	Name               string                `json:"name"`
	Avatar             string                `json:"avatar"`
	Rating             float64               `json:"rating"`
	DoneCount          int                   `json:"doneCount"`
	DistanceKM         float64               `json:"distanceKm"`
	DistanceTier       string                `json:"distanceTier"`
	Intro              string                `json:"intro"`
	School             string                `json:"school,omitempty"`
	Badges             []string              `json:"badges,omitempty"`
	AcceptedCategories []string              `json:"acceptedCategories,omitempty"`
	Reviews            []SitterReviewSnippet `json:"reviews"`
	Recommended        bool                  `json:"recommended"`
	RecommendReason    string                `json:"recommendReason,omitempty"`
}

type SitterMatchResult struct {
	SearchRadiusKM int             `json:"searchRadiusKm"`
	ExpandedTo10KM bool            `json:"expandedTo10Km"`
	MatchSummary   string          `json:"matchSummary"`
	OriginName     string          `json:"originName,omitempty"`
	Sitters        []MatchedSitter `json:"sitters"`
}

type SaveOwnerAddressRequest struct {
	Community    string  `json:"community"`
	Detail       string  `json:"detail"`
	LocationName string  `json:"locationName"`
	Latitude     float64 `json:"latitude"`
	Longitude    float64 `json:"longitude"`
}

type OwnerAddress struct {
	Community    string  `json:"community"`
	Detail       string  `json:"detail"`
	LocationName string  `json:"locationName,omitempty"`
	Latitude     float64 `json:"latitude,omitempty"`
	Longitude    float64 `json:"longitude,omitempty"`
}

type CommunitySummary struct {
	Total  int             `json:"total"`
	Latest []CommunityPost `json:"latest"`
}

type CommunityAuthor struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Avatar          string `json:"avatar"`
	OwnerVerified   bool   `json:"ownerVerified"`
	StudentVerified bool   `json:"studentVerified"`
}

type CommunityPost struct {
	ID               string          `json:"id"`
	Author           CommunityAuthor `json:"author"`
	Mood             string          `json:"mood"`
	PetID            string          `json:"petId,omitempty"`
	PetName          string          `json:"petName,omitempty"`
	PetBreed         string          `json:"petBreed,omitempty"`
	MilestoneText    string          `json:"milestoneText,omitempty"`
	Visibility       string          `json:"visibility"`
	HugCount         int             `json:"hugCount"`
	HuggedByMe       bool            `json:"huggedByMe"`
	Content          string          `json:"content"`
	Images           []string        `json:"images"`
	ModerationStatus string          `json:"moderationStatus"`
	ModerationReason string          `json:"moderationReason,omitempty"`
	RiskLevel        string          `json:"riskLevel,omitempty"`
	ReviewNote       string          `json:"reviewNote,omitempty"`
	ReviewedAt       *time.Time      `json:"reviewedAt,omitempty"`
	CreatedAt        time.Time       `json:"createdAt"`
	Mine             bool            `json:"mine"`
}

type CommunityFeed struct {
	Items      []CommunityPost `json:"items"`
	NextCursor string          `json:"nextCursor,omitempty"`
	HasMore    bool            `json:"hasMore"`
}

type AdminCommunityPost struct {
	ID               string     `json:"id"`
	AuthorID         string     `json:"authorId"`
	AuthorName       string     `json:"authorName"`
	AuthorAvatar     string     `json:"authorAvatar"`
	Content          string     `json:"content"`
	Images           []string   `json:"images"`
	ModerationStatus string     `json:"moderationStatus"`
	RiskLevel        string     `json:"riskLevel"`
	ModerationReason string     `json:"moderationReason,omitempty"`
	ReviewNote       string     `json:"reviewNote,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	ReviewedAt       *time.Time `json:"reviewedAt,omitempty"`
}

type Area struct {
	Name     string `json:"name"`
	District string `json:"district"`
	Enabled  bool   `json:"enabled"`
}

type Step struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
}

type Guarantee struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
}

type Meta struct {
	ServiceTypes         []string         `json:"serviceTypes"`
	TimeWindows          []string         `json:"timeWindows"`
	Communities          []string         `json:"communities"`
	Days                 []DateOption     `json:"days"`
	Deadlines            []DeadlineOption `json:"deadlines"`
	FeeRateBasisPoints   int64            `json:"feeRateBasisPoints"`
	BudgetMinFen         int64            `json:"budgetMinFen"`
	BudgetMaxFen         int64            `json:"budgetMaxFen"`
	PaymentTimeoutMinute int              `json:"paymentTimeoutMinutes"`
}

type DateOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type DeadlineOption struct {
	Label   string `json:"label"`
	Minutes int    `json:"minutes"`
}

type Earnings struct {
	StudentID       string             `json:"studentId"`
	TotalFen        int64              `json:"totalFen"`
	PendingFen      int64              `json:"pendingFen"`
	CoolingFen      int64              `json:"coolingFen"`
	AvailableFen    int64              `json:"availableFen"`
	WithdrawingFen  int64              `json:"withdrawingFen"`
	WithdrawnFen    int64              `json:"withdrawnFen"`
	CompletedOrders int                `json:"completedOrders"`
	Policy          WithdrawalPolicy   `json:"policy"`
	Withdrawals     []WithdrawalRecord `json:"withdrawals"`
	Records         []EarningRecord    `json:"records"`
}

type WithdrawalPolicy struct {
	CoolingHours    int    `json:"coolingHours"`
	MinAmountFen    int64  `json:"minAmountFen"`
	MaxDailyFen     int64  `json:"maxDailyFen"`
	WeeklyFreeLimit int    `json:"weeklyFreeLimit"`
	WeeklyUsed      int    `json:"weeklyUsed"`
	ArrivalText     string `json:"arrivalText"`
	ScheduleText    string `json:"scheduleText"`
}

type WithdrawalRecord struct {
	ID             string     `json:"id"`
	SitterID       string     `json:"sitterId"`
	AmountFen      int64      `json:"amountFen"`
	FeeFen         int64      `json:"feeFen"`
	NetAmountFen   int64      `json:"netAmountFen"`
	Channel        string     `json:"channel"`
	Status         string     `json:"status"`
	SettlementIDs  []string   `json:"settlementIds"`
	ChannelOrderID string     `json:"channelOrderId,omitempty"`
	Note           string     `json:"note,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	ProcessedAt    *time.Time `json:"processedAt,omitempty"`
}

type CreateWithdrawalRequest struct {
	Note string `json:"note,omitempty"`
}

type ProcessWithdrawalRequest struct {
	Action         string `json:"action"` // APPROVE or REJECT
	ChannelOrderID string `json:"channelOrderId,omitempty"`
	Note           string `json:"note,omitempty"`
}

type EarningRecord struct {
	OrderID     string     `json:"orderId"`
	TaskID      string     `json:"taskId"`
	PetName     string     `json:"petName"`
	AmountFen   int64      `json:"amountFen"`
	FeeFen      int64      `json:"feeFen"`
	StudentFen  int64      `json:"studentFen"`
	Status      string     `json:"status"`
	ServiceDate string     `json:"serviceDate"`
	TimeWindow  string     `json:"timeWindow"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

type PublishTaskRequest struct {
	OwnerID           string   `json:"ownerId"`
	PetID             string   `json:"petId"`
	PetIDs            []string `json:"petIds,omitempty"`
	ServiceCategory   string   `json:"serviceCategory,omitempty"`
	Services          []string `json:"services"`
	ServiceDate       string   `json:"serviceDate"`
	ServiceDateText   string   `json:"serviceDateText"`
	VisitDays         int      `json:"visitDays,omitempty"`
	TimeWindow        string   `json:"timeWindow"`
	Mode              string   `json:"mode"`
	BudgetFen         int64    `json:"budgetFen"`
	BidDurationMin    int      `json:"bidDurationMinutes"`
	WalkDurationMin   int      `json:"walkDurationMinutes,omitempty"`
	DogWeightKG       float64  `json:"dogWeightKg,omitempty"`
	TargetSitterID    string   `json:"targetSitterId,omitempty"`
	Community         string   `json:"community"`
	LocationName      string   `json:"locationName"`
	Latitude          float64  `json:"latitude"`
	Longitude         float64  `json:"longitude"`
	AddressDetail     string   `json:"addressDetail"`
	Note              string   `json:"note"`
	SafetyConfirmed   bool     `json:"safetyConfirmed"`
	AgreementAccepted bool     `json:"agreementAccepted"`
	AgreementVersion  string   `json:"agreementVersion"`
	AgreementItems    []string `json:"agreementItems"`
	ClientIP          string   `json:"-"`
	UserAgent         string   `json:"-"`
}

type CreatePetRequest struct {
	Name    string   `json:"name"`
	Species string   `json:"species"`
	Breed   string   `json:"breed"`
	Age     string   `json:"age"`
	Image   string   `json:"image"`
	Note    string   `json:"note"`
	Flags   []string `json:"flags"`
}

type CreatePostRequest struct {
	Content       string   `json:"content"`
	Images        []string `json:"images"`
	Mood          string   `json:"mood,omitempty"`
	PetID         string   `json:"petId,omitempty"`
	PetName       string   `json:"petName,omitempty"`
	PetBreed      string   `json:"petBreed,omitempty"`
	MilestoneText string   `json:"milestoneText,omitempty"`
	Visibility    string   `json:"visibility,omitempty"`
}

type RejectCommunityPostRequest struct {
	Reason string `json:"reason"`
}

type LoginRequest struct {
	Code     string `json:"code"`
	DeviceID string `json:"deviceId"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
}

type UpdateProfileRequest struct {
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
}

type UpdateLocationRequest struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	RadiusKM  float64 `json:"radiusKm"`
}

type StudentLocation struct {
	Latitude        float64   `json:"latitude"`
	Longitude       float64   `json:"longitude"`
	RadiusKM        float64   `json:"radiusKm"`
	UpdatedAt       time.Time `json:"updatedAt"`
	LocationEnabled bool      `json:"locationEnabled"`
}

type SubmitStudentVerificationRequest struct {
	RealName       string `json:"realName"`
	School         string `json:"school"`
	StudentNo      string `json:"studentNo"`
	Major          string `json:"major"`
	EnrollmentYear int    `json:"enrollmentYear"`
	ChsiCode       string `json:"chsiCode"`
}

type SubmitIdentityVerificationRequest struct {
	RealName       string `json:"realName"`
	IDNumber       string `json:"idNumber"`
	ConsentVersion string `json:"consentVersion"`
	Consent        bool   `json:"consent"`
	ClientIP       string `json:"-"`
	UserAgent      string `json:"-"`
}

type RejectIdentityVerificationRequest struct {
	Reason string `json:"reason"`
}

type CompleteFaceIDRequest struct {
	BizToken string `json:"bizToken"`
}

type ApproveStudentVerificationRequest struct {
	ValidUntil string `json:"validUntil"`
}

type RejectStudentVerificationRequest struct {
	Reason string `json:"reason"`
}

type UpdateUserStatusRequest struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

type RejectRefundRequest struct {
	Reason string `json:"reason"`
}

type Session struct {
	Token     string    `json:"token"`
	Profile   Profile   `json:"profile"`
	ExpiresAt time.Time `json:"expiresAt"`
	IsNewUser bool      `json:"isNewUser"`
}

type SubmitBidRequest struct {
	StudentID         string   `json:"studentId"`
	PriceFen          int64    `json:"priceFen"`
	Message           string   `json:"message"`
	AgreementAccepted bool     `json:"agreementAccepted"`
	AgreementVersion  string   `json:"agreementVersion"`
	AgreementItems    []string `json:"agreementItems"`
	ClientIP          string   `json:"-"`
	UserAgent         string   `json:"-"`
}

type AwardRequest struct {
	OwnerID string `json:"ownerId"`
	BidID   string `json:"bidId"`
}

type RefundRequest struct {
	OwnerID string `json:"ownerId"`
	Reason  string `json:"reason"`
}

type CompleteRequest struct {
	StudentID      string   `json:"studentId"`
	Photos         []string `json:"photos"`
	LeavePhoto     string   `json:"leavePhoto,omitempty"`
	LeaveLatitude  float64  `json:"leaveLatitude,omitempty"`
	LeaveLongitude float64  `json:"leaveLongitude,omitempty"`
	ChecklistDone  []string `json:"checklistDone,omitempty"`
}

type UpdateChecklistRequest struct {
	DayIndex      int      `json:"dayIndex,omitempty"`
	ChecklistDone []string `json:"checklistDone"`
}

type FulfillmentProof struct {
	ArrivedAt          *time.Time `json:"arrivedAt,omitempty"`
	ArrivePhoto        string     `json:"arrivePhoto,omitempty"`
	ArriveDistanceM    int        `json:"arriveDistanceM"`
	LeftAt             *time.Time `json:"leftAt,omitempty"`
	LeavePhoto         string     `json:"leavePhoto,omitempty"`
	LeaveDistanceM     int        `json:"leaveDistanceM"`
	DurationSeconds    int        `json:"durationSeconds"`
	MinDurationSeconds int        `json:"minDurationSeconds"`
	ChecklistDone      []string   `json:"checklistDone"`
	ProcessPhotos      []string   `json:"processPhotos"`
	StrictVerified     bool       `json:"strictVerified"`
}

type RateRequest struct {
	OwnerID    string         `json:"ownerId"`
	Role       string         `json:"role,omitempty"`
	Stars      int            `json:"stars"`
	Comment    string         `json:"comment"`
	Dimensions map[string]int `json:"dimensions,omitempty"`
}

type FeeRule struct {
	ID                        string    `json:"id"`
	ServiceCategory           string    `json:"serviceCategory"`
	OwnerFeeBps               int64     `json:"ownerFeeBps"`
	OwnerFeeCapFen            int64     `json:"ownerFeeCapFen"`
	OwnerFeeMinFen            int64     `json:"ownerFeeMinFen"`
	SitterFeeBps              int64     `json:"sitterFeeBps"`
	RepeatTier2MinOrders      int       `json:"repeatTier2MinOrders"`
	RepeatTier2OwnerFeeBps    int64     `json:"repeatTier2OwnerFeeBps"`
	RepeatTier2SitterFeeBps   int64     `json:"repeatTier2SitterFeeBps"`
	RepeatTier3MinOrders      int       `json:"repeatTier3MinOrders"`
	RepeatTier3OwnerFeeBps    int64     `json:"repeatTier3OwnerFeeBps"`
	RepeatTier3OwnerFeeCapFen int64     `json:"repeatTier3OwnerFeeCapFen"`
	RepeatTier3SitterFeeBps   int64     `json:"repeatTier3SitterFeeBps"`
	EarlyBirdQuota            int       `json:"earlyBirdQuota"`
	Active                    bool      `json:"active"`
	UpdatedAt                 time.Time `json:"updatedAt"`
}

type PricingPreviewRequest struct {
	ServiceCategory string `json:"serviceCategory"`
	BaseAmountFen   int64  `json:"baseAmountFen"`
	OwnerID         string `json:"ownerId,omitempty"`
	SitterID        string `json:"sitterId,omitempty"`
}

type PricingBreakdown struct {
	ServiceCategory    string `json:"serviceCategory"`
	BaseAmountFen      int64  `json:"baseAmountFen"`
	OwnerFeeFen        int64  `json:"ownerFeeFen"`
	OwnerPayFen        int64  `json:"ownerPayFen"`
	SitterFeeFen       int64  `json:"sitterFeeFen"`
	SitterPayoutFen    int64  `json:"sitterPayoutFen"`
	PlatformRevenueFen int64  `json:"platformRevenueFen"`
	OwnerFeeBps        int64  `json:"ownerFeeBps"`
	OwnerFeeCapFen     int64  `json:"ownerFeeCapFen"`
	SitterFeeBps       int64  `json:"sitterFeeBps"`
	RepeatOrderCount   int    `json:"repeatOrderCount"`
	EarlyBirdApplied   bool   `json:"earlyBirdApplied"`
	TierLabel          string `json:"tierLabel"`
	RuleID             string `json:"ruleId"`
}

type TaskVisit struct {
	ID            string     `json:"id"`
	TaskID        string     `json:"taskId"`
	OrderID       string     `json:"orderId,omitempty"`
	DayIndex      int        `json:"dayIndex"`
	VisitDate     string     `json:"visitDate"`
	TimeWindow    string     `json:"timeWindow"`
	Status        string     `json:"status"`
	CheckInAt     *time.Time `json:"checkInAt,omitempty"`
	CheckInLat    float64    `json:"checkInLat,omitempty"`
	CheckInLng    float64    `json:"checkInLng,omitempty"`
	CompletedAt   *time.Time `json:"completedAt,omitempty"`
	Photos        []string   `json:"photos,omitempty"`
	ChecklistDone []string   `json:"checklistDone,omitempty"`
	Notes         string     `json:"notes,omitempty"`
}

type SettlementRecord struct {
	ID                 string     `json:"id"`
	OrderID            string     `json:"orderId"`
	TaskID             string     `json:"taskId"`
	SitterID           string     `json:"sitterId"`
	OwnerPayFen        int64      `json:"ownerPayFen"`
	BaseAmountFen      int64      `json:"baseAmountFen"`
	OwnerFeeFen        int64      `json:"ownerFeeFen"`
	SitterFeeFen       int64      `json:"sitterFeeFen"`
	SitterPayoutFen    int64      `json:"sitterPayoutFen"`
	PlatformRevenueFen int64      `json:"platformRevenueFen"`
	Status             string     `json:"status"`
	Channel            string     `json:"channel"`
	OutOrderNo         string     `json:"outOrderNo"`
	ChannelOrderID     string     `json:"channelOrderId,omitempty"`
	HoldReason         string     `json:"holdReason,omitempty"`
	LastError          string     `json:"lastError,omitempty"`
	Version            int        `json:"version"`
	EligibleAt         *time.Time `json:"eligibleAt,omitempty"`
	SettledAt          *time.Time `json:"settledAt,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
	UpdatedAt          time.Time  `json:"updatedAt"`
}

type Dispute struct {
	ID             string     `json:"id"`
	OrderID        string     `json:"orderId"`
	TaskID         string     `json:"taskId"`
	OpenedBy       string     `json:"openedBy"`
	OpenedRole     string     `json:"openedRole"`
	Category       string     `json:"category"`
	Description    string     `json:"description"`
	EvidencePhotos []string   `json:"evidencePhotos"`
	Status         string     `json:"status"`
	Resolution     string     `json:"resolution,omitempty"`
	ResolvedBy     string     `json:"resolvedBy,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	ResolvedAt     *time.Time `json:"resolvedAt,omitempty"`
}

type OpenDisputeRequest struct {
	Category       string   `json:"category"`
	Description    string   `json:"description"`
	EvidencePhotos []string `json:"evidencePhotos,omitempty"`
}

type ResolveDisputeRequest struct {
	Action     string `json:"action"` // RELEASE or REFUND
	Resolution string `json:"resolution"`
}

type Review struct {
	ID         string         `json:"id"`
	OrderID    string         `json:"orderId"`
	TaskID     string         `json:"taskId"`
	ReviewerID string         `json:"reviewerId"`
	RevieweeID string         `json:"revieweeId"`
	Role       string         `json:"role"`
	Stars      int            `json:"stars"`
	Dimensions map[string]int `json:"dimensions,omitempty"`
	Comment    string         `json:"comment"`
	CreatedAt  time.Time      `json:"createdAt"`
}

type OrderMessage struct {
	ID         string    `json:"id"`
	OrderID    string    `json:"orderId"`
	TaskID     string    `json:"taskId"`
	SenderID   string    `json:"senderId"`
	SenderName string    `json:"senderName"`
	SenderRole string    `json:"senderRole"`
	Content    string    `json:"content"`
	Image      string    `json:"image,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

type SendOrderMessageRequest struct {
	Content string `json:"content"`
	Image   string `json:"image,omitempty"`
}

type UpdateSitterProfileRequest struct {
	Intro              string   `json:"intro"`
	AcceptedCategories []string `json:"acceptedCategories,omitempty"`
	MaxDogWeightKG     float64  `json:"maxDogWeightKg,omitempty"`
}

type UpdateEarlyBirdRequest struct {
	Enabled bool `json:"enabled"`
	Quota   int  `json:"quota,omitempty"`
}

type CheckInRequest struct {
	Latitude    float64 `json:"latitude,omitempty"`
	Longitude   float64 `json:"longitude,omitempty"`
	DayIndex    int     `json:"dayIndex,omitempty"`
	ArrivePhoto string  `json:"arrivePhoto,omitempty"`
}

type SettleManualRequest struct {
	ChannelOrderID string `json:"channelOrderId,omitempty"`
	Note           string `json:"note,omitempty"`
}

package pancake

import "encoding/json"

// -----------------------------------------------------------------------------
// Per-call request options
// -----------------------------------------------------------------------------

// RequestOption customizes a single API call. Pass any number of them as the
// trailing arguments of a write method; passing none is the normal case.
//
// Variadic rather than a trailing *Options pointer (the shape [WebhooksResource.Verify]
// uses) so that adding it to every write method keeps existing call sites compiling.
type RequestOption func(*requestOptions)

// WithIdempotencyKey sends key as X-Idempotency-Key on this call.
//
// Nothing is sent when this option is absent, and the SDK never derives a key —
// so by default a write is not deduplicated and a retry executes it again.
//
// Platform semantics once a key is sent:
//
//   - The first request executes and its 2xx response is cached for 24 hours
//   - A repeat of the same key returns that cached response without re-executing
//   - A repeat while the original is still in flight returns 409
//   - A non-2xx original does not occupy the key; the same key can be retried
//
// The key is the whole cache identity of the request, so uniqueness is the
// caller's to guarantee: at most 256 characters of letters, numbers, hyphens and
// underscores, distinct per logical operation. A malformed key is rejected by the
// gateway with a 400.
func WithIdempotencyKey(key string) RequestOption {
	return func(o *requestOptions) { o.idempotencyKey = key }
}

// requestOptions is the resolved form of the RequestOption list.
type requestOptions struct {
	idempotencyKey string
}

// newRequestOptions applies opts in order and returns the result.
func newRequestOptions(opts []RequestOption) requestOptions {
	var resolved requestOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&resolved)
		}
	}
	return resolved
}

// -----------------------------------------------------------------------------
// Auth
// -----------------------------------------------------------------------------

// IssueSessionTokenParams names the customer for whom a session token should
// be minted. Provide either StoreID or ProductID — when only ProductID is
// given the server derives the store from the product.
type IssueSessionTokenParams struct {
	// BuyerIdentity is encoded into the JWT payload for merchant-side
	// customer identification. Accepts an email or any merchant-provided identifier
	// string. To pre-fill the checkout page's email input use BuyerEmail on
	// Checkout.Authenticated.Create instead.
	BuyerIdentity string  `json:"buyerIdentity"`
	StoreID       *string `json:"storeId,omitempty"`
	ProductID     *string `json:"productId,omitempty"`
}

// SessionToken is the issued JWT plus its absolute expiration timestamp.
type SessionToken struct {
	Token     string   `json:"token"`
	ExpiresAt string   `json:"expiresAt"`
	Warnings  []Notice `json:"warnings,omitempty"`
}

// CreateCustomerPortalLinkParams names the store and customer for a customer
// portal link. Both fields must come from your backend's own authenticated
// session for the signed-in customer, never from browser input: whoever
// controls BuyerIdentity gets that customer's portal.
//
// There is no environment field. The portal environment is the environment of
// the API Key the client signs with (test key → test portal, prod key → prod
// portal).
type CreateCustomerPortalLinkParams struct {
	// StoreID is the Store Short ID (STO_...) whose portal the customer enters.
	StoreID string `json:"storeId"`
	// BuyerIdentity is the customer identity in your system — the same value
	// passed as BuyerIdentity to Checkout.Authenticated.Create, so the portal
	// shows the orders placed under it.
	BuyerIdentity string `json:"buyerIdentity"`
}

// CustomerPortalLink is a ready-to-redirect customer portal URL.
type CustomerPortalLink struct {
	// PortalURL is the portal page URL with the session token appended as a
	// URL fragment ("#token=..."). It is a bearer credential: issue it per
	// request, redirect to it right away, and do not log or cache it.
	PortalURL string `json:"portalUrl"`
	// ExpiresAt is the session token expiration (ISO 8601 UTC). After it,
	// issue a new link.
	ExpiresAt string   `json:"expiresAt"`
	Warnings  []Notice `json:"warnings,omitempty"`
}

// -----------------------------------------------------------------------------
// Store
// -----------------------------------------------------------------------------

// StoreWebhook is a configured webhook endpoint as stored in store_webhooks.
type StoreWebhook struct {
	ID        string             `json:"id"`
	StoreID   string             `json:"storeId"`
	Channel   WebhookChannel     `json:"channel"`
	URL       string             `json:"url"`
	Events    []WebhookEventType `json:"events"`
	TestMode  bool               `json:"testMode"`
	Secret    *string            `json:"secret"`
	CreatedAt string             `json:"createdAt"`
	UpdatedAt string             `json:"updatedAt"`
}

// AddWebhookParams is the input to Webhooks.Add.
type AddWebhookParams struct {
	StoreID  string             `json:"storeId"`
	Channel  WebhookChannel     `json:"channel"`
	URL      string             `json:"url"`
	Events   []WebhookEventType `json:"events"`
	TestMode bool               `json:"testMode"`
	Secret   *string            `json:"secret,omitempty"`
}

// UpdateWebhookParams is the input to Webhooks.Update. Channel and TestMode
// are immutable; remove and re-add the webhook to change them.
type UpdateWebhookParams struct {
	ID     string             `json:"id"`
	URL    *string            `json:"url,omitempty"`
	Events []WebhookEventType `json:"events,omitempty"`
	Secret *Nullable[string]  `json:"secret,omitempty"`
}

// RemoveWebhookParams is the input to Webhooks.Remove.
type RemoveWebhookParams struct {
	ID string `json:"id"`
}

// NotificationSettings holds the merchant's email and dashboard notification
// preferences. All fields are optional on input (omit to keep server-side
// value); the response always carries the full set.
//
// Merchant-writable are all the Notify* toggles plus EmailUpcomingCharge, the
// buyer-facing renewal reminder — switching that one off silences it for every
// billing period in the store, yearly plans included.
//
// Every other Email* toggle is managed by the PANCAKE platform (admin-only via
// DB): the merchant update-store endpoint silently drops them and names them in
// the response's warnings.
type NotificationSettings struct {
	EmailOrderConfirmation        *bool `json:"emailOrderConfirmation,omitempty"`
	EmailSubscriptionConfirmation *bool `json:"emailSubscriptionConfirmation,omitempty"`
	EmailSubscriptionCycled       *bool `json:"emailSubscriptionCycled,omitempty"`
	EmailSubscriptionCanceled     *bool `json:"emailSubscriptionCanceled,omitempty"`
	EmailSubscriptionRevoked      *bool `json:"emailSubscriptionRevoked,omitempty"`
	EmailSubscriptionPastDue      *bool `json:"emailSubscriptionPastDue,omitempty"`
	EmailTrialStarted             *bool `json:"emailTrialStarted,omitempty"`
	EmailTrialEnding              *bool `json:"emailTrialEnding,omitempty"`
	// EmailUpcomingCharge is the renewal reminder sent to the buyer before a
	// subscription is charged. Unlike the other Email* toggles it is
	// merchant-writable.
	EmailUpcomingCharge *bool `json:"emailUpcomingCharge,omitempty"`
	// EmailSubscriptionPlanChanged is the single toggle shared by the three
	// plan-change customer emails (scheduled / failed / applied).
	EmailSubscriptionPlanChanged *bool `json:"emailSubscriptionPlanChanged,omitempty"`
	// EmailRefundSucceeded is the customer email sent when a refund on the
	// buyer's payment completes.
	EmailRefundSucceeded          *bool `json:"emailRefundSucceeded,omitempty"`
	NotifyNewOrders               *bool `json:"notifyNewOrders,omitempty"`
	NotifyNewSubscriptions        *bool `json:"notifyNewSubscriptions,omitempty"`
	NotifySubscriptionCanceled    *bool `json:"notifySubscriptionCanceled,omitempty"`
	NotifySubscriptionEnded       *bool `json:"notifySubscriptionEnded,omitempty"`
	NotifySubscriptionPastDue     *bool `json:"notifySubscriptionPastDue,omitempty"`
	NotifySubscriptionRenewed     *bool `json:"notifySubscriptionRenewed,omitempty"`
	NotifySubscriptionUncanceled  *bool `json:"notifySubscriptionUncanceled,omitempty"`
	NotifySubscriptionPlanChanged *bool `json:"notifySubscriptionPlanChanged,omitempty"`
	NotifyChargeback              *bool `json:"notifyChargeback,omitempty"`
	// NotifyRefundSucceeded is the merchant notification sent when a refund on
	// a payment completes.
	NotifyRefundSucceeded *bool `json:"notifyRefundSucceeded,omitempty"`
	NotifyPayoutCompleted *bool `json:"notifyPayoutCompleted,omitempty"`
	NotifyPayoutFailed    *bool `json:"notifyPayoutFailed,omitempty"`
}

// CheckoutThemeSettings holds checkout page styling for a single theme.
type CheckoutThemeSettings struct {
	// CheckoutLogo is always nil. The checkout page shows the store's top-level
	// Store.Logo; set it via UpdateStoreParams.Logo. A non-nil value sent in
	// CheckoutSettings is ignored and the response carries a Warnings entry.
	//
	// Deprecated: Use Store.Logo / UpdateStoreParams.Logo instead.
	CheckoutLogo            *string `json:"checkoutLogo"`
	CheckoutColorPrimary    string  `json:"checkoutColorPrimary"`
	CheckoutColorBackground string  `json:"checkoutColorBackground"`
	CheckoutColorCard       string  `json:"checkoutColorCard"`
	CheckoutColorText       string  `json:"checkoutColorText"`
	CheckoutBorderRadius    string  `json:"checkoutBorderRadius"`
}

// CheckoutSettings holds light and dark theme settings for the checkout page.
type CheckoutSettings struct {
	DefaultDarkMode bool                  `json:"defaultDarkMode"`
	Light           CheckoutThemeSettings `json:"light"`
	Dark            CheckoutThemeSettings `json:"dark"`
}

// Store is the store entity returned by Stores.Create / Update / Delete.
type Store struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Status EntityStatus `json:"status"`
	// Logo is the store logo URL shown on the checkout page. Logos uploaded as
	// a base64 data URI come back as a CDN URL such as
	// https://media.waffo.ai/stores/{STO_xxx}/logo/{sha256}.{ext}.
	Logo                 *string               `json:"logo"`
	SupportEmail         *string               `json:"supportEmail"`
	Website              *string               `json:"website"`
	Slug                 *string               `json:"slug"`
	ProdEnabled          bool                  `json:"prodEnabled"`
	NotificationSettings *NotificationSettings `json:"notificationSettings"`
	CheckoutSettings     *CheckoutSettings     `json:"checkoutSettings"`
	DeletedAt            *string               `json:"deletedAt"`
	CreatedAt            string                `json:"createdAt"`
	UpdatedAt            string                `json:"updatedAt"`
}

// CreateStoreParams is the input to Stores.Create.
type CreateStoreParams struct {
	Name string `json:"name"`
}

// UpdateStoreParams is the input to Stores.Update. Settings objects accept
// partial updates — omitted sub-fields keep their existing values, an explicit
// null clears the whole group.
//
// SupportEmail and Website are not writable here. They are derived from
// ownership verification and are set only by the flows that prove it: email
// code binding and domain verification, or KYB approval. Read them back from
// Store.
type UpdateStoreParams struct {
	ID     string        `json:"id"`
	Name   *string       `json:"name,omitempty"`
	Status *EntityStatus `json:"status,omitempty"`
	// Logo accepts an http(s) URL (stored as-is) or a base64 image data URI
	// ("data:image/<type>;base64,...", at most 3 MB decoded; PNG, JPEG, WebP,
	// GIF, SVG or ICO). A data URI is uploaded to the Waffo Pancake CDN and the
	// stored value becomes a CDN URL such as
	// https://media.waffo.ai/stores/{STO_xxx}/logo/{sha256}.{ext}. The logo is
	// always stored as a PNG with the longest edge capped at 512px and metadata
	// such as EXIF/GPS removed; an ICO without a PNG frame is kept as ICO.
	// ExplicitNullPtr clears it.
	Logo                 *Nullable[string]               `json:"logo,omitempty"`
	NotificationSettings *Nullable[NotificationSettings] `json:"notificationSettings,omitempty"`
	CheckoutSettings     *Nullable[CheckoutSettings]     `json:"checkoutSettings,omitempty"`
}

// DeleteStoreParams is the input to Stores.Delete (soft delete).
type DeleteStoreParams struct {
	ID string `json:"id"`
}

// CreateStoreResult wraps the response of Stores.Create / Update / Delete.
type CreateStoreResult struct {
	Store    Store    `json:"store"`
	Warnings []Notice `json:"warnings,omitempty"`
}

// UpdateStoreResult mirrors CreateStoreResult; aliased for ergonomics.
type UpdateStoreResult = CreateStoreResult

// DeleteStoreResult mirrors CreateStoreResult; aliased for ergonomics.
type DeleteStoreResult = CreateStoreResult

// -----------------------------------------------------------------------------
// Store Merchant (coming soon — endpoints return 501)
// -----------------------------------------------------------------------------

// AddMerchantParams is the input to StoreMerchants.Add.
type AddMerchantParams struct {
	StoreID string `json:"storeId"`
	Email   string `json:"email"`
	Role    string `json:"role"`
}

// AddMerchantResult is the response of StoreMerchants.Add.
type AddMerchantResult struct {
	StoreID    string   `json:"storeId"`
	MerchantID string   `json:"merchantId"`
	Email      string   `json:"email"`
	Role       string   `json:"role"`
	Status     string   `json:"status"`
	AddedAt    string   `json:"addedAt"`
	Warnings   []Notice `json:"warnings,omitempty"`
}

// RemoveMerchantParams is the input to StoreMerchants.Remove.
type RemoveMerchantParams struct {
	StoreID    string `json:"storeId"`
	MerchantID string `json:"merchantId"`
}

// RemoveMerchantResult is the response of StoreMerchants.Remove.
type RemoveMerchantResult struct {
	Message   string   `json:"message"`
	RemovedAt string   `json:"removedAt"`
	Warnings  []Notice `json:"warnings,omitempty"`
}

// UpdateRoleParams is the input to StoreMerchants.UpdateRole.
type UpdateRoleParams struct {
	StoreID    string `json:"storeId"`
	MerchantID string `json:"merchantId"`
	Role       string `json:"role"`
}

// UpdateRoleResult is the response of StoreMerchants.UpdateRole.
type UpdateRoleResult struct {
	StoreID    string   `json:"storeId"`
	MerchantID string   `json:"merchantId"`
	Role       string   `json:"role"`
	UpdatedAt  string   `json:"updatedAt"`
	Warnings   []Notice `json:"warnings,omitempty"`
}

// -----------------------------------------------------------------------------
// Product — shared types
// -----------------------------------------------------------------------------

// PriceInfo is the per-currency price expressed in display units (for example
// "9.99" for USD, "1000" for JPY).
//
// TrialAmount applies to subscription products only. Leave it nil for a free
// trial; when set it requires metadata.trialDays on the product and must be
// lower than Amount.
type PriceInfo struct {
	Amount      string      `json:"amount"`
	TaxCategory TaxCategory `json:"taxCategory"`
	TrialAmount *string     `json:"trialAmount,omitempty"`
}

// Prices is the multi-currency price map keyed by ISO 4217 currency code.
type Prices map[string]PriceInfo

// MediaItem is a single image or video attached to a product.
type MediaItem struct {
	Type MediaType `json:"type"`
	// URL accepts, on create / update, an http(s) URL (stored as-is) or a
	// base64 image data URI ("data:image/<type>;base64,...", at most 3 MB
	// decoded). A data URI is uploaded to the Waffo Pancake CDN and replaced
	// with a URL such as
	// https://media.waffo.ai/stores/{STO_xxx}/product/{sha256}.{ext}.
	URL string  `json:"url"`
	Alt *string `json:"alt,omitempty"`
	// Thumbnail accepts the same values as URL.
	Thumbnail *string `json:"thumbnail,omitempty"`
}

// -----------------------------------------------------------------------------
// Onetime Product
// -----------------------------------------------------------------------------

// OnetimeProductDetail is the API shape of a one-time product.
type OnetimeProductDetail struct {
	ID          string               `json:"id"`
	StoreID     string               `json:"storeId"`
	Name        string               `json:"name"`
	Description *string              `json:"description"`
	Prices      Prices               `json:"prices"`
	Media       []MediaItem          `json:"media"`
	SuccessURL  *string              `json:"successUrl"`
	Metadata    map[string]any       `json:"metadata"`
	Status      ProductVersionStatus `json:"status"`
	CreatedAt   string               `json:"createdAt"`
	UpdatedAt   string               `json:"updatedAt"`
}

// CreateOnetimeProductParams is the input to OnetimeProducts.Create.
type CreateOnetimeProductParams struct {
	StoreID     string         `json:"storeId"`
	Name        string         `json:"name"`
	Prices      Prices         `json:"prices"`
	Description *string        `json:"description,omitempty"`
	Media       []MediaItem    `json:"media,omitempty"`
	SuccessURL  *string        `json:"successUrl,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

// UpdateOnetimeProductParams is the input to OnetimeProducts.Update. The
// server creates a new immutable version and skips when nothing has changed.
type UpdateOnetimeProductParams struct {
	ID          string         `json:"id"`
	Name        *string        `json:"name,omitempty"`
	Prices      Prices         `json:"prices,omitempty"`
	Description *string        `json:"description,omitempty"`
	Media       []MediaItem    `json:"media,omitempty"`
	SuccessURL  *string        `json:"successUrl,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

// PublishOnetimeProductParams promotes the test version to production.
type PublishOnetimeProductParams struct {
	ID string `json:"id"`
}

// UpdateOnetimeStatusParams flips between active and inactive.
type UpdateOnetimeStatusParams struct {
	ID     string               `json:"id"`
	Status ProductVersionStatus `json:"status"`
}

// OnetimeProductResult wraps the response of one-time product endpoints.
type OnetimeProductResult struct {
	Product  OnetimeProductDetail `json:"product"`
	Warnings []Notice             `json:"warnings,omitempty"`
}

// -----------------------------------------------------------------------------
// Coupon & Promotion Code
// -----------------------------------------------------------------------------

// CouponDiscount is the discount of a coupon: set PercentOff for
// CouponDiscountTypePercentage, or AmountOff (display-format amounts per
// currency, e.g. "5.00") for CouponDiscountTypeFixedAmount.
type CouponDiscount struct {
	Type       CouponDiscountType `json:"type"`
	PercentOff *float64           `json:"percentOff,omitempty"`
	AmountOff  map[string]string  `json:"amountOff,omitempty"`
}

// PromotionCodeRestrictions are the redemption restrictions of a promotion
// code, enforced together with its coupon's RedeemBy and MaxRedemptions (the
// only limits a coupon has).
type PromotionCodeRestrictions struct {
	// CustomerEmails limits the code to these buyer emails (case-insensitive).
	CustomerEmails []string `json:"customerEmails,omitempty"`
	// PerCustomerLimit is the lifetime uses of this code per buyer.
	PerCustomerLimit *int `json:"perCustomerLimit,omitempty"`
	// MaxRedemptions must not exceed the coupon's MaxRedemptions.
	MaxRedemptions *int `json:"maxRedemptions,omitempty"`
	// ExpiresAt (ISO 8601) must not be later than the coupon's RedeemBy; it
	// defaults to the coupon's RedeemBy.
	ExpiresAt *string `json:"expiresAt,omitempty"`
	// MinimumAmount is the minimum pre-discount, pre-tax amount per currency
	// (display format). Currencies not listed have no minimum.
	MinimumAmount map[string]string `json:"minimumAmount,omitempty"`
}

// PromotionCodeRestrictionsDetail is the API shape of a promotion code's restrictions.
type PromotionCodeRestrictionsDetail struct {
	CustomerEmails   []string          `json:"customerEmails"`
	PerCustomerLimit *int              `json:"perCustomerLimit"`
	MaxRedemptions   *int              `json:"maxRedemptions"`
	ExpiresAt        *string           `json:"expiresAt"`
	MinimumAmount    map[string]string `json:"minimumAmount"`
}

// CouponDetail is the API shape of a coupon. Buyers redeem a coupon with its
// own Code or one of its promotion codes; a coupon applied by CouponID needs no
// code. Its only redemption limits are RedeemBy and MaxRedemptions.
type CouponDetail struct {
	ID      string `json:"id"`
	StoreID string `json:"storeId"`
	Name    string `json:"name"`
	// Code is the coupon's own code (uppercase), usable by buyers at checkout.
	Code              string             `json:"code"`
	Status            CouponStatus       `json:"status"`
	DiscountType      CouponDiscountType `json:"discountType"`
	PercentOff        *float64           `json:"percentOff"`
	AmountOff         map[string]string  `json:"amountOff"`
	Duration          CouponDuration     `json:"duration"`
	DurationInPeriods *int               `json:"durationInPeriods"`
	ProductIDs        []string           `json:"productIds"`
	MaxRedemptions    *int               `json:"maxRedemptions"`
	RedeemBy          *string            `json:"redeemBy"`
	CreatedAt         string             `json:"createdAt"`
	UpdatedAt         string             `json:"updatedAt"`
}

// CreateCouponPromotionCodeParams is a promotion code created together with its
// coupon. A random 10-character code is generated when Code is nil.
type CreateCouponPromotionCodeParams struct {
	// Code is 3-32 letters, digits or '-', case-insensitive, unique among the
	// store's active codes and within the request (including the coupon's Code).
	Code *string `json:"code,omitempty"`
	// Restrictions follow the same rules as PromotionCodes.Create; MaxRedemptions
	// and ExpiresAt must stay within the coupon's limits.
	Restrictions *PromotionCodeRestrictions `json:"restrictions,omitempty"`
}

// CreateCouponParams is the input to Coupons.Create. A coupon only limits
// redemptions by RedeemBy and MaxRedemptions; buyer restrictions (emails,
// per-buyer limit, minimum amount) go on PromotionCodes.
type CreateCouponParams struct {
	StoreID string `json:"storeId"`
	// Name is an internal name (at most 64 characters), not visible to buyers.
	Name string `json:"name"`
	// Code is the coupon's own code buyers can type: 3-32 letters, digits or
	// '-', case-insensitive, unique among the store's active codes. A random
	// 10-character code is generated when Code is nil.
	Code     *string        `json:"code,omitempty"`
	Discount CouponDiscount `json:"discount"`
	// Duration defaults to CouponDurationOnce.
	Duration *CouponDuration `json:"duration,omitempty"`
	// DurationInPeriods is required when Duration is CouponDurationRepeating.
	DurationInPeriods *int `json:"durationInPeriods,omitempty"`
	// ProductIDs restricts the coupon to these products; empty means the whole store.
	ProductIDs []string `json:"productIds,omitempty"`
	// MaxRedemptions is the total redemption limit across the coupon's code and
	// all its promotion codes; refunds do not give uses back.
	MaxRedemptions *int `json:"maxRedemptions,omitempty"`
	// RedeemBy (ISO 8601) also ends discounts already attached to subscriptions.
	RedeemBy *string `json:"redeemBy,omitempty"`
	// PromotionCodes are created in the same request (0-20) and become usable
	// when the coupon is created.
	PromotionCodes []CreateCouponPromotionCodeParams `json:"promotionCodes,omitempty"`
}

// UpdateCouponParams is the input to Coupons.Update. The name is the only field
// that can change.
type UpdateCouponParams struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// DeactivateCouponParams is the input to Coupons.Deactivate.
type DeactivateCouponParams struct {
	ID string `json:"id"`
}

// CouponResult wraps a coupon returned by the coupon actions.
type CouponResult struct {
	Coupon   CouponDetail `json:"coupon"`
	Warnings []Notice     `json:"warnings,omitempty"`
}

// CreatedCouponDetail is the coupon returned by Coupons.Create, with the
// promotion codes created in the same request (in request order; empty when
// none were requested).
type CreatedCouponDetail struct {
	CouponDetail
	PromotionCodes []PromotionCodeDetail `json:"promotionCodes"`
}

// CreateCouponResult wraps the coupon returned by Coupons.Create.
type CreateCouponResult struct {
	Coupon   CreatedCouponDetail `json:"coupon"`
	Warnings []Notice            `json:"warnings,omitempty"`
}

// PromotionCodeDetail is the API shape of a promotion code.
type PromotionCodeDetail struct {
	ID           string                          `json:"id"`
	CouponID     string                          `json:"couponId"`
	Code         string                          `json:"code"`
	Status       PromotionCodeStatus             `json:"status"`
	Restrictions PromotionCodeRestrictionsDetail `json:"restrictions"`
	BatchID      *string                         `json:"batchId"`
	CreatedAt    string                          `json:"createdAt"`
}

// CreatePromotionCodeParams is the input to PromotionCodes.Create. A random
// code is generated when Code is nil.
type CreatePromotionCodeParams struct {
	CouponID     string                     `json:"couponId"`
	Code         *string                    `json:"code,omitempty"`
	Restrictions *PromotionCodeRestrictions `json:"restrictions,omitempty"`
}

// GeneratePromotionCodesParams is the input to PromotionCodes.Generate
// (1-500 codes, synchronous). Always retry with the same idempotency key: a
// retry without it generates another batch.
type GeneratePromotionCodesParams struct {
	CouponID string `json:"couponId"`
	Count    int    `json:"count"`
	// Prefix is 1-12 letters, digits or '-'.
	Prefix *string `json:"prefix,omitempty"`
	// Length of the random part, 8-16; defaults to 10.
	Length       *int                       `json:"length,omitempty"`
	Restrictions *PromotionCodeRestrictions `json:"restrictions,omitempty"`
}

// DeactivatePromotionCodeParams is the input to PromotionCodes.Deactivate.
type DeactivatePromotionCodeParams struct {
	ID string `json:"id"`
}

// PromotionCodeResult wraps a promotion code returned by the promotion code actions.
type PromotionCodeResult struct {
	PromotionCode PromotionCodeDetail `json:"promotionCode"`
	Warnings      []Notice            `json:"warnings,omitempty"`
}

// GeneratePromotionCodesResult is the result of PromotionCodes.Generate.
type GeneratePromotionCodesResult struct {
	BatchID        string                `json:"batchId"`
	PromotionCodes []PromotionCodeDetail `json:"promotionCodes"`
	Warnings       []Notice              `json:"warnings,omitempty"`
}

// -----------------------------------------------------------------------------
// Subscription Product
// -----------------------------------------------------------------------------

// SubscriptionProductDetail is the API shape of a subscription product.
type SubscriptionProductDetail struct {
	ID            string               `json:"id"`
	StoreID       string               `json:"storeId"`
	Name          string               `json:"name"`
	Description   *string              `json:"description"`
	BillingPeriod BillingPeriod        `json:"billingPeriod"`
	Prices        Prices               `json:"prices"`
	Media         []MediaItem          `json:"media"`
	SuccessURL    *string              `json:"successUrl"`
	Metadata      map[string]any       `json:"metadata"`
	Status        ProductVersionStatus `json:"status"`
	CreatedAt     string               `json:"createdAt"`
	UpdatedAt     string               `json:"updatedAt"`
}

// CreateSubscriptionProductParams is the input to SubscriptionProducts.Create.
type CreateSubscriptionProductParams struct {
	StoreID       string         `json:"storeId"`
	Name          string         `json:"name"`
	BillingPeriod BillingPeriod  `json:"billingPeriod"`
	Prices        Prices         `json:"prices"`
	Description   *string        `json:"description,omitempty"`
	Media         []MediaItem    `json:"media,omitempty"`
	SuccessURL    *string        `json:"successUrl,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
}

// UpdateSubscriptionProductParams is the input to SubscriptionProducts.Update.
type UpdateSubscriptionProductParams struct {
	ID            string         `json:"id"`
	Name          *string        `json:"name,omitempty"`
	BillingPeriod *BillingPeriod `json:"billingPeriod,omitempty"`
	Prices        Prices         `json:"prices,omitempty"`
	Description   *string        `json:"description,omitempty"`
	Media         []MediaItem    `json:"media,omitempty"`
	SuccessURL    *string        `json:"successUrl,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
}

// PublishSubscriptionProductParams promotes the test version to production.
type PublishSubscriptionProductParams struct {
	ID string `json:"id"`
}

// UpdateSubscriptionStatusParams flips between active and inactive.
type UpdateSubscriptionStatusParams struct {
	ID     string               `json:"id"`
	Status ProductVersionStatus `json:"status"`
}

// SubscriptionProductResult wraps the response of subscription endpoints.
type SubscriptionProductResult struct {
	Product  SubscriptionProductDetail `json:"product"`
	Warnings []Notice                  `json:"warnings,omitempty"`
}

// -----------------------------------------------------------------------------
// Subscription Product Group
// -----------------------------------------------------------------------------

// GroupRules is the rules object as returned on a group entity. Every switch is
// always present — the platform reports an unset switch as false rather than
// omitting it.
type GroupRules struct {
	SharedTrial bool `json:"sharedTrial"`
	// SelfServicePlanChange controls whether customers may switch plans within this
	// group on their own from the customer portal. A customer-credential plan change
	// link is rejected with 403 while this is off; merchant-issued links are unaffected.
	SelfServicePlanChange bool `json:"selfServicePlanChange"`
}

// GroupRulesInput is the rules object accepted on group create and update. Every
// switch is optional and the platform merges them field by field: sending one
// switch leaves the other at its stored value (unlike ProductIDs, which is a full
// replacement). A switch left out on create is created off.
type GroupRulesInput struct {
	SharedTrial           *bool `json:"sharedTrial,omitempty"`
	SelfServicePlanChange *bool `json:"selfServicePlanChange,omitempty"`
}

// SubscriptionProductGroup is the API shape of a subscription product group.
type SubscriptionProductGroup struct {
	ID          string      `json:"id"`
	StoreID     string      `json:"storeId"`
	Name        string      `json:"name"`
	Description *string     `json:"description"`
	Rules       GroupRules  `json:"rules"`
	ProductIDs  []string    `json:"productIds"`
	Environment Environment `json:"environment"`
	CreatedAt   string      `json:"createdAt"`
	UpdatedAt   string      `json:"updatedAt"`
}

// CreateSubscriptionProductGroupParams is the input to
// SubscriptionProductGroups.Create.
type CreateSubscriptionProductGroupParams struct {
	StoreID     string           `json:"storeId"`
	Name        string           `json:"name"`
	Description *string          `json:"description,omitempty"`
	Rules       *GroupRulesInput `json:"rules,omitempty"`
	ProductIDs  []string         `json:"productIds,omitempty"`
}

// UpdateSubscriptionProductGroupParams is the input to
// SubscriptionProductGroups.Update. ProductIDs is a full replacement, not a
// merge; Rules is the opposite — it is merged switch by switch.
type UpdateSubscriptionProductGroupParams struct {
	// ID is the group ID: a raw UUID, not a Short ID.
	ID          string           `json:"id"`
	Name        *string          `json:"name,omitempty"`
	Description *string          `json:"description,omitempty"`
	Rules       *GroupRulesInput `json:"rules,omitempty"`
	ProductIDs  []string         `json:"productIds,omitempty"`
}

// DeleteSubscriptionProductGroupParams is the input to
// SubscriptionProductGroups.Delete (hard delete).
type DeleteSubscriptionProductGroupParams struct {
	// ID is the group ID: a raw UUID, not a Short ID.
	ID string `json:"id"`
}

// PublishSubscriptionProductGroupParams promotes a test group to production.
type PublishSubscriptionProductGroupParams struct {
	// ID is the group ID: a raw UUID, not a Short ID.
	ID string `json:"id"`
}

// SubscriptionProductGroupResult wraps the response of group endpoints.
type SubscriptionProductGroupResult struct {
	Group    SubscriptionProductGroup `json:"group"`
	Warnings []Notice                 `json:"warnings,omitempty"`
}

// -----------------------------------------------------------------------------
// Invoice
// -----------------------------------------------------------------------------

// CreateInvoiceDownloadLinkParams is the input to Invoices.CreateDownloadLink.
type CreateInvoiceDownloadLinkParams struct {
	// PaymentID is the payment Short ID (PAY_xxx); the payment must have succeeded.
	PaymentID string `json:"paymentId"`
}

// InvoiceBillingDetail is the billing details currently shown on an invoice. A
// field is nil when it is not filled in.
type InvoiceBillingDetail struct {
	// Name is the customer name.
	Name *string `json:"name"`
	// BusinessName is the company name.
	BusinessName *string `json:"businessName"`
	// TaxID is the tax ID / VAT number.
	TaxID *string `json:"taxId"`
	// Country is the ISO 3166-1 alpha-2 country code.
	Country *string `json:"country"`
	City    *string `json:"city"`
	// State is the state or province.
	State    *string `json:"state"`
	Postcode *string `json:"postcode"`
}

// CreateInvoiceDownloadLinkResult is the response of Invoices.CreateDownloadLink.
type CreateInvoiceDownloadLinkResult struct {
	PaymentID string `json:"paymentId"`
	// InvoiceNumber is the invoice number, for example "INV-202612-7N2KQ"; it does
	// not change when the billing details do.
	InvoiceNumber string `json:"invoiceNumber"`
	// DownloadURL is a temporary PDF link. Anyone who has it can download the file
	// until ExpiresAt.
	DownloadURL string `json:"downloadUrl"`
	// ExpiresAt is when DownloadURL expires (ISO 8601 UTC), 1 hour after the call.
	ExpiresAt string `json:"expiresAt"`
	// InvoiceURL is the invoice page link; it does not expire. Anyone who has it can
	// view the invoice and edit its billing details.
	InvoiceURL string `json:"invoiceUrl"`
	// BillingDetail is the current billing details, as rendered in the PDF.
	BillingDetail InvoiceBillingDetail `json:"billingDetail"`
	// RevisedAt is when the billing details were last changed after payment (ISO
	// 8601 UTC); nil when they never were.
	RevisedAt *string `json:"revisedAt"`
	// BuyerEmail is the customer email address.
	BuyerEmail string   `json:"buyerEmail"`
	Warnings   []Notice `json:"warnings,omitempty"`
}

// -----------------------------------------------------------------------------
// Order
// -----------------------------------------------------------------------------

// CancelSubscriptionParams is the input to Orders.CancelSubscription and to
// CustomerSession.CancelSubscription.
type CancelSubscriptionParams struct {
	OrderID string `json:"orderId"`
}

// CancelSubscriptionResult is the response of CancelSubscription.
type CancelSubscriptionResult struct {
	OrderID  string                  `json:"orderId"`
	Status   SubscriptionOrderStatus `json:"status"`
	Warnings []Notice                `json:"warnings,omitempty"`
}

// BillingDetail captures customer billing information for checkout.
type BillingDetail struct {
	Country      string  `json:"country"`
	IsBusiness   bool    `json:"isBusiness"`
	Postcode     *string `json:"postcode,omitempty"`
	State        *string `json:"state,omitempty"`
	BusinessName *string `json:"businessName,omitempty"`
	TaxID        *string `json:"taxId,omitempty"`
}

// PriceSnapshot overrides the product price for a single checkout session and is
// accepted with API Key authentication only.
//
// For subscription products it replaces the regular period price; the trial
// price comes from the product version locked into the session.
type PriceSnapshot struct {
	Amount      string      `json:"amount"`
	TaxCategory TaxCategory `json:"taxCategory"`
}

// CreateCheckoutSessionParams is the input to Checkout.CreateSession.
type CreateCheckoutSessionParams struct {
	ProductID     string         `json:"productId"`
	Currency      string         `json:"currency"`
	PriceSnapshot *PriceSnapshot `json:"priceSnapshot,omitempty"`
	WithTrial     *bool          `json:"withTrial,omitempty"`
	BuyerEmail    *string        `json:"buyerEmail,omitempty"`
	// LockBuyerEmail controls whether the customer can change the pre-filled BuyerEmail on the checkout page.
	// It defaults to true when BuyerEmail is set; pass Ptr(false) to keep the email editable. A pointer so that
	// false is sent rather than dropped by omitempty.
	LockBuyerEmail *bool `json:"lockBuyerEmail,omitempty"`
	// BillingDetail couples the cashier to the order's billing country: it then offers only that
	// country's payment market and the customer cannot switch. The country that applies is the one on
	// the finished order, not the one sent here; a country outside the payment markets Waffo covers
	// applies no restriction. Leave nil to keep the cashier unrestricted.
	BillingDetail    *BillingDetail    `json:"billingDetail,omitempty"`
	SuccessURL       *string           `json:"successUrl,omitempty"`
	ExpiresInSeconds *int              `json:"expiresInSeconds,omitempty"`
	DarkMode         *bool             `json:"darkMode,omitempty"`
	Metadata         map[string]string `json:"metadata,omitempty"`
	// OrderMerchantExternalID is the order-side business identifier (max 128 chars); inherited by orders, payments, refunds.
	OrderMerchantExternalID *string `json:"orderMerchantExternalId,omitempty"`
	// Language is the default language of the hosted checkout page (IETF BCP 47).
	// The customer can switch it on the page; omit to let the provider infer.
	Language *CashierLanguage `json:"language,omitempty"`
	// IncludePaymentMethods is a whitelist — offer only these methods. Every value must be supported
	// by the product type x currency pair, otherwise the request is rejected. Mutually exclusive with
	// ExcludePaymentMethods; omit both to offer every method the currency supports.
	IncludePaymentMethods []PaymentMethod `json:"includePaymentMethods,omitempty"`
	// ExcludePaymentMethods is a blacklist — offer everything the currency supports except these.
	// Values the currency does not offer are ignored, so one blacklist can be reused across currencies.
	// Mutually exclusive with IncludePaymentMethods.
	ExcludePaymentMethods []PaymentMethod `json:"excludePaymentMethods,omitempty"`
	// CouponID applies a coupon to the session (Short ID, CPN_xxx — the Pancake coupon ID, not
	// the payment provider's). The discount is locked: the customer sees it applied but cannot
	// change or remove it, and no code entry field is shown. The customer sees the discount but
	// not a code, even when the coupon has its own code — to show a code, prefill it with
	// PromotionCode instead. Works for one-time products and new
	// subscriptions (plan changes take one through CreatePlanChangeSessionParams.CouponID). On a
	// subscription the coupon's CouponDuration decides how many billing periods are discounted.
	// The platform answers 409 for a coupon from another store or environment, one that is not
	// active or expires within 60 seconds, one not covering the product, and a fixed amount coupon
	// with no amount in Currency. Rules tied to the customer are checked when the order is placed.
	// Mutually exclusive with PromotionCode and AllowPromotionCodes.
	CouponID *string `json:"couponId,omitempty"`
	// PromotionCode prefills a promotion code on the checkout page (the code string the customer
	// would type, case-insensitive). Merchant credentials only. The customer sees the code, also
	// when it is the coupon's own code. With AllowPromotionCodes set to
	// true the customer can replace it with another code or remove it; left nil (or false) the
	// code is locked. The platform looks the code up among currently usable promotion codes and
	// answers 409 for one that cannot be used in this store, environment, product or currency,
	// naming the reason. Rules tied to the customer are checked when the order is placed.
	// Mutually exclusive with CouponID.
	PromotionCode *string `json:"promotionCode,omitempty"`
	// AllowPromotionCodes shows a code entry field on the checkout page, where the customer can
	// enter a coupon code or promotion code. The platform defaults it to false for sessions
	// created with the API Key. Together with PromotionCode, true lets the customer change or
	// remove the prefilled code. Mutually exclusive with CouponID.
	AllowPromotionCodes *bool `json:"allowPromotionCodes,omitempty"`
}

// CheckoutSessionResult is the response of Checkout.CreateSession and
// Checkout.Anonymous.Create.
type CheckoutSessionResult struct {
	SessionID   string `json:"sessionId"`
	CheckoutURL string `json:"checkoutUrl"`
	ExpiresAt   string `json:"expiresAt"`
	// CheckoutVersion is which checkout the session opens: "v2" is the one-page
	// checkout (stored session; can be closed with Checkout.ExpireSession), "v1"
	// the legacy checkout. Plan-change sessions are always "v1". Empty on
	// responses of platform versions before the one-page checkout — treat an
	// empty value as "v1".
	CheckoutVersion string   `json:"checkoutVersion,omitempty"`
	Warnings        []Notice `json:"warnings,omitempty"`
}

// ExpireCheckoutSessionParams is the input to Checkout.ExpireSession.
type ExpireCheckoutSessionParams struct {
	// CheckoutSessionID is the checkout session ID ("cs_" + lowercase UUID, not a
	// Short ID) — the SessionID returned when a one-page checkout session
	// (checkoutVersion "v2") was created.
	CheckoutSessionID string `json:"checkoutSessionId"`
}

// ExpireCheckoutSessionResult is the response of Checkout.ExpireSession.
type ExpireCheckoutSessionResult struct {
	// CheckoutSessionID is the session ID, same value as the request.
	CheckoutSessionID string `json:"checkoutSessionId"`
	// Status is always "expired", also when the session had already expired.
	Status   string   `json:"status"`
	Warnings []Notice `json:"warnings,omitempty"`
}

// CreatePlanChangeSessionParams is the input to Checkout.CreatePlanChangeSession.
//
// A plan change is the same create-session endpoint in a different mode, and
// OriginOrderID is what switches it — which is why it is a plain required field
// here instead of an optional one on CreateCheckoutSessionParams. The returned
// CheckoutURL points at the change confirmation page
// (…/store/{slug}/change/{sessionId}), where the customer confirms the change.
//
// BuyerEmail and BillingDetail have no counterpart here: in plan change mode the
// customer email, billing details and tax all come from the origin subscription.
type CreatePlanChangeSessionParams struct {
	// OriginOrderID is the subscription being changed (Short ID, ORD_xxx). Required —
	// its presence is what puts the request into plan change mode.
	OriginOrderID string `json:"originOrderId"`
	// ProductID is the target plan — a subscription product other than the current one.
	ProductID string `json:"productId"`
	Currency  string `json:"currency"`
	// ChangeTiming is when the new plan takes effect. Leave nil to let the platform
	// derive it from the change direction; the derived tier is not echoed back.
	ChangeTiming *ChangeTiming `json:"changeTiming,omitempty"`
	// ChangeAmount is what to actually charge for this change, as a display string,
	// tax inclusive (e.g. "12.00") — the "charge this much" form. Mutually exclusive
	// with ChangeCreditAmount: the same number means the opposite thing under each, so
	// sending both is rejected with a 400 rather than one being picked. Merchant
	// credentials only — any other credential has it silently dropped by the platform,
	// the same way PriceSnapshot is on a new purchase.
	ChangeAmount *string `json:"changeAmount,omitempty"`
	// ChangeCreditAmount is how much to credit against this change, as a display
	// string, tax inclusive (e.g. "8.00") — the "credit this much" form, same unit and
	// tax basis as ChangeAmount. Mutually exclusive with ChangeAmount (sending both is
	// a 400) and merchant credentials only.
	ChangeCreditAmount *string `json:"changeCreditAmount,omitempty"`
	// WithTrial is the trial toggle for the target plan. Three-state and identical to a
	// new purchase: true grants one, false withholds one, nil follows the product
	// group's rule. Merchant credentials only — silently dropped otherwise.
	WithTrial *bool `json:"withTrial,omitempty"`
	// PriceSnapshot overrides the target plan's price for this session.
	PriceSnapshot    *PriceSnapshot    `json:"priceSnapshot,omitempty"`
	SuccessURL       *string           `json:"successUrl,omitempty"`
	ExpiresInSeconds *int              `json:"expiresInSeconds,omitempty"`
	DarkMode         *bool             `json:"darkMode,omitempty"`
	Metadata         map[string]string `json:"metadata,omitempty"`
	// OrderMerchantExternalID is the order-side business identifier (max 128 chars);
	// inherited by orders, payments, refunds.
	OrderMerchantExternalID *string `json:"orderMerchantExternalId,omitempty"`
	// Language is the default language of the confirmation page (IETF BCP 47).
	Language *CashierLanguage `json:"language,omitempty"`
	// IncludePaymentMethods is a whitelist, mutually exclusive with ExcludePaymentMethods.
	IncludePaymentMethods []PaymentMethod `json:"includePaymentMethods,omitempty"`
	// ExcludePaymentMethods is a blacklist, mutually exclusive with IncludePaymentMethods.
	ExcludePaymentMethods []PaymentMethod `json:"excludePaymentMethods,omitempty"`
	// CouponID applies a coupon to the new plan (Short ID, CPN_xxx). Locked: the customer
	// cannot change or remove it, and no code entry field is shown; they see the discount
	// but not a code. It replaces the
	// subscription's current discount — the remaining periods of that discount are dropped
	// and the new coupon's CouponDuration counts from the new subscription's first charge
	// above zero. The platform checks it against the target plan's product, with the same
	// 409 reasons as CreateCheckoutSessionParams.CouponID.
	//
	// Without a coupon or promotion code, the current discount carries over to the new plan
	// with the periods already used, unless it has no periods left, its coupon's RedeemBy is
	// within 60 seconds, or the coupon is deactivated — then the new plan is charged the full
	// price. See https://docs.waffo.ai/guides/discounts#plan-changes.
	//
	// Mutually exclusive with PromotionCode and AllowPromotionCodes.
	CouponID *string `json:"couponId,omitempty"`
	// PromotionCode prefills a promotion code on the confirmation page (the code string,
	// case-insensitive). Merchant credentials only. Like CouponID it replaces the
	// subscription's current discount. With AllowPromotionCodes set to true the customer can
	// replace it with another code or remove it; otherwise it is locked. The platform answers
	// 409 when it cannot be used for the target plan. Mutually exclusive with CouponID.
	PromotionCode *string `json:"promotionCode,omitempty"`
	// AllowPromotionCodes shows a code entry field on the confirmation page, where the
	// customer can enter a coupon code or promotion code for the new plan. The platform
	// defaults it to false for sessions created with the API Key. Together with
	// PromotionCode, true lets the customer change or remove the prefilled code. Mutually
	// exclusive with CouponID.
	AllowPromotionCodes *bool `json:"allowPromotionCodes,omitempty"`
}

// -----------------------------------------------------------------------------
// Customer self-service
// -----------------------------------------------------------------------------

// CancelOnetimeOrderParams is the input to CustomerSession.CancelOnetimeOrder.
type CancelOnetimeOrderParams struct {
	OrderID string `json:"orderId"`
}

// CancelOnetimeOrderResult is the response of CancelOnetimeOrder.
type CancelOnetimeOrderResult struct {
	OrderID  string   `json:"orderId"`
	Status   string   `json:"status"`
	Warnings []Notice `json:"warnings,omitempty"`
}

// ReactivateSubscriptionParams is the input to
// CustomerSession.ReactivateSubscription.
type ReactivateSubscriptionParams struct {
	OrderID string `json:"orderId"`
}

// ReactivateSubscriptionResult is the response of ReactivateSubscription.
type ReactivateSubscriptionResult struct {
	OrderID  string   `json:"orderId"`
	Status   string   `json:"status"`
	Warnings []Notice `json:"warnings,omitempty"`
}

// RequestedAmount specifies the amount and currency for a refund request.
type RequestedAmount struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

// RefundTicketVersionData holds the per-submission data of a refund ticket.
type RefundTicketVersionData struct {
	Reason          string           `json:"reason"`
	RequestedAmount *RequestedAmount `json:"requestedAmount"`
}

// CreateRefundTicketParams is the input to CustomerSession.CreateRefundTicket.
type CreateRefundTicketParams struct {
	PaymentID       string          `json:"paymentId"`
	Reason          string          `json:"reason"`
	RequestedAmount RequestedAmount `json:"requestedAmount"`
	Metadata        map[string]any  `json:"metadata,omitempty"`
	// RefundTicketMerchantExternalID is the refund-ticket business identifier (max 128 chars); inherited by the executed refund on PSP success.
	RefundTicketMerchantExternalID *string `json:"refundTicketMerchantExternalId,omitempty"`
}

// ResubmitRefundTicketParams is the input to
// CustomerSession.ResubmitRefundTicket.
type ResubmitRefundTicketParams struct {
	TicketID        string          `json:"ticketId"`
	PaymentID       string          `json:"paymentId"`
	Reason          string          `json:"reason"`
	RequestedAmount RequestedAmount `json:"requestedAmount"`
}

// RefundTicket is the entity returned by refund ticket create / resubmit.
type RefundTicket struct {
	ID               string                   `json:"id"`
	Type             string                   `json:"type"`
	Status           string                   `json:"status"`
	SubjectID        string                   `json:"subjectId"`
	SubmitterID      string                   `json:"submitterId"`
	SubmitterType    string                   `json:"submitterType"`
	CurrentVersionID *string                  `json:"currentVersionId"`
	ReviewerID       *string                  `json:"reviewerId"`
	ReviewedAt       *string                  `json:"reviewedAt"`
	ReviewNote       *string                  `json:"reviewNote"`
	RejectReason     *string                  `json:"rejectReason"`
	ExecutedAt       *string                  `json:"executedAt"`
	Metadata         map[string]any           `json:"metadata"`
	VersionNumber    *int                     `json:"versionNumber"`
	VersionData      *RefundTicketVersionData `json:"versionData"`
	// RefundTicketMerchantExternalID is the refund-ticket business identifier (max 128 chars, immutable across resubmits).
	RefundTicketMerchantExternalID *string `json:"refundTicketMerchantExternalId"`
	CreatedAt                      string  `json:"createdAt"`
	UpdatedAt                      string  `json:"updatedAt"`
}

// RefundTicketResult wraps the refund ticket response envelope.
type RefundTicketResult struct {
	Ticket   RefundTicket `json:"ticket"`
	Warnings []Notice     `json:"warnings,omitempty"`
}

// -----------------------------------------------------------------------------
// Checkout — convenience wrappers
// -----------------------------------------------------------------------------

// AnonymousCheckoutParams is the input to Checkout.Anonymous.Create. The
// checkout form is left blank unless BuyerEmail or BillingDetail are supplied.
type AnonymousCheckoutParams = CreateCheckoutSessionParams

// AuthenticatedCheckoutParams is the input to Checkout.Authenticated.Create.
// It extends CreateCheckoutSessionParams with BuyerIdentity, which is routed
// to the issue-session-token endpoint while the remaining fields go to the
// create-session endpoint.
type AuthenticatedCheckoutParams struct {
	CreateCheckoutSessionParams
	// BuyerIdentity is encoded into the JWT for merchant-side customer
	// identification. Use BuyerEmail to pre-fill the checkout form's email
	// input; the two fields are independent.
	BuyerIdentity string `json:"-"`
}

// CustomerPlanChangeParams is the input to
// CustomerSession.CreatePlanChangeSession.
//
// Same endpoint as CreatePlanChangeSessionParams, reached with a customer session
// token instead of the merchant API Key. The credential is what narrows the field
// set: a customer-session request carries no merchant id, so the platform treats
// every API-Key-only field as absent and silently drops it — no error says so.
// Those fields are therefore left off this struct rather than accepted and ignored:
// ChangeAmount, ChangeCreditAmount, WithTrial, PriceSnapshot, ExpiresInSeconds,
// Metadata, OrderMerchantExternalID, IncludePaymentMethods and ExcludePaymentMethods.
// BuyerEmail and BillingDetail are absent for the same reason they are on the
// merchant struct — plan change mode takes both from the origin subscription.
type CustomerPlanChangeParams struct {
	// OriginOrderID is the customer's own subscription being changed (Short ID, ORD_xxx).
	OriginOrderID string `json:"originOrderId"`
	// ProductID is the target plan — must sit in the same product group as the current plan.
	ProductID string `json:"productId"`
	// Currency must match the origin subscription.
	Currency string `json:"currency"`
	// ChangeTiming is when the new plan takes effect. Leave nil to let the platform
	// derive it from the change direction.
	ChangeTiming *ChangeTiming `json:"changeTiming,omitempty"`
	SuccessURL   *string       `json:"successUrl,omitempty"`
	DarkMode     *bool         `json:"darkMode,omitempty"`
	// Language is the default language of the confirmation page (IETF BCP 47).
	Language *CashierLanguage `json:"language,omitempty"`
}

// AuthenticatedPlanChangeParams is the input to
// Checkout.Authenticated.CreatePlanChange. Same split as
// AuthenticatedCheckoutParams: BuyerIdentity is routed to the issue-session-token
// endpoint while the remaining fields go to the create-session endpoint.
type AuthenticatedPlanChangeParams struct {
	CreatePlanChangeSessionParams
	// BuyerIdentity is encoded into the JWT for merchant-side customer
	// identification, so the customer reaches the confirmation page signed in.
	BuyerIdentity string `json:"-"`
}

// AuthenticatedCheckoutResult is the response of Checkout.Authenticated.Create
// — session and token data merged into one struct.
type AuthenticatedCheckoutResult struct {
	SessionID      string `json:"sessionId"`
	CheckoutURL    string `json:"checkoutUrl"`
	ExpiresAt      string `json:"expiresAt"`
	Token          string `json:"token"`
	TokenExpiresAt string `json:"tokenExpiresAt"`
	// CheckoutVersion is which checkout the session opens: "v2" is the one-page
	// checkout (stored session; can be closed with Checkout.ExpireSession), "v1"
	// the legacy checkout. Plan-change sessions are always "v1". Empty on
	// responses of platform versions before the one-page checkout — treat an
	// empty value as "v1".
	CheckoutVersion string   `json:"checkoutVersion,omitempty"`
	Warnings        []Notice `json:"warnings,omitempty"`
}

// -----------------------------------------------------------------------------
// GraphQL
// -----------------------------------------------------------------------------

// GraphQLParams is a GraphQL query string with optional variables.
type GraphQLParams struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

// GraphQLErrorLocation marks a position in the query string for diagnostics.
type GraphQLErrorLocation struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}

// GraphQLError is the legacy name for {@link Notice}. Same shape (the unified
// Notice already includes Locations / Path for graphql-js errors). Kept as a
// type alias for backwards compatibility with existing imports.
//
// Deprecated: use Notice.
type GraphQLError = Notice

// GraphQLWarning is the legacy name for {@link Notice}. Kept as a type alias.
//
// Deprecated: use Notice.
type GraphQLWarning = Notice

// GraphQLResponse is the untyped GraphQL response — Data is left as raw bytes
// so callers can unmarshal into whichever struct they prefer.
type GraphQLResponse struct {
	Data     json.RawMessage `json:"data"`
	Errors   []Notice        `json:"errors,omitempty"`
	Warnings []Notice        `json:"warnings,omitempty"`
}

// envelope is the standard wire envelope { data, errors?, warnings? } produced
// by both REST writes and GraphQL queries (see handbook command-layer.md).
type envelope struct {
	Data     json.RawMessage `json:"data"`
	Errors   []Notice        `json:"errors,omitempty"`
	Warnings []Notice        `json:"warnings,omitempty"`
}

// TypedGraphQLResponse is the typed GraphQL response produced by
// [GraphQLQuery] / [CustomerGraphQLQuery].
type TypedGraphQLResponse[T any] struct {
	Data     T                `json:"data"`
	Errors   []GraphQLError   `json:"errors,omitempty"`
	Warnings []GraphQLWarning `json:"warnings,omitempty"`
}

// -----------------------------------------------------------------------------
// Webhook
// -----------------------------------------------------------------------------

// WebhookAmountBreakdown is the amount breakdown of the object a webhook event
// refers to: the price snapshot behind a charge, the original payment behind a
// refund, or the plan price behind a subscription status change.
//
// Money fields are display strings, already converted from minor units ("29.00" for
// USD, "4500" for JPY). The block never uses the name Amount — that name belongs to
// the event's own figure at the top level.
type WebhookAmountBreakdown struct {
	// Total is the amount after tax.
	Total string `json:"total"`
	// Subtotal is the amount before tax; nil when the snapshot carries no subtotal.
	Subtotal *string `json:"subtotal,omitempty"`
	// TaxAmount is the tax portion.
	TaxAmount string `json:"taxAmount"`
	// TaxRate is the tax rate as a percentage number (10 means 10%).
	TaxRate *float64 `json:"taxRate,omitempty"`
	// TaxName is the tax name (for example "Consumption Tax").
	TaxName *string `json:"taxName,omitempty"`
	// ListTotal is the price before the discount, tax included. Present only in
	// ListPrice and OriginalPayment, and only when that payment was recorded with the
	// discount fields — nil for payments recorded before these keys were introduced.
	// Never set in PlanPrice, which is always the list price before any discount. When
	// present, ListTotal - DiscountAmount = Total: Total is the amount expected for that
	// payment after the discount. Without a discount ListTotal equals Total.
	ListTotal *string `json:"listTotal,omitempty"`
	// DiscountAmount is the discount applied to that payment, tax included; zero in
	// display format ("0.00" for USD, "0" for JPY) when no discount applies. Present
	// under the same conditions as ListTotal. With a discount, Total and TaxAmount are
	// the discounted amounts while Subtotal stays the pre-discount amount excluding tax,
	// so Subtotal + TaxAmount does not equal Total — use ListTotal - DiscountAmount = Total.
	DiscountAmount *string `json:"discountAmount,omitempty"`
}

// WebhookEventData is the canonical payload shape of the order, subscription,
// refund and chargeback webhook events. Many fields are conditional on the event
// type — for example refund.* events populate the refund.* fields while leaving the
// subscription.* fields nil. The checkout.* events carry a different shape; decode
// them into WebhookCheckoutSessionData. The store.* and dispute.* events have their
// own shapes too; see WebhookEventType.
type WebhookEventData struct {
	OrderID                       string  `json:"orderId"`
	OrderStatus                   *string `json:"orderStatus,omitempty"`
	BuyerEmail                    string  `json:"buyerEmail"`
	MerchantProvidedBuyerIdentity *string `json:"merchantProvidedBuyerIdentity,omitempty"`
	// OrderMerchantExternalID is the order business identifier; present on order/payment + refund events (inherited from order).
	OrderMerchantExternalID *string `json:"orderMerchantExternalId,omitempty"`
	// RefundTicketMerchantExternalID is the refund-ticket business identifier; only on refund.* events.
	RefundTicketMerchantExternalID *string           `json:"refundTicketMerchantExternalId,omitempty"`
	Currency                       string            `json:"currency"`
	BillingDetail                  map[string]any    `json:"billingDetail,omitempty"`
	OrderMetadata                  map[string]string `json:"orderMetadata,omitempty"`

	// ChargedAmount is the amount the payment channel actually charged, as a display
	// string. Present only on payment events (order.completed,
	// subscription.payment_succeeded), and only when the channel reported an amount —
	// nil otherwise, never zero-filled. It differs from ListPrice when a prorated
	// credit or a zero-amount card check applies.
	ChargedAmount *string `json:"chargedAmount,omitempty"`
	// RefundedAmount is the amount the payment channel actually refunded, as a display
	// string. Present only on refund events (refund.succeeded, refund.failed), and only
	// when the channel reported an amount — nil otherwise, never zero-filled.
	RefundedAmount *string `json:"refundedAmount,omitempty"`

	// Deprecated: the same name carries a different subject per event family. Use
	// ChargedAmount on payment events, RefundedAmount on refund events, and
	// PlanPrice.Total on subscription status events. Removal is no earlier than 12
	// months away and ships with the next major version. On payment events this field
	// reports the amount actually charged; see the webhook API reference for the
	// effective date of that change.
	Amount string `json:"amount"`
	// Deprecated: use ListPrice.TaxAmount on payment events, OriginalPayment.TaxAmount
	// on refund events, and PlanPrice.TaxAmount on subscription status events. Removal
	// is no earlier than 12 months away and ships with the next major version.
	TaxAmount string `json:"taxAmount"`
	// Deprecated: use ListPrice.TaxRate on payment events, OriginalPayment.TaxRate on
	// refund events, and PlanPrice.TaxRate on subscription status events. Removal is no
	// earlier than 12 months away and ships with the next major version.
	TaxRate *float64 `json:"taxRate,omitempty"`
	// Deprecated: use ListPrice.TaxName on payment events, OriginalPayment.TaxName on
	// refund events, and PlanPrice.TaxName on subscription status events. Removal is no
	// earlier than 12 months away and ships with the next major version.
	TaxName *string `json:"taxName,omitempty"`
	// Deprecated: use ListPrice.Subtotal on payment events, OriginalPayment.Subtotal on
	// refund events, and PlanPrice.Subtotal on subscription status events. Removal is no
	// earlier than 12 months away and ships with the next major version.
	Subtotal *string `json:"subtotal,omitempty"`
	// Deprecated: use ListPrice.Total on payment events, OriginalPayment.Total on refund
	// events, and PlanPrice.Total on subscription status events. Removal is no earlier
	// than 12 months away and ships with the next major version.
	Total *string `json:"total,omitempty"`

	// ListPrice is the price snapshot recorded for this payment. With a coupon or
	// promotion code, Total is the discounted amount expected for the payment, and
	// ListTotal / DiscountAmount give the price before the discount and the discount
	// itself (when the payment was recorded with them). Present only on payment events;
	// nil when the order carries no amount snapshot.
	ListPrice *WebhookAmountBreakdown `json:"listPrice,omitempty"`
	// OriginalChargedAmount is what the payment being refunded actually collected, as a
	// display string. Present only on refund events, and only when the channel reported an
	// amount for that payment — nil otherwise, never zero-filled. It is the ceiling a refund
	// can reach; OriginalPayment.Total next to it is the amount expected for that payment,
	// after any discount (the price before the discount is its ListTotal). The two differ
	// when a prorated credit or a zero-amount card check applied to that payment, and
	// refunding up to the expected amount is then rejected by the channel.
	OriginalChargedAmount *string `json:"originalChargedAmount,omitempty"`
	// OriginalPayment is the payment being refunded, as it was originally charged. It
	// carries ListTotal / DiscountAmount when that payment was recorded with them, read
	// the same way as in ListPrice. Present only on refund events; nil when that payment
	// carries no amount snapshot.
	OriginalPayment *WebhookAmountBreakdown `json:"originalPayment,omitempty"`
	// PlanPrice is the subscription's list price for the current phase, always before
	// any coupon discount — ListTotal / DiscountAmount are never set on it; the
	// discounted amount of a charge is in ListPrice on subscription.payment_succeeded.
	// Present only on subscription status events (every subscription.* event except
	// subscription.payment_succeeded); nil when the subscription carries no price
	// snapshot.
	PlanPrice *WebhookAmountBreakdown `json:"planPrice,omitempty"`

	ProductName        string            `json:"productName"`
	ProductDescription *string           `json:"productDescription,omitempty"`
	ProductMetadata    map[string]string `json:"productMetadata,omitempty"`

	PaymentID     *string `json:"paymentId,omitempty"`
	PaymentStatus *string `json:"paymentStatus,omitempty"`
	PaymentMethod *string `json:"paymentMethod,omitempty"`
	// PaymentMethodBrand is the wallet or card brand, optional independently of PaymentMethod.
	PaymentMethodBrand   *string `json:"paymentMethodBrand,omitempty"`
	PaymentLast4         *string `json:"paymentLast4,omitempty"`
	PaymentFailureReason *string `json:"paymentFailureReason,omitempty"`
	PaymentDate          *string `json:"paymentDate,omitempty"`
	// PaymentTimestamp is when Waffo recorded the payment (ISO 8601 UTC with milliseconds,
	// e.g. "2026-04-18T08:29:58.412Z"); present whenever PaymentDate is, which is its UTC date part.
	PaymentTimestamp *string `json:"paymentTimestamp,omitempty"`
	// InvoiceNumber is the invoice number of the payment, for example
	// "INV-202612-7N2KQ". Present only on order.completed and
	// subscription.payment_succeeded; nil when the number was not available as the
	// event was sent. Get it with Invoices.CreateDownloadLink in that case.
	InvoiceNumber *string `json:"invoiceNumber,omitempty"`
	// InvoiceURL is the invoice page link of the payment; it does not expire. Anyone
	// who has it can view the invoice and edit its billing details. Present under the
	// same conditions as InvoiceNumber. For the PDF, use Invoices.CreateDownloadLink.
	InvoiceURL *string `json:"invoiceUrl,omitempty"`

	// PeriodNumber is the billing period this event refers to, as reported by the payment channel.
	PeriodNumber *int `json:"periodNumber,omitempty"`

	BillingPeriod      *string `json:"billingPeriod,omitempty"`
	CurrentPeriodStart *string `json:"currentPeriodStart,omitempty"`
	CurrentPeriodEnd   *string `json:"currentPeriodEnd,omitempty"`
	CanceledAt         *string `json:"canceledAt,omitempty"`

	RefundStatus    *string `json:"refundStatus,omitempty"`
	RefundReason    *string `json:"refundReason,omitempty"`
	RefundCreatedAt *string `json:"refundCreatedAt,omitempty"`

	// Chargeback is the chargeback case; present only on chargeback.filed and
	// chargeback.updated.
	Chargeback *WebhookChargeback `json:"chargeback,omitempty"`
}

// WebhookChargeback is the chargeback case carried in data.chargeback on
// chargeback.filed and chargeback.updated. The rest of the event data describes
// the disputed payment and its order with the common order and payment fields
// (OrderID, BuyerEmail, Currency, Amount, PaymentID, ...). The payment-event-only
// amount fields ChargedAmount and ListPrice are not included; use
// Chargeback.DisputedAmount for the disputed amount.
//
// Money fields are display strings; Status and LifeCycle are passed through from
// the payment channel as an open set. Each field is nil when the channel did not
// report it.
type WebhookChargeback struct {
	// ChargebackID is the chargeback Short ID (CHB_xxx).
	ChargebackID *string `json:"chargebackId"`
	// PSPChargebackID is the chargeback ID assigned by the payment channel.
	PSPChargebackID *string `json:"pspChargebackId"`
	// LifeCycle is the chargeback cycle, for example "FIRST_CYCLE" or "SECOND_CYCLE".
	LifeCycle *string `json:"lifeCycle"`
	// Status is the current status as reported by the payment channel.
	Status *string `json:"status"`
	// PreviousStatus is the status before the change; only sent on chargeback.updated.
	PreviousStatus *string `json:"previousStatus,omitempty"`
	// DisputedAmount is the disputed amount as a display string.
	DisputedAmount *string `json:"disputedAmount"`
	// Currency is the currency of DisputedAmount.
	Currency *string `json:"currency"`
	// ChargebackFee is the chargeback fee as a display string, in FeeCurrency.
	ChargebackFee *string `json:"chargebackFee"`
	// FeeCurrency is the currency of ChargebackFee.
	FeeCurrency *string `json:"feeCurrency"`
	// Deadline is the deadline to respond to the chargeback (ISO 8601).
	Deadline *string `json:"deadline"`
}

// WebhookStoreDomainChangedData is the data of store.domain_changed: the store's
// verified domain was replaced after review. Store-level event — no order,
// payment or amount fields.
type WebhookStoreDomainChangedData struct {
	// StoreID is the store Short ID (STO_xxx).
	StoreID string `json:"storeId"`
	// StoreName is the store name.
	StoreName string `json:"storeName"`
	// OldDomain is the verified domain before the change; nil when the store had no domain bound.
	OldDomain *string `json:"oldDomain"`
	// NewDomain is the domain the store switched to.
	NewDomain *string `json:"newDomain"`
	// EffectiveAt is when the new domain took effect (ISO 8601).
	EffectiveAt *string `json:"effectiveAt"`
}

// WebhookStoreDomainUnboundData is the data of store.domain_unbound: the store's
// domain was unbound. Store-level event — no order, payment or amount fields.
type WebhookStoreDomainUnboundData struct {
	// StoreID is the store Short ID (STO_xxx).
	StoreID string `json:"storeId"`
	// Domain is the domain that was unbound.
	Domain *string `json:"domain"`
	// UnboundAt is when the domain was unbound (ISO 8601).
	UnboundAt *string `json:"unboundAt"`
	// Method is who unbound it: "merchant" (the store owner) or "admin" (Waffo).
	Method *string `json:"method"`
}

// WebhookDisputeMessage is the new message carried in data.dispute.message on
// dispute.message_received.
type WebhookDisputeMessage struct {
	// MessageID is the message Short ID (DMSG_xxx).
	MessageID string `json:"messageId"`
	// AuthorType is who wrote it: "buyer" is the customer, in the customer portal;
	// "channel" arrived through the payment channel: the payer's complaint or message
	// relayed by the channel (e.g. WeChat Pay), or a notice from the channel itself.
	AuthorType string `json:"authorType"`
	// Body is the message text.
	Body string `json:"body"`
	// AttachmentCount is the number of attachments on the message.
	AttachmentCount int `json:"attachmentCount"`
	// CreatedAt is when the message was created (ISO 8601).
	CreatedAt string `json:"createdAt"`
}

// WebhookDispute is the customer complaint carried in data.dispute on the
// dispute.* events. Complaints come from the customer portal (Source "portal")
// or from a payment channel such as WeChat Pay (Source "wechat"). IDs are Short
// IDs (DSP_ / PAY_ / ORD_); the envelope's ID is the complaint ID.
type WebhookDispute struct {
	// DisputeID is the complaint Short ID (DSP_xxx).
	DisputeID string `json:"disputeId"`
	// Source is where the complaint came from: "portal" or "wechat".
	Source string `json:"source"`
	// Status is the complaint status when the event occurred: "open",
	// "in_progress", "waiting_buyer", "pending_refund", "resolved" or "closed".
	Status string `json:"status"`
	// PreviousStatus is the status before the change; only on dispute.updated.
	PreviousStatus *string `json:"previousStatus,omitempty"`
	// Escalated reports whether the payment channel has escalated the complaint.
	Escalated bool `json:"escalated"`
	// Category is the complaint category chosen in the customer portal; nil for
	// payment channel complaints.
	Category *string `json:"category"`
	// Reason is the reason reported by the payment channel; nil for portal complaints.
	Reason *string `json:"reason"`
	// Description is the complaint text written by the customer (at most 2000 characters).
	Description string `json:"description"`
	// RespondBy is the deadline for the merchant to respond (ISO 8601).
	RespondBy *string `json:"respondBy"`
	// PaymentID is the payment the complaint is about (PAY_xxx).
	PaymentID string `json:"paymentId"`
	// OrderID is the order of that payment (ORD_xxx).
	OrderID *string `json:"orderId"`
	// BuyerEmail is the customer email. Portal complaints use the contact email
	// the customer entered, falling back to the order email; WeChat Pay
	// complaints are nil (the channel does not share the payer's email, and the
	// order email is not assumed to be the payer's).
	BuyerEmail *string `json:"buyerEmail"`
	// Amount is the payment amount as a display string (for example "19.99").
	Amount *string `json:"amount"`
	// Currency is the currency of Amount.
	Currency *string `json:"currency"`
	// PSPDisputeID is the complaint ID assigned by the payment channel; nil for
	// portal complaints.
	PSPDisputeID *string `json:"pspDisputeId"`
	// Message is the new message; only on dispute.message_received.
	Message *WebhookDisputeMessage `json:"message,omitempty"`
}

// WebhookDisputeEventData is the data of dispute.created, dispute.updated and
// dispute.message_received.
//
// Example:
//
//	evt, err := pancake.VerifyWebhookTyped[pancake.WebhookDisputeEventData](body, sig, nil)
//	if err == nil && evt.EventType == string(pancake.WebhookEventTypeDisputeCreated) {
//	    log.Println(evt.Data.Dispute.DisputeID, evt.Data.Dispute.Description)
//	}
type WebhookDisputeEventData struct {
	// Dispute is the complaint.
	Dispute WebhookDispute `json:"dispute"`
}

// WebhookCheckoutSessionData is the payload of the checkout.completed and
// checkout.expired webhook events. It identifies a checkout session of the one-page
// checkout and its order, nothing more: unmarshal WebhookEvent.Data into it, or verify
// with VerifyWebhookTyped[WebhookCheckoutSessionData]. These events are sent in
// addition to the order and subscription events — a completed one-time session also
// sends order.completed, a subscription also subscription.activated — and those carry
// the full order details; look the order up by OrderID.
//
// checkout.completed is sent once per session when it completes (the one-time order
// was paid or the subscription was activated); checkout.expired when the session
// expired without completing, possibly before any order was created. A session the
// buyer moved back to the legacy checkout sends neither.
type WebhookCheckoutSessionData struct {
	// SessionID is the checkout session ID ("cs_" followed by a UUID, not a Short ID) —
	// the CheckoutSessionResult.SessionID returned when the session was created. The
	// envelope's ID and EventID carry the same value.
	SessionID string `json:"sessionId"`
	// Status is "completed" on checkout.completed and "expired" on checkout.expired.
	Status string `json:"status"`
	// OrderID is the order Short ID (ORD_xxx); nil when the session expired before an
	// order was created.
	OrderID *string `json:"orderId"`
}

// WebhookEvent is the verified envelope returned by VerifyWebhook. Data is
// kept as raw bytes so callers may unmarshal it into WebhookEventData,
// WebhookCheckoutSessionData (checkout.* events), WebhookStoreDomainChangedData /
// WebhookStoreDomainUnboundData (store.* events), WebhookDisputeEventData
// (dispute.* events) or a custom struct via VerifyWebhookTyped.
type WebhookEvent struct {
	ID        string          `json:"id"`
	Timestamp string          `json:"timestamp"`
	EventType string          `json:"eventType"`
	EventID   string          `json:"eventId"`
	StoreID   string          `json:"storeId"`
	StoreName string          `json:"storeName"`
	Mode      Environment     `json:"mode"`
	Data      json.RawMessage `json:"data"`
}

// TypedWebhookEvent is the typed envelope produced by VerifyWebhookTyped.
type TypedWebhookEvent[T any] struct {
	ID        string      `json:"id"`
	Timestamp string      `json:"timestamp"`
	EventType string      `json:"eventType"`
	EventID   string      `json:"eventId"`
	StoreID   string      `json:"storeId"`
	StoreName string      `json:"storeName"`
	Mode      Environment `json:"mode"`
	Data      T           `json:"data"`
}

// WebhookPublicKeys configures the public key(s) used to verify webhook
// signatures. A single string is shared between test and prod; the struct
// variant is used to set keys per environment.
type WebhookPublicKeys struct {
	// Shared is the single key used for both environments. Mutually exclusive
	// with Test/Prod.
	Shared string
	Test   string
	Prod   string
}

// IsZero reports whether no keys are configured.
func (k WebhookPublicKeys) IsZero() bool {
	return k.Shared == "" && k.Test == "" && k.Prod == ""
}

// VerifyWebhookOptions tunes [VerifyWebhook]. The zero value is valid.
type VerifyWebhookOptions struct {
	// Environment forces verification against the named environment's key.
	// When zero, both prod and test keys are tried (prod first).
	Environment Environment
	// ToleranceMS is how far in the past a signature timestamp may be, in
	// milliseconds. Set to a negative value to disable timestamp checking
	// entirely (which also disables FutureToleranceMS). Zero selects
	// DefaultWebhookToleranceMS, which covers the full delivery retry schedule:
	// the timestamp is stamped before the first attempt and retries reuse it.
	ToleranceMS int64
	// FutureToleranceMS is how far in the future a signature timestamp may be,
	// in milliseconds. Only clock skew on the receiving server puts a timestamp
	// ahead of now, so this stays tight. Zero selects
	// DefaultWebhookFutureToleranceMS. Ignored when ToleranceMS is negative.
	FutureToleranceMS int64
	// PublicKey, when non-empty, overrides all resolution chains and is used
	// directly for verification.
	PublicKey string
	// PublicKeys injects config-level keys into the resolution chain.
	// When using Webhooks.Verify this is set automatically from the client
	// config; standalone callers can pass it directly.
	PublicKeys *WebhookPublicKeys
}

// -----------------------------------------------------------------------------
// Content Safety
// -----------------------------------------------------------------------------

// ScanPromptParams is the input to ContentSafety.ScanPrompt.
type ScanPromptParams struct {
	Prompt   string           `json:"prompt"`
	Locale   string           `json:"locale,omitempty"`
	Semantic ScanSemanticMode `json:"semantic,omitempty"`
}

// ScanResult is the redacted verdict of ContentSafety.ScanPrompt — no scores,
// thresholds, or keyword text. Continue to generation only when Action is
// [ScanActionAllow].
type ScanResult struct {
	Action            ScanAction           `json:"action"`
	ReasonCode        ScanReasonCode       `json:"reasonCode"`
	MatchedCategories []ScanPolicyCategory `json:"matchedCategories"`
	RequestID         string               `json:"requestId"`
	SemanticStatus    ScanSemanticStatus   `json:"semanticStatus"`
	Warnings          []Notice             `json:"warnings,omitempty"`
}

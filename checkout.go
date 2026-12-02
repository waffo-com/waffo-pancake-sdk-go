package pancake

import (
	"context"
	"sync"
)

// CheckoutResource creates checkout sessions and offers two convenience
// sub-resources (Anonymous and Authenticated) for the most common flows.
// CreatePlanChangeSession covers the third flow — changing the plan of an
// existing subscription. Anonymous has no plan change counterpart: a Store Slug
// session is an anonymous credential with no subscription to attribute the change
// to, and the platform answers 403 for it.
// ExpireSession closes a one-page checkout session the customer has not paid.
//
// Every method on this resource validates its input before sending, as resource
// methods do throughout the SDK.
type CheckoutResource struct {
	// Anonymous creates checkout sessions without a customer identity.
	Anonymous *CheckoutAnonymousResource
	// Authenticated creates checkout sessions that include a customer-session
	// token for post-purchase self-service.
	Authenticated *CheckoutAuthenticatedResource

	http *httpClient
}

func newCheckoutResource(h *httpClient) *CheckoutResource {
	return &CheckoutResource{
		http:          h,
		Anonymous:     &CheckoutAnonymousResource{http: h},
		Authenticated: &CheckoutAuthenticatedResource{http: h},
	}
}

// CreateSession is the low-level checkout-session endpoint. Most callers
// should prefer Checkout.Anonymous.Create or Checkout.Authenticated.Create.
//
// It validates the same fields as those two methods, including that CouponID is
// a CPN_ Short ID and is not combined with PromotionCode or AllowPromotionCodes,
// and that PromotionCode is not empty.
//
// Example:
//
//	session, err := client.Checkout.CreateSession(ctx, pancake.CreateCheckoutSessionParams{
//	    ProductID: "PROD_...",
//	    Currency:  "USD",
//	})
//	// Redirect the customer to session.CheckoutURL.
//
//	// Apply a coupon the customer cannot change...
//	_, err = client.Checkout.CreateSession(ctx, pancake.CreateCheckoutSessionParams{
//	    ProductID: "PROD_...",
//	    Currency:  "USD",
//	    CouponID:  pancake.Ptr("CPN_..."),
//	})
//	// ...or let the customer enter a code on the checkout page.
//	_, err = client.Checkout.CreateSession(ctx, pancake.CreateCheckoutSessionParams{
//	    ProductID:           "PROD_...",
//	    Currency:            "USD",
//	    AllowPromotionCodes: pancake.Ptr(true),
//	})
//	// ...or prefill a promotion code; AllowPromotionCodes true lets the customer
//	// change or remove it, leave it nil to lock the code.
//	_, err = client.Checkout.CreateSession(ctx, pancake.CreateCheckoutSessionParams{
//	    ProductID:           "PROD_...",
//	    Currency:            "USD",
//	    PromotionCode:       pancake.Ptr("SPRING-20"),
//	    AllowPromotionCodes: pancake.Ptr(true),
//	})
func (r *CheckoutResource) CreateSession(ctx context.Context, p CreateCheckoutSessionParams, opts ...RequestOption) (*CheckoutSessionResult, error) {
	if err := validateCheckoutCommon(&p); err != nil {
		return nil, err
	}
	out, warnings, err := postAction[CheckoutSessionResult](ctx, r.http, "/v1/actions/checkout/create-session", p, opts)
	if err != nil {
		return nil, err
	}
	out.Warnings = warnings
	return out, nil
}

// CreatePlanChangeSession issues a link that changes an existing subscription to
// another plan. It hits the same create-session endpoint as CreateSession, in the
// mode selected by OriginOrderID, and the returned CheckoutURL points at the change
// confirmation page (…/store/{slug}/change/{sessionId}) instead of the cashier.
//
// ChangeAmount, ChangeCreditAmount and WithTrial are merchant-credential only; the
// platform silently drops them for any other credential. ChangeAmount and
// ChangeCreditAmount are mutually exclusive and the platform rejects both-at-once
// with a 400 — this method forwards what the caller passes.
//
// CouponID (locked), PromotionCode (prefilled; changeable only with
// AllowPromotionCodes true) or AllowPromotionCodes alone (code entry field) set the
// discount. A coupon or code replaces the subscription's current discount; without
// one the current discount carries over with the periods already used, unless it has
// no periods left, its coupon's RedeemBy is within 60 seconds, or the coupon is
// deactivated. CouponID with PromotionCode or AllowPromotionCodes returns *Error
// (400, ErrorLayerSDK) before the request is sent.
//
// Example:
//
//	session, err := client.Checkout.CreatePlanChangeSession(ctx, pancake.CreatePlanChangeSessionParams{
//	    OriginOrderID:      "ORD_...",
//	    ProductID:          "PROD_...",
//	    Currency:           "USD",
//	    ChangeTiming:       pancake.Ptr(pancake.ChangeTimingImmediate),
//	    ChangeCreditAmount: pancake.Ptr("8.00"),
//	})
//	// Send the customer to session.CheckoutURL.
func (r *CheckoutResource) CreatePlanChangeSession(ctx context.Context, p CreatePlanChangeSessionParams, opts ...RequestOption) (*CheckoutSessionResult, error) {
	if err := validatePlanChangeCommon(&p); err != nil {
		return nil, err
	}
	out, warnings, err := postAction[CheckoutSessionResult](ctx, r.http, "/v1/actions/checkout/create-session", p, opts)
	if err != nil {
		return nil, err
	}
	out.Warnings = warnings
	return out, nil
}

// ExpireSession closes (expires) a one-page checkout session the customer has
// not paid. Only one-page checkout sessions (checkoutVersion "v2") can be closed;
// pass the SessionID returned when the session was created as CheckoutSessionID.
//
// A successful result only confirms that the session is now expired; it does
// not guarantee that the pending order has been voided or the discount
// reservation released. The session may not have created an order yet; when it
// has, a one-time order moves to canceled and a subscription order to closed —
// rely on the order's own status. The checkout.expired webhook is delivered
// asynchronously: it may arrive after this call returns and is retried on
// failure. A session that has already expired returns the same result and does
// not send checkout.expired again. A customer who already had the payment form
// open may still be charged; that payment is refunded automatically.
//
// The platform refuses with *Error; Errors[0].Message is the code to branch on
// and Errors[0].AIHint explains it:
//
//   - 404 SESSION_NOT_FOUND — not in your stores in this environment, or a
//     legacy checkout session
//   - 409 SESSION_COMPLETED — the customer already paid
//   - 409 SESSION_FALLEN_BACK — the customer moved to the legacy checkout
//   - 409 SYNC_IN_PROGRESS — retry with backoff
//   - 409 VERSION_CONFLICT — retry
//   - 409 PAYMENT_IN_FLIGHT — a submitted payment has not finished; wait for
//     checkout.completed or retry later
//   - 502 PSP_INQUIRY_FAILED — nothing was changed; retry, and do not treat the
//     session as expired
//
// Example:
//
//	res, err := client.Checkout.ExpireSession(ctx, pancake.ExpireCheckoutSessionParams{
//	    CheckoutSessionID: "cs_3f2b9c1e-7a4d-4e8b-9c21-5d6f0a1b2c3d",
//	})
//	// res.Status == "expired"
func (r *CheckoutResource) ExpireSession(ctx context.Context, p ExpireCheckoutSessionParams, opts ...RequestOption) (*ExpireCheckoutSessionResult, error) {
	if err := validateRequired("checkoutSessionId", p.CheckoutSessionID); err != nil {
		return nil, err
	}
	out, warnings, err := postAction[ExpireCheckoutSessionResult](ctx, r.http, "/v1/actions/checkout/session/expire", p, opts)
	if err != nil {
		return nil, err
	}
	out.Warnings = warnings
	return out, nil
}

// CheckoutAnonymousResource creates checkout sessions without a customer
// identity. The form on the checkout page is left blank unless BuyerEmail or
// BillingDetail are supplied.
type CheckoutAnonymousResource struct {
	http *httpClient
}

// Create creates an anonymous checkout session.
//
// Example:
//
//	res, err := client.Checkout.Anonymous.Create(ctx, pancake.AnonymousCheckoutParams{
//	    ProductID: "PROD_...",
//	    Currency:  "USD",
//	})
func (r *CheckoutAnonymousResource) Create(ctx context.Context, p AnonymousCheckoutParams, opts ...RequestOption) (*CheckoutSessionResult, error) {
	if err := validateCheckoutCommon(&p); err != nil {
		return nil, err
	}
	out, warnings, err := postAction[CheckoutSessionResult](ctx, r.http, "/v1/actions/checkout/create-session", p, opts)
	if err != nil {
		return nil, err
	}
	out.Warnings = warnings
	return out, nil
}

// CheckoutAuthenticatedResource creates checkout sessions with a merchant-
// provided customer identity. It issues a session token in parallel with the
// session creation and appends "#token=..." to the returned URL. Create issues a
// new-purchase link, CreatePlanChange a plan change link.
type CheckoutAuthenticatedResource struct {
	http *httpClient
}

// Create issues a customer session token and creates a checkout session
// concurrently, then returns a unified result whose CheckoutURL carries the
// token as a URL fragment.
//
// BuyerIdentity is sent only to the issue-session-token endpoint; every other
// field is forwarded to the create-session endpoint unchanged.
//
// Example:
//
//	res, err := client.Checkout.Authenticated.Create(ctx, pancake.AuthenticatedCheckoutParams{
//	    CreateCheckoutSessionParams: pancake.CreateCheckoutSessionParams{
//	        ProductID:  "PROD_...",
//	        Currency:   "USD",
//	        BuyerEmail: pancake.Ptr("customer@example.com"),
//	    },
//	    BuyerIdentity: "user-123",
//	})
func (r *CheckoutAuthenticatedResource) Create(ctx context.Context, p AuthenticatedCheckoutParams, opts ...RequestOption) (*AuthenticatedCheckoutResult, error) {
	if err := validateCheckoutCommon(&p.CreateCheckoutSessionParams); err != nil {
		return nil, err
	}
	if err := validateRequired("buyerIdentity", p.BuyerIdentity); err != nil {
		return nil, err
	}
	return r.issueTokenAndSession(ctx, p.ProductID, p.BuyerIdentity, p.CreateCheckoutSessionParams, opts)
}

// CreatePlanChange issues a plan change link for an existing subscription together
// with a customer session token, so the customer reaches the change confirmation
// page (…/store/{slug}/change/{sessionId}) already signed in. BuyerIdentity is sent
// only to the issue-session-token endpoint; every other field goes to create-session.
//
// The request is signed with the merchant API Key, so ChangeAmount,
// ChangeCreditAmount and WithTrial are honored here; a customer credential calling
// the endpoint directly would have them silently dropped. ChangeAmount and
// ChangeCreditAmount remain mutually exclusive — the platform answers 400 when both
// are sent.
//
// Example:
//
//	res, err := client.Checkout.Authenticated.CreatePlanChange(ctx, pancake.AuthenticatedPlanChangeParams{
//	    CreatePlanChangeSessionParams: pancake.CreatePlanChangeSessionParams{
//	        OriginOrderID: "ORD_...",
//	        ProductID:     "PROD_...",
//	        Currency:      "USD",
//	        ChangeTiming:  pancake.Ptr(pancake.ChangeTimingNextPeriod),
//	    },
//	    BuyerIdentity: "user-123",
//	})
func (r *CheckoutAuthenticatedResource) CreatePlanChange(ctx context.Context, p AuthenticatedPlanChangeParams, opts ...RequestOption) (*AuthenticatedCheckoutResult, error) {
	if err := validatePlanChangeCommon(&p.CreatePlanChangeSessionParams); err != nil {
		return nil, err
	}
	if err := validateRequired("buyerIdentity", p.BuyerIdentity); err != nil {
		return nil, err
	}
	return r.issueTokenAndSession(ctx, p.ProductID, p.BuyerIdentity, p.CreatePlanChangeSessionParams, opts)
}

// issueTokenAndSession issues a session token and creates a checkout session
// concurrently, then merges both responses into one result. sessionBody is the
// create-session payload, which differs between a new purchase and a plan change.
func (r *CheckoutAuthenticatedResource) issueTokenAndSession(
	ctx context.Context,
	productID, buyerIdentity string,
	sessionBody any,
	opts []RequestOption,
) (*AuthenticatedCheckoutResult, error) {
	tokenBody := struct {
		ProductID     string `json:"productId"`
		BuyerIdentity string `json:"buyerIdentity"`
	}{
		ProductID:     productID,
		BuyerIdentity: buyerIdentity,
	}

	var (
		tok          *SessionToken
		session      *CheckoutSessionResult
		tokWarnings  []Notice
		sessWarnings []Notice
		errTok       error
		errSess      error
		wg           sync.WaitGroup
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		// The caller's idempotency key addresses the session, not the token: one key
		// cannot cover two endpoints, and re-issuing a token is harmless.
		tok, tokWarnings, errTok = postAction[SessionToken](ctx, r.http, "/v1/actions/auth/issue-session-token", tokenBody, nil)
	}()
	go func() {
		defer wg.Done()
		session, sessWarnings, errSess = postAction[CheckoutSessionResult](ctx, r.http, "/v1/actions/checkout/create-session", sessionBody, opts)
	}()
	wg.Wait()

	if errTok != nil {
		return nil, errTok
	}
	if errSess != nil {
		return nil, errSess
	}

	warnings := append(append([]Notice(nil), tokWarnings...), sessWarnings...)
	return &AuthenticatedCheckoutResult{
		SessionID:       session.SessionID,
		CheckoutURL:     session.CheckoutURL + "#token=" + tok.Token,
		ExpiresAt:       session.ExpiresAt,
		Token:           tok.Token,
		TokenExpiresAt:  tok.ExpiresAt,
		CheckoutVersion: session.CheckoutVersion,
		Warnings:        warnings,
	}, nil
}

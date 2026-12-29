# github.com/waffo-com/waffo-pancake-sdk-go

Go SDK for the Waffo Pancake Merchant of Record (MoR) payment platform.

- Zero runtime dependencies, Go >= 1.22
- Automatic RSA-SHA256 request signing; opt-in idempotency keys per call
- Full type definitions (20 enums, 40+ structs)
- Webhook verification with embedded public keys (test/prod)
- The [product benefits](#product-benefits) API and webhook field match the `@waffo/pancake-ts` 0.31.0 release candidate.

## Installation

```bash
go get github.com/waffo-com/waffo-pancake-sdk-go
```

Requires Go 1.22 or newer.

## Quick Start

> Most merchants create stores and products in the
> [Dashboard](https://pancake.waffo.ai/dashboard). The SDK is primarily used
> for checkout integration — redirecting customers from your site to the Waffo
> checkout page.

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"

    "github.com/waffo-com/waffo-pancake-sdk-go"
)

func main() {
    client, err := pancake.New(pancake.Config{
        MerchantID: os.Getenv("WAFFO_MERCHANT_ID"), // "MER_..." Short ID
        PrivateKey: os.Getenv("WAFFO_PRIVATE_KEY"), // RSA PEM
    })
    if err != nil {
        log.Fatal(err)
    }

    ctx := context.Background()

    // Create a checkout session — one call handles token + session + URL.
    result, err := client.Checkout.Authenticated.Create(ctx, pancake.AuthenticatedCheckoutParams{
        CreateCheckoutSessionParams: pancake.CreateCheckoutSessionParams{
            ProductID:  "PROD_xxx",
            Currency:   "USD",
            BuyerEmail: pancake.Ptr("customer@example.com"),
        },
        BuyerIdentity: "user-123", // your user's identity
    })
    if err != nil {
        log.Fatal(err)
    }

    // Redirect the customer to result.CheckoutURL (includes #token=...).
    fmt.Println(result.CheckoutURL)
}
```

## Configuration

| Field              | Type                          | Required | Description                                                       |
| ------------------ | ----------------------------- | -------- | ----------------------------------------------------------------- |
| `MerchantID`       | `string`                      | yes      | Merchant ID in `MER_{base62}` format                              |
| `PrivateKey`       | `string`                      | yes      | RSA private key in PEM format (auto-normalized)                   |
| `BaseURL`          | `string`                      | no       | API base URL override (default: `https://api.waffo.ai`)           |
| `Environment`      | `pancake.Environment`         | for customer sessions | `EnvironmentTest` or `EnvironmentProd`, sent as `X-Environment`. No default — override per session with `CustomerWithEnvironment` |
| `HTTPClient`       | `*http.Client`                | no       | Custom HTTP client (default: `http.DefaultClient`)                |
| `WebhookPublicKey` | `pancake.WebhookPublicKeys`   | no       | Custom webhook public key(s) — overrides the built-in defaults    |

The SDK auto-normalizes PEM input variants: standard PEM, PKCS#1, PKCS#8,
literal `\n` from env vars, Windows line endings, and raw base64.

## Checkout Integration

Two flows, mirroring the TypeScript SDK:

| Mode          | Method                                | Customer identity     | Form state | Use case                                 |
| ------------- | ------------------------------------- | ------------------ | ---------- | ---------------------------------------- |
| Authenticated | `Checkout.Authenticated.Create(...)`  | Merchant-provided  | Pre-filled | Sites with user accounts (recommended)   |
| Anonymous     | `Checkout.Anonymous.Create(...)`      | None               | Empty      | Template stores, one-time purchase links |

```go
// Authenticated (recommended): identity binds the order to a stable
// merchant-controlled ID even if the customer changes the email on the form.
res, err := client.Checkout.Authenticated.Create(ctx, pancake.AuthenticatedCheckoutParams{
    CreateCheckoutSessionParams: pancake.CreateCheckoutSessionParams{
        ProductID:  "PROD_...",
        Currency:   "USD",
        BuyerEmail: pancake.Ptr("customer@example.com"),
        PriceSnapshot: &pancake.PriceSnapshot{
            Amount:      "19.99",
            TaxCategory: pancake.TaxCategoryDigitalGoods,
        },
        OrderMerchantExternalID: pancake.Ptr("ORDER-2026-00891"), // optional, see Business-Side Identifiers below
        Language: pancake.Ptr(pancake.CashierLanguagePtBR), // optional, checkout page default language
        // optional whitelist; or ExcludePaymentMethods to drop specific ones
        IncludePaymentMethods: []pancake.PaymentMethod{pancake.PaymentMethodCard, pancake.PaymentMethodApplePay},
    },
    BuyerIdentity: "user-123",
})

// Anonymous: customer fills the form themselves.
res, err := client.Checkout.Anonymous.Create(ctx, pancake.AnonymousCheckoutParams{
    ProductID: "PROD_...",
    Currency:  "USD",
})
```

Opening the URL in a new tab is recommended so customers can return to your site
without losing page state.

### Discounts at checkout

A session either carries a coupon you chose (locked), or works with promotion codes —
a code you prefill, a code entry field, or both. A coupon never comes with either. The
fields work with `CreateSession`, `Anonymous.Create` and `Authenticated.Create`, and on
plan changes with `CreatePlanChangeSession` and `Authenticated.CreatePlanChange`, for
one-time products, new subscriptions and plan changes.

```go
// Apply a coupon (CPN_ ID from Coupons.Create): the customer sees "discount applied"
// and the discounted amount, but cannot see, change or remove the code.
res, err := client.Checkout.Authenticated.Create(ctx, pancake.AuthenticatedCheckoutParams{
    CreateCheckoutSessionParams: pancake.CreateCheckoutSessionParams{
        ProductID: "PROD_...",
        Currency:  "USD",
        CouponID:  pancake.Ptr("CPN_..."),
    },
    BuyerIdentity: "user-123",
})

// Or show a code entry field where the customer types a coupon or promotion code.
session, err := client.Checkout.Anonymous.Create(ctx, pancake.AnonymousCheckoutParams{
    ProductID:           "PROD_...",
    Currency:            "USD",
    AllowPromotionCodes: pancake.Ptr(true),
})

// Or prefill a promotion code (the code string). With AllowPromotionCodes true the
// customer can replace it with another code or remove it; left nil the code is locked.
session, err = client.Checkout.CreateSession(ctx, pancake.CreateCheckoutSessionParams{
    ProductID:           "PROD_...",
    Currency:            "USD",
    PromotionCode:       pancake.Ptr("SPRING-20"),
    AllowPromotionCodes: pancake.Ptr(true),
})
```

- `AllowPromotionCodes` defaults to `false` for sessions created with your API Key.
- `PromotionCode` takes the code string (case-insensitive) and needs your API Key. With
  `AllowPromotionCodes` true the customer can replace the prefilled code or remove it and
  enter another; left nil (or false) the code is locked.
- Setting `CouponID` together with `PromotionCode` or `AllowPromotionCodes` (either
  value), a `CouponID` without the `CPN_` prefix, or an empty `PromotionCode`, returns
  `*pancake.Error` (400, `ErrorLayerSDK`) before any request is sent.
- The platform rejects a coupon or prefilled promotion code that belongs to another store
  or environment, is not `active`, expires within 60 seconds, does not cover the product,
  or is a fixed amount with no amount in the session currency, with a 409 whose message
  names the reason.
  Rules tied to the customer are checked when the order is placed.
- On a subscription, the coupon's `Duration` decides how many billing periods are
  discounted: `once` one period, `repeating` `DurationInPeriods` periods, `forever` every
  period until the subscription ends. Only periods with a price above zero count — a free
  trial uses no discount and it starts with the first paid period, while a paid trial is
  discounted and counts as the first period. With any duration, renewals charged after the
  coupon's `RedeemBy` are charged the full price.
- A promotion code's minimum amount is checked against the first charge that should be
  discounted, before the discount and excluding tax: the trial price for a paid trial, the
  regular price otherwise.
- A use is counted once, when the first discounted charge succeeds. If the subscription is
  canceled before that (for example during a free trial), it first moves to `canceling`, and
  the use is given back when the subscription ends.
- On a plan change, a coupon or code replaces the subscription's current discount and
  counts its periods from the new subscription's first charge above zero; without one, the
  current discount carries over to the new plan with the periods already used, unless it
  has no periods left, its coupon's `RedeemBy` is within 60 seconds, or the coupon is
  deactivated — then the new plan is charged the full price. A promotion code's minimum
  amount is checked against the new plan's regular price before the discount, excluding
  tax, without subtracting the credit for the current plan. See
  [Discounts](https://docs.waffo.ai/guides/discounts#plan-changes).

### Plan change links

Switching an existing subscription to another plan uses the same endpoint in a
different mode, so it gets its own pair of methods with `OriginOrderID` required —
the platform rejects the plan change fields whenever they appear without it.

```go
// API Key entry point: send the customer to the returned URL yourself.
session, err := client.Checkout.CreatePlanChangeSession(ctx, pancake.CreatePlanChangeSessionParams{
    OriginOrderID:      "ORD_...",             // the subscription being changed (required)
    ProductID:          "PROD_target_plan",    // the plan to switch to
    Currency:           "USD",
    ChangeTiming:       pancake.Ptr(pancake.ChangeTimingImmediate), // omit to let the platform derive it
    ChangeCreditAmount: pancake.Ptr("8.00"),   // "credit this much" — or ChangeAmount, never both
})
// session.CheckoutURL = "https://pancake.waffo.ai/store/{slug}/change/{sessionId}"

// Authenticated entry point: the token is appended so the customer lands on the
// confirmation page already signed in.
res, err := client.Checkout.Authenticated.CreatePlanChange(ctx, pancake.AuthenticatedPlanChangeParams{
    CreatePlanChangeSessionParams: pancake.CreatePlanChangeSessionParams{
        OriginOrderID: "ORD_...",
        ProductID:     "PROD_target_plan",
        Currency:      "USD",
    },
    BuyerIdentity: "user-123",
})
```

- `ChangeAmount` sets what you charge for this period, `ChangeCreditAmount` how
  much you credit against it. Same unit and tax basis, opposite meaning — they are
  mutually exclusive and sending both is rejected with a 400.
- `CouponID`, `PromotionCode` and `AllowPromotionCodes` work as on a new purchase; a
  coupon or code replaces the subscription's discount, and without one the current
  discount carries over while it still applies (see
  [Discounts at checkout](#discounts-at-checkout)).
- `ChangeAmount`, `ChangeCreditAmount` and `WithTrial` are honored because these
  calls are signed with your API Key; a customer-session credential has them
  silently dropped.
- `Checkout.Anonymous` has no plan change method — a Store Slug session has no
  subscription to attribute the change to and the platform answers 403.
- To let customers start a change themselves, switch on `SelfServicePlanChange` on
  the product group and call `CreatePlanChangeSession` on their session. That path
  is the only one the switch gates; merchant-issued links ignore it:

```go
_, err = client.SubscriptionProductGroups.Update(ctx, pancake.UpdateSubscriptionProductGroupParams{
    ID:    "d4e5f6a7-b8c9-0d1e-2f3a-4b5c6d7e8f9a",
    Rules: &pancake.GroupRulesInput{SelfServicePlanChange: pancake.Ptr(true)},
})
// Rules merges switch by switch: SharedTrial keeps its stored value.

// Then, on the customer's own session (token from Auth.IssueSessionToken):
session, err := customer.CreatePlanChangeSession(ctx, pancake.CustomerPlanChangeParams{
    OriginOrderID: "ORD_...",
    ProductID:     "PROD_target_plan",
    Currency:      "USD",
})
```

The customer path has three preconditions, each answered with 403: the subscription
belongs to that customer, the target plan is in the **same product group**, and that
group's `SelfServicePlanChange` is on. The merchant-only pricing fields are not part
of `CustomerPlanChangeParams` — the platform drops them on this path without saying so.

### Closing a checkout session

Close a one-page checkout session the customer has not paid — for example when
the item sold out or the customer cancelled on your site. Only sessions whose
`CheckoutVersion` is `"v2"` can be closed: every create method returns
`CheckoutVersion` next to `SessionID` (`"v2"` one-page checkout, `"v1"` legacy;
an empty value means `"v1"`). Pass the `SessionID` returned when the session was
created.

```go
if session.CheckoutVersion == "v2" {
    res, err := client.Checkout.ExpireSession(ctx, pancake.ExpireCheckoutSessionParams{
        CheckoutSessionID: session.SessionID,
    })
    // res.Status == "expired" (also when the session had already expired)
}
```

A successful call only confirms that the session is now `expired`; it does not
guarantee that the pending order has been voided or the discount reservation
released. The session may not have created an order yet; when it has, a one-time
order moves to `canceled` and a subscription order to `closed` — rely on the
order's own status. The `checkout.expired` webhook is delivered asynchronously:
it may arrive after the call returns and is retried on failure. Closing a session
that has already expired returns the same result and sends no second event. A
customer who already had the payment form open may still be charged; that
payment is refunded automatically. The platform refuses with `*pancake.Error`, `Errors[0].Message`
holding the reason: `SESSION_NOT_FOUND` (404 — not yours, other environment, or a
legacy session), `SESSION_COMPLETED` / `SESSION_FALLEN_BACK` (409 — paid, or moved
to the legacy checkout), `SYNC_IN_PROGRESS` / `VERSION_CONFLICT` (409 — retry),
`PAYMENT_IN_FLIGHT` (409 — wait for `checkout.completed` or retry later),
`PSP_INQUIRY_FAILED` (502 — nothing changed, retry).

## Webhook Verification

> Use the **raw** request body. Parsing and re-serializing breaks the
> signature.

### Standalone function

```go
import "io"

func webhookHandler(w http.ResponseWriter, r *http.Request) {
    body, _ := io.ReadAll(r.Body)
    sig := r.Header.Get("X-Waffo-Signature")

    event, err := pancake.VerifyWebhook(string(body), sig, nil)
    if err != nil {
        http.Error(w, "Invalid signature", http.StatusUnauthorized)
        return
    }
    w.WriteHeader(http.StatusOK)

    switch pancake.WebhookEventType(event.EventType) {
    case pancake.WebhookEventTypeOrderCompleted:
        var data pancake.WebhookEventData
        _ = json.Unmarshal(event.Data, &data)
        fmt.Println("Order completed for", data.BuyerEmail)
    case pancake.WebhookEventTypeCheckoutCompleted, pancake.WebhookEventTypeCheckoutExpired:
        // checkout.* events carry a checkout session, not an order.
        var data pancake.WebhookCheckoutSessionData
        _ = json.Unmarshal(event.Data, &data)
        fmt.Println("Checkout session", data.SessionID, data.Status)
    }
}
```

### Typed verification

```go
event, err := pancake.VerifyWebhookTyped[pancake.WebhookEventData](
    string(body),
    sig,
    &pancake.VerifyWebhookOptions{Environment: pancake.EnvironmentProd},
)
// event.Data is pancake.WebhookEventData (struct, not raw bytes)
// refund.* events carry both event.Data.OrderMerchantExternalID and
// event.Data.RefundTicketMerchantExternalID — see Business-Side Identifiers below.
```

Order, subscription, refund and chargeback events use `WebhookEventData`. Store, checkout session and dispute events have their own data types — `WebhookStoreDomainChangedData`, `WebhookStoreDomainUnboundData`, `WebhookCheckoutSessionData` and `WebhookDisputeEventData`:

```go
event, err := pancake.VerifyWebhookTyped[pancake.WebhookDisputeEventData](string(body), sig, nil)
if err == nil && pancake.WebhookEventType(event.EventType) == pancake.WebhookEventTypeDisputeCreated {
    d := event.Data.Dispute // customer complaint from the portal or WeChat Pay
    fmt.Println("Complaint", d.DisputeID, "from", d.Source)
}
```

### Client-instance method

```go
client, _ := pancake.New(pancake.Config{
    MerchantID: "MER_...",
    PrivateKey: privateKey,
    WebhookPublicKey: pancake.WebhookPublicKeys{
        Test: os.Getenv("WAFFO_TEST_PUB_KEY"),
        Prod: os.Getenv("WAFFO_PROD_PUB_KEY"),
    },
})
event, err := client.Webhooks.Verify(string(body), sig, nil)
```

### Public key resolution chain

For each environment, public keys are resolved in priority order:

1. `VerifyWebhookOptions.PublicKey` — per-call override
2. `Config.WebhookPublicKey` (`Shared` first, then per-env)
3. `WAFFO_WEBHOOK_TEST_PUBLIC_KEY` / `WAFFO_WEBHOOK_PROD_PUBLIC_KEY` env var
4. `WAFFO_WEBHOOK_PUBLIC_KEY` env var
5. Built-in hardcoded PEM key

Replay protection: timestamps older than 45 minutes or more than 1 minute ahead
are rejected. The past-facing window covers the full delivery retry schedule —
the timestamp is stamped before the first attempt and retries reuse it. Set
`VerifyWebhookOptions.ToleranceMS` to a negative value to disable.

## Customer Self-Service

```go
// Issue a session token on your backend.
tok, err := client.Auth.IssueSessionToken(ctx, pancake.IssueSessionTokenParams{
    StoreID:       pancake.Ptr("STO_..."),
    BuyerIdentity: "user-123",
})

// Hand off to the customer session. The environment comes from Config.Environment;
// use CustomerWithEnvironment to override it per session.
customer := client.Customer(tok.Token)

// Cancel a subscription.
res, err := customer.CancelSubscription(ctx, pancake.CancelSubscriptionParams{
    OrderID: "ORD_...",
})

// Submit a refund request.
refund, err := customer.CreateRefundTicket(ctx, pancake.CreateRefundTicketParams{
    PaymentID: "PAY_...",
    Reason:    "Product not as described",
    RequestedAmount: pancake.RequestedAmount{
        Amount:   "29.00",
        Currency: "USD",
    },
    RefundTicketMerchantExternalID: pancake.Ptr("REF-2026-00012"), // optional, see Business-Side Identifiers below
})
```

The token is scoped to the issuing store and customer identity. TTL is 5
minutes and auto-refreshes on each call.

## Customer Portal (SSO)

Send a customer who is signed in to **your** site straight into your store's
Pancake customer portal — orders, subscriptions and payments — without the
portal's email verification step.

```go
func portalHandler(w http.ResponseWriter, r *http.Request) {
    user, ok := requireSignedInUser(r) // your session, not request parameters
    if !ok {
        http.Redirect(w, r, "/login", http.StatusFound)
        return
    }
    link, err := client.Auth.CreateCustomerPortalLink(r.Context(), pancake.CreateCustomerPortalLinkParams{
        StoreID:       "STO_xxx",
        BuyerIdentity: user.ID, // same value you pass to Checkout.Authenticated.Create
    })
    if err != nil {
        http.Error(w, "portal unavailable", http.StatusBadGateway)
        return
    }
    w.Header().Set("Cache-Control", "no-store")
    w.Header().Set("Referrer-Policy", "no-referrer")
    http.Redirect(w, r, link.PortalURL, http.StatusFound)
}
```

- `PortalURL` already carries the session token as a URL fragment (`#token=...`),
  like `CheckoutURL` from authenticated checkout. It is a bearer credential:
  create it per request, redirect right away, and never log or cache it.
- **Take `BuyerIdentity` and `StoreID` from your own authenticated session**,
  never from query strings, form fields or headers the browser controls. Anyone
  who can choose `BuyerIdentity` can open that customer's portal.
- The portal environment follows the API Key: a test key opens the test portal,
  a prod key the prod portal. There is no environment parameter.
- The link expires at `ExpiresAt`. When the portal session ends, the customer
  returns to your site and your backend creates a new link.

## Business-Side Identifiers

Attach your own internal references to a checkout or a refund ticket so cross-system reconciliation does not require Waffo IDs. Two flat keys, both optional (max 128 chars):

| Field | Attach at | Inherited by |
|-------|-----------|--------------|
| `OrderMerchantExternalID` | `Checkout.{Authenticated,Anonymous}.Create` | `Order`, `Payment` (incl. subscription renewals), `Refund` |
| `RefundTicketMerchantExternalID` | `Customer.CreateRefundTicket` | `RefundTicket`, `Refund` |

The JSON key (`orderMerchantExternalId` / `refundTicketMerchantExternalId`) is the same at every layer it surfaces: REST request body, response entity, webhook payload (`data.orderMerchantExternalId` / `data.refundTicketMerchantExternalId`), and every GraphQL type that carries the value. A `refund.*` webhook event carries **both** keys (order key inherited from the originating order). Query by either key via GraphQL filters — see the [GraphQL Guide](docs/graphql-guide.md).

## GraphQL

Both raw and typed access are supported. The raw form is useful for one-off
queries; the typed form is type-safe.

```go
// Raw — Data is json.RawMessage; unmarshal into your own struct.
resp, err := client.GraphQL.Query(ctx, pancake.GraphQLParams{
    Query: `query { stores { id name status } }`,
})

var data struct {
    Stores []pancake.Store `json:"stores"`
}
_ = json.Unmarshal(resp.Data, &data)

// Typed — Data is your struct.
type StoresQuery struct {
    Stores []pancake.Store `json:"stores"`
}
typed, err := pancake.GraphQLQuery[StoresQuery](ctx, client, pancake.GraphQLParams{
    Query: `query { stores { id name status } }`,
})
fmt.Println(typed.Data.Stores[0].Name)
```

For customer-scoped queries, use `customer.GraphQL.Query` or
`pancake.CustomerGraphQLQuery[T]`.

```go
// Look up by your business-side identifier (see Business-Side Identifiers above)
type PaymentsByRef struct {
    Payments []struct {
        ID                      string  `json:"id"`
        OrderID                 string  `json:"orderId"`
        Status                  string  `json:"status"`
        OrderMerchantExternalID *string `json:"orderMerchantExternalId"`
    } `json:"payments"`
}
res, _ := pancake.GraphQLQuery[PaymentsByRef](ctx, client, pancake.GraphQLParams{
    Query: `query ($ref: String!) {
        payments(filter: { orderMerchantExternalId: { eq: $ref } }) {
            id orderId status orderMerchantExternalId
        }
    }`,
    Variables: map[string]any{"ref": "ORDER-2026-00891"},
})
```

## Warnings (Migration Notices)

Every successful REST action and GraphQL query may carry a `Warnings` slice alongside the data. Warnings describe non-fatal advisories the server wants you to act on — typically deprecated parameters, fields scheduled for removal, or new APIs you should switch to. Each `Notice` carries `Message` (human-readable), `Layer` (which service produced it), and `AIHint` (a structured migration instruction aimed at LLM consumers).

```go
// REST action — warnings sit on the typed Result struct
res, err := client.Stores.Update(ctx, pancake.UpdateStoreParams{
    ID: "STO_xxx",
    // ... may carry deprecated fields the server warns about
})
if err != nil { /* handle */ }
for _, w := range res.Warnings {
    log.Printf("[%s] %s — %s", w.Layer, w.Message, w.AIHint)
    // e.g. Layer=store, AIHint="Switch to client.Webhooks.Add / Update / Remove"
}

// GraphQL — warnings sit on the envelope alongside Data and Errors
resp, _ := client.GraphQL.Query(ctx, pancake.GraphQLParams{
    Query: `query { stores { id } }`,
})
for _, w := range resp.Warnings {
    log.Printf("%s — %s", w.Message, w.AIHint)
}
```

**LLM/agent consumers**: always inspect `AIHint` on every warning — it is the canonical migration instruction (Go module path, version, method name, endpoint path) the platform team intends for you to follow when the underlying API evolves.

## Programmatic Store, Product, and Webhook Management

```go
// Stores
storeRes, _ := client.Stores.Create(ctx, pancake.CreateStoreParams{Name: "My Store"})

// Products
prodRes, _ := client.OnetimeProducts.Create(ctx, pancake.CreateOnetimeProductParams{
    StoreID: storeRes.Store.ID,
    Name:    "E-Book",
    Prices: pancake.Prices{
        "USD": {Amount: "29.00", TaxCategory: pancake.TaxCategoryDigitalGoods},
    },
})
_, _ = client.OnetimeProducts.Publish(ctx, pancake.PublishOnetimeProductParams{ID: prodRes.Product.ID})

// Subscription products
subRes, _ := client.SubscriptionProducts.Create(ctx, pancake.CreateSubscriptionProductParams{
    StoreID:       storeRes.Store.ID,
    Name:          "Pro Plan",
    BillingPeriod: pancake.BillingPeriodMonthly,
    Prices: pancake.Prices{
        "USD": {Amount: "9.99", TaxCategory: pancake.TaxCategorySaaS},
    },
})

// Webhooks
_, _ = client.Webhooks.Add(ctx, pancake.AddWebhookParams{
    StoreID:  storeRes.Store.ID,
    Channel:  pancake.WebhookChannelHTTP,
    URL:      "https://example.com/webhooks",
    Events:   []pancake.WebhookEventType{pancake.WebhookEventTypeOrderCompleted},
    TestMode: false,
})
```

To list configured webhooks, query GraphQL `Store.storeWebhooks` via
`client.GraphQL.Query`.

### Coupons & Promotion Codes

A coupon defines the discount and has its own `Code` (random when nil) that buyers can type; its only limits are `RedeemBy` and `MaxRedemptions`. Promotion codes carry buyer restrictions (emails, per-buyer limit, minimum amount): create them together with the coupon (`PromotionCodes`, up to 20) or later with `client.PromotionCodes`. A coupon applied with `CouponID` needs no code. Deactivation is permanent and releases the codes for reuse. Read coupons with `client.GraphQL.Query` (`coupons`, `coupon`, `promotionCodes`).

```go
couponRes, err := client.Coupons.Create(ctx, pancake.CreateCouponParams{
    StoreID:           "STO_xxx",
    Name:              "Black Friday 20% off",
    Discount:          pancake.CouponDiscount{Type: pancake.CouponDiscountTypePercentage, PercentOff: pancake.Ptr(20.0)},
    Duration:          pancake.Ptr(pancake.CouponDurationRepeating),
    DurationInPeriods: pancake.Ptr(3),
    Code:              pancake.Ptr("BF2026"),
    PromotionCodes: []pancake.CreateCouponPromotionCodeParams{{
        Code:         pancake.Ptr("BF-NEW"),
        Restrictions: &pancake.PromotionCodeRestrictions{PerCustomerLimit: pancake.Ptr(1)},
    }},
}, pancake.WithIdempotencyKey("coupon-bf2026"))
if err != nil {
    return err
}

// 1-500 random single-use codes; always retry with the same idempotency key
batch, err := client.PromotionCodes.Generate(ctx, pancake.GeneratePromotionCodesParams{
    CouponID:     couponRes.Coupon.ID,
    Count:        100,
    Prefix:       pancake.Ptr("KOL-"),
    Restrictions: &pancake.PromotionCodeRestrictions{MaxRedemptions: pancake.Ptr(1)},
}, pancake.WithIdempotencyKey("kol-batch-2026-11"))
if err != nil {
    return err
}
fmt.Println(batch.BatchID, len(batch.PromotionCodes))

if _, err := client.Coupons.Deactivate(ctx, pancake.DeactivateCouponParams{ID: couponRes.Coupon.ID}); err != nil {
    return err
}
```

## Content Safety

Scan a user's prompt for content-safety compliance before AIGC generation — continue only when `Action` is `pancake.ScanActionAllow`. The check is stateless (prompt text is never stored); it fails closed to `pancake.ScanActionReview` if the safety service is briefly unavailable.

```go
verdict, _ := client.ContentSafety.ScanPrompt(ctx, pancake.ScanPromptParams{
    Prompt: "a cat riding a bike",
})
if verdict.Action != pancake.ScanActionAllow {
    // do not generate — verdict.Action is "review" or "block"
}
```

## Idempotency

**No idempotency key is sent unless you ask for one.** The SDK does not derive keys, so a write that times out and gets retried executes a second time unless you supplied a key on the first attempt.

Pass `WithIdempotencyKey` as a trailing option on any write:

```go
res, err := client.Stores.Create(ctx, pancake.CreateStoreParams{Name: "My Store"},
    pancake.WithIdempotencyKey("MER_store-create-"+requestID))
```

What the platform does with it:

| Situation | Result |
| --------- | ------ |
| First request with this key | Executes; the 2xx response is cached for **24 hours** |
| Same key again, original finished | The cached response is returned, nothing re-executes |
| Same key again, original still in flight | **409 Conflict** |
| Original finished non-2xx | The key is free; the same key can be retried |
| No key at all | Nothing is deduplicated |

**Uniqueness is yours to guarantee.** At most 256 characters of letters, numbers, hyphens and underscores; a malformed key is rejected by the gateway with a 400. Use one key per logical operation, and never reuse a key across two different calls — the second would replay the first one's response.

A key passed to `Checkout.Authenticated.Create` / `.CreatePlanChange` applies to the `create-session` call only: one key cannot address two endpoints, and re-issuing a session token is harmless.

GraphQL queries take no options: they are reads, and a cached replay would serve stale data.

## Error Handling

```go
import "errors"

if _, err := client.Stores.Create(ctx, pancake.CreateStoreParams{Name: ""}); err != nil {
    var perr *pancake.Error
    if errors.As(err, &perr) {
        fmt.Println(perr.Status)            // 400
        fmt.Println(perr.Errors[0].Message) // "name cannot be empty"
        fmt.Println(perr.Errors[0].Layer)   // pancake.ErrorLayerSDK
    }
}
```

Client-side validation failures use `Layer: ErrorLayerSDK` so they can be
distinguished from server-returned errors.

## Resource Reference

| Field                                | Methods                                                                                                                                  |
| ------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------- |
| `client.Auth`                        | `IssueSessionToken`, `CreateCustomerPortalLink`                                                                                          |
| `client.Stores`                      | `Create`, `Update`, `Delete`                                                                                                             |
| `client.StoreMerchants`              | `Add`, `Remove`, `UpdateRole` (coming soon — endpoints return 501)                                                                       |
| `client.OnetimeProducts`             | `Create`, `Update`, `Publish`, `UpdateStatus`                                                                                            |
| `client.SubscriptionProducts`        | `Create`, `Update`, `Publish`, `UpdateStatus`                                                                                            |
| `client.SubscriptionProductGroups`   | `Create`, `Update`, `Delete`, `Publish`                                                                                                  |
| `client.Benefits`                    | `Create`, `Update`, `Activate`, `Deactivate`, `SetProduct`                                                                                     |
| `client.Coupons`                     | `Create`, `Update`, `Deactivate`                                                                                                         |
| `client.PromotionCodes`              | `Create`, `Generate`, `Deactivate`                                                                                                       |
| `client.Orders`                      | `CancelSubscription`                                                                                                                     |
| `client.Checkout`                    | `CreateSession`, `CreatePlanChangeSession`, `ExpireSession`, `Anonymous.Create`, `Authenticated.Create`, `Authenticated.CreatePlanChange` |
| `client.GraphQL`                     | `Query` (also `pancake.GraphQLQuery[T]`)                                                                                                 |
| `client.Webhooks`                    | `Add`, `Update`, `Remove`, `Verify` (also `pancake.VerifyWebhook` / `pancake.VerifyWebhookTyped[T]`)                                     |
| `client.ContentSafety`               | `ScanPrompt` (AIGC prompt content-safety scan)                                                                                           |
| `client.Customer(token)` / `client.CustomerWithEnvironment(token, env)` | `CancelSubscription`, `CancelOnetimeOrder`, `ReactivateSubscription`, `CreateRefundTicket`, `ResubmitRefundTicket`, `CreatePlanChangeSession`, `GraphQL.Query`      |

### Product benefits

Use `client.Benefits` to manage post-payment links and instructions. To bind an existing benefit, pass a pointer to its ID. To remove the binding, pass `nil` in the same field.

```go
func bindGuide(ctx context.Context, client *pancake.Client, storeID, productID, benefitID string) error {
    _, err := client.Benefits.SetProduct(ctx, pancake.SetProductBenefitParams{
        StoreID: storeID, ProductID: productID, BenefitID: &benefitID,
    })
    return err
}

func unbindGuide(ctx context.Context, client *pancake.Client, storeID, productID string) error {
    _, err := client.Benefits.SetProduct(ctx, pancake.SetProductBenefitParams{
        StoreID: storeID, ProductID: productID, BenefitID: nil,
    })
    return err
}
```

When content is delivered, `WebhookEventData.Benefits` contains the buyer-facing title, description and links for `order.completed` and `subscription.activated`. The slice is nil when the field is absent.

## Optional fields

| TypeScript signature             | Go representation                                                       |
| -------------------------------- | ----------------------------------------------------------------------- |
| `description?: string`           | `Description *string \`json:"description,omitempty"\``                  |
| `logo?: string \| null`          | `Logo *pancake.Nullable[string] \`json:"logo,omitempty"\``              |
| `prices: Record<string, ...>`    | `Prices pancake.Prices`                                                 |

Helpers: `pancake.Ptr(v)`, `pancake.NullValuePtr(v)`, `pancake.ExplicitNullPtr[T]()`.

## Development

```bash
go test ./...
go test -race -cover ./...
go vet ./...
golangci-lint run
```

See `examples/` for runnable sample programs.

## License

MIT

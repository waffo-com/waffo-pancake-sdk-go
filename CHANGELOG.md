# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project adheres
to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.22.0] — 2026-12-29

Merchants can get the invoice of a payment, including a PDF download link, from their server, and payment webhooks carry the invoice number and page link. Matches `@waffo/pancake-ts@0.31.0`.

### Added

- **`Invoices.CreateDownloadLink(ctx, CreateInvoiceDownloadLinkParams{PaymentID})`** — gets the invoice of a successful payment (`POST /v1/actions/invoice/create-download-link`). Returns `*CreateInvoiceDownloadLinkResult`: `PaymentID`, `InvoiceNumber`, `DownloadURL` (PDF, no sign-in needed, valid for 1 hour), `ExpiresAt`, `InvoiceURL` (invoice page, does not expire), `BillingDetail` (`InvoiceBillingDetail`: `Name`, `BusinessName`, `TaxID`, `Country`, `City`, `State`, `Postcode`, each nil when not filled in), `RevisedAt` (nil when the billing details were never changed after payment) and `BuyerEmail`. Each call renders the PDF with the current billing details. Refusals return `*Error`: 403 (payment in the other environment), 404 (`Payment not found`), 409 (`No invoice available for this payment`), 503 (temporarily unavailable, retry). An idempotency key has no effect on this endpoint, so the method takes no `RequestOption`.
- **`WebhookEventData.InvoiceNumber` / `InvoiceURL`** (`*string`) — invoice number and invoice page link on `order.completed` and `subscription.payment_succeeded`. Nil when the number was not available as the event was sent, and on events sent before the fields were introduced.

### Changed

- **Source compatibility:** adding `InvoiceNumber` and `InvoiceURL` changes the field count of `WebhookEventData`. Callers using unkeyed struct literals must switch to keyed fields before upgrading.

### Documentation

- `SubscriptionProductGroups` Update, Delete and Publish examples now pass the group ID as a raw UUID. They previously showed a `spg_xxx` placeholder, a format the API rejects.

## [0.21.0] — 2026-12-03

`WebhookEventType` now lists every event type a webhook can subscribe to: chargeback, store domain and customer complaint (dispute) events join the existing ones, each with a typed data shape for `VerifyWebhookTyped`. Signature verification is unchanged. Matches `@waffo/pancake-ts@0.30.0`.

### Added

- **`WebhookEventType` constants** — `WebhookEventTypeChargebackFiled` (`chargeback.filed`), `WebhookEventTypeChargebackUpdated` (`chargeback.updated`), `WebhookEventTypeStoreDomainChanged` (`store.domain_changed`), `WebhookEventTypeStoreDomainUnbound` (`store.domain_unbound`), `WebhookEventTypeDisputeCreated` (`dispute.created`), `WebhookEventTypeDisputeUpdated` (`dispute.updated`), `WebhookEventTypeDisputeMessageReceived` (`dispute.message_received`). With the checkout events added in 0.20.0, the constants now match the 23 event types a webhook can subscribe to, usable in `AddWebhookParams.Events` / `UpdateWebhookParams.Events`.
- **`WebhookEventData.Chargeback`** (`*WebhookChargeback`) — the chargeback case on `chargeback.*` events: `ChargebackID`, `PSPChargebackID`, `LifeCycle`, `Status`, `PreviousStatus` (only on `chargeback.updated`), `DisputedAmount`, `Currency`, `ChargebackFee`, `FeeCurrency`, `Deadline`. The rest of the data carries the common order and payment fields of the disputed payment; the payment-event-only amount fields `ChargedAmount` and `ListPrice` are not included.
- **`WebhookStoreDomainChangedData`** / **`WebhookStoreDomainUnboundData`** — data of `store.domain_changed` (`StoreID`, `StoreName`, `OldDomain`, `NewDomain`, `EffectiveAt`) and `store.domain_unbound` (`StoreID`, `Domain`, `UnboundAt`, `Method`).
- **`WebhookDisputeEventData`** (`Dispute WebhookDispute`) — data of the three `dispute.*` events. `WebhookDispute` carries `DisputeID` (`DSP_xxx`), `Source` (`"portal"` / `"wechat"`), `Status`, `PreviousStatus` (only on `dispute.updated`), `Escalated`, `Category`, `Reason`, `Description`, `RespondBy`, `PaymentID`, `OrderID`, `BuyerEmail` (nil for WeChat Pay complaints), `Amount` (display string), `Currency`, `PSPDisputeID`, and on `dispute.message_received` a `Message` (`*WebhookDisputeMessage`: `MessageID` (`DMSG_xxx`), `AuthorType` (`"buyer"` / `"channel"`), `Body`, `AttachmentCount`, `CreatedAt`).

### Changed

- **Source compatibility:** adding `Chargeback` changes the field count of `WebhookEventData`. Callers using unkeyed struct literals must switch to keyed fields before upgrading.

### Documentation

- **Webhook deduplication** — deduplicate on `EventType` + `EventID`. `WebhookEvent.ID` is the ID of the entity the event is about and repeats across events (every `dispute.*` event of one complaint carries the complaint ID), so it is not a deduplication key on its own.

## [0.20.0] — 2026-12-02

Webhook payment data now exposes the payment timestamp, webhooks gain the checkout session events of the one-page checkout, and an unpaid one-page checkout session can be closed. Matches the webhook and checkout types of `@waffo/pancake-ts@0.29.0`; its GraphQL `extensions.code` is not ported yet.

### Added

- **`WebhookEventTypeCheckoutCompleted` / `WebhookEventTypeCheckoutExpired`** (`checkout.completed` / `checkout.expired`) — webhook events of the one-page checkout, sent once when a checkout session completes (the one-time order was paid or the subscription was activated) or expires without completing. They are sent in addition to the existing order and subscription events; a session moved back to the legacy checkout sends neither.
- **`WebhookCheckoutSessionData`** — the payload of the two events: `SessionID` (`cs_` + UUID, also the envelope `ID` / `EventID`), `Status`, and `OrderID` (`*string`, nil when the session expired before an order was created). Product, amount, customer and metadata are not included; on completion `order.completed` / `subscription.activated` carry the full order details. Decode it with `VerifyWebhookTyped[WebhookCheckoutSessionData]` or `json.Unmarshal(event.Data, ...)`.
- **`Checkout.ExpireSession(ctx, ExpireCheckoutSessionParams{CheckoutSessionID})`** — closes a one-page checkout session the customer has not paid (`POST /v1/actions/checkout/session/expire`): a successful result confirms that the session is now `expired` but does not guarantee that its pending order was voided or its discount reservation released — the session may have no order yet; an existing one-time order moves to `canceled` and a subscription order to `closed`, so rely on the order's own status. `checkout.expired` is delivered asynchronously, may arrive after the call returns, and is retried on failure. Returns `*ExpireCheckoutSessionResult` (`CheckoutSessionID`, `Status` = `"expired"`), also for a session that had already expired, without sending the event again. A customer who already had the payment form open may still be charged; that payment is refunded automatically. Refusals return `*Error` with the reason in `Errors[0].Message`: `SESSION_NOT_FOUND` (404), `SESSION_COMPLETED` / `SESSION_FALLEN_BACK` / `SYNC_IN_PROGRESS` / `VERSION_CONFLICT` / `PAYMENT_IN_FLIGHT` (409), `PSP_INQUIRY_FAILED` (502).
- **`CheckoutVersion` on `CheckoutSessionResult` and `AuthenticatedCheckoutResult`** — `"v1"` / `"v2"` returned by `Checkout.CreateSession`, `Anonymous.Create`, `Authenticated.Create` and the plan-change methods: `"v2"` is the one-page checkout (the only kind `ExpireSession` can close), `"v1"` the legacy checkout; plan-change sessions are always `"v1"`. Platform versions before the one-page checkout do not send it — treat an empty value as `"v1"`.
- **`WebhookEventData.PaymentTimestamp`** (`*string`) — optional time Waffo recorded the associated payment (ISO 8601 UTC with milliseconds), present whenever `PaymentDate` is; `PaymentDate` is its UTC date part. On `refund.*` events it refers to the refunded payment.

### Changed

- **Source compatibility:** adding `PaymentTimestamp` changes the field count of `WebhookEventData`. Callers using unkeyed struct literals must switch to keyed fields before upgrading.

## [0.19.0] — 2026-11-04

Webhook payment data now exposes the wallet or card brand. Matches `@waffo/pancake-ts@0.28.0`.

### Added

- **`WebhookEventData.PaymentMethodBrand`** (`*string`) — optional wallet or card brand from the associated payment, independent of `PaymentMethod`; existing payloads without it remain supported.

### Changed

- **Source compatibility:** adding `PaymentMethodBrand` changes the field count of `WebhookEventData`. Callers using unkeyed struct literals must switch to keyed fields before upgrading.

### Deprecated

- **`CheckoutThemeSettings.CheckoutLogo`** — always nil. The platform ignores any value sent in `CheckoutSettings.Light` / `CheckoutSettings.Dark` (a non-nil value adds a `Warnings` entry to the `Stores.Update` response), and the checkout page shows the store's top-level `Logo`. Set the logo with `UpdateStoreParams.Logo`.

### Documentation

- Correct GraphQL examples to use `String!` for IDs and select the nested fields of `prices`.
- **`UpdateStoreParams.Logo` / `Store.Logo`** — doc comments and `docs/api-reference.md` state the accepted values: an http(s) URL (stored as-is) or a base64 image data URI (`data:image/<type>;base64,...`, at most 3 MB decoded; PNG, JPEG, WebP, GIF, SVG or ICO). A data URI is uploaded to the CDN and the store returns a URL such as `https://media.waffo.ai/stores/{STO_xxx}/logo/{sha256}.{ext}`.
- **`MediaItem.URL` / `MediaItem.Thumbnail`** — doc comments state the same accepted values for product media on create / update; data URIs come back as `https://media.waffo.ai/stores/{STO_xxx}/product/{sha256}.{ext}` URLs.

## [0.18.0] — 2026-10-28

Merchants can create and manage coupons and promotion codes from their server, and apply them to checkout sessions for one-time products, new subscriptions and plan changes.

### Added

- **`Client.Coupons`** — `Create`, `Update` (rename only), `Deactivate` (permanent). `Create` takes an optional `Code` (the coupon's own code buyers can enter, random when nil) and up to 20 `PromotionCodes` (`{ Code, Restrictions }`, random code when `Code` is nil), returned in `Coupon.Code` and `Coupon.PromotionCodes` (`*CreateCouponResult`); `CouponID` applies a coupon without a code. A coupon only limits redemptions by `RedeemBy` and `MaxRedemptions`; buyer restrictions (`CustomerEmails`, `PerCustomerLimit`, `MinimumAmount`) are set per promotion code. First-time-buyer and per-day restrictions are not supported by the API yet: a request whose `restrictions` carries `firstTimeOnly` or `dailyRedemptionLimit` (any value, including `null` / `false`) returns 400, so the SDK does not offer them.
- **`Client.PromotionCodes`** — `Create` (code optional, generated when nil; 409 when the coupon is not `active` or has expired), `Generate` (1–500 random codes; retry with the same idempotency key), `Deactivate` (permanent; the code is released for reuse).
- Types `CouponDetail`, `CreatedCouponDetail`, `CouponDiscount`, `CreateCouponParams`, `CreateCouponPromotionCodeParams`, `CreateCouponResult`, `UpdateCouponParams`, `DeactivateCouponParams`, `CouponResult`, `PromotionCodeDetail`, `PromotionCodeRestrictions`, `PromotionCodeRestrictionsDetail`, `CreatePromotionCodeParams`, `GeneratePromotionCodesParams`, `DeactivatePromotionCodeParams`, `PromotionCodeResult`, `GeneratePromotionCodesResult`; enums `CouponStatus` (`active` / `inactive` / `failed` — creation either succeeds or fails with 502 and releases the code, there is no pending state), `CouponDiscountType`, `CouponDuration`, `PromotionCodeStatus`.
- Local validation of `CPN_` / `PMC_` IDs, of the code format (3–32 letters, digits or `-`, checked after trimming surrounding whitespace, as the platform does), of `PromotionCodes` (at most 20, no duplicate codes, none repeating the coupon's `Code`), of `Duration`, and that fixed amounts are greater than 0.
- **`CreateCheckoutSessionParams.CouponID` (`*string`)** — apply a coupon (`CPN_xxx`) to the session; the discount is locked and the customer cannot change or remove it; the customer sees the discount but not a code, even when the coupon has its own code (prefill `PromotionCode` to show one). Also available on `AnonymousCheckoutParams` and `AuthenticatedCheckoutParams`. Works for one-time products and new subscriptions; the platform answers 409 for a coupon that is not usable in this store, environment, product or currency. On a subscription the coupon's `Duration` sets how many billing periods are discounted (`once` / `repeating` / `forever`, ending at the coupon's `RedeemBy`): a free trial uses no discount and it starts with the first paid period, a paid trial is discounted and counts as the first period. The use is counted when the first discounted charge succeeds.
- **`CreateCheckoutSessionParams.AllowPromotionCodes` (`*bool`)** — show a code entry field on the checkout page. The platform defaults it to `false` for API Key sessions.
- **`CreateCheckoutSessionParams.PromotionCode` (`*string`)** — prefill a promotion code (the code string, case-insensitive) on the checkout page; merchant credentials only. With `AllowPromotionCodes` true the customer can replace it with another code or remove it; left nil (or false) the code is locked. The platform answers 409 for a code that cannot be used in this store, environment, product or currency. Also available on `AnonymousCheckoutParams` and `AuthenticatedCheckoutParams`.
- **`CreatePlanChangeSessionParams.CouponID` / `PromotionCode` / `AllowPromotionCodes`** — the same three discount fields on `Checkout.CreatePlanChangeSession` and `Checkout.Authenticated.CreatePlanChange` (embedded in `AuthenticatedPlanChangeParams`). A coupon or code replaces the subscription's current discount and counts its periods from the new subscription's first charge above zero; without one, the current discount carries over to the new plan with the periods already used, unless it has no periods left, its coupon's `RedeemBy` is within 60 seconds, or the coupon is deactivated — then the new plan is charged the full price. See [Discounts](https://docs.waffo.ai/guides/discounts#plan-changes).
- Local validation: `CouponID` must be a `CPN_` Short ID, `PromotionCode` must not be empty or whitespace only, and `CouponID` together with `PromotionCode` or `AllowPromotionCodes` (either value) returns `*Error` (400, `ErrorLayerSDK`) before the request is sent — the platform rejects these combinations with a 400. Applies to every checkout and plan change method.
- **`WebhookAmountBreakdown.ListTotal` / `DiscountAmount` (`*string`)** — the price before the discount and the discount, both tax included, in display format. Set on `ListPrice` (payment events) and `OriginalPayment` (refund events) when the payment was recorded with them; nil for payments recorded before these keys were introduced, and never set on `PlanPrice` — it is always the list price before any discount. With a discount, `Total` and `TaxAmount` in the block are the discounted amounts expected for that payment while `Subtotal` stays the pre-discount amount excluding tax, so read the discount as `ListTotal - DiscountAmount = Total`; without one, `DiscountAmount` is zero and `ListTotal` equals `Total`. Additive only; no existing field in the block changes value.

### Changed

- **`CheckoutResource` type comment corrected.** It said `CreateSession` runs no client-side validation; it already ran the same checks as `Anonymous.Create`, which now include the discount checks above.
- Local max-length checks count UTF-16 code units (the server's JavaScript string length) instead of bytes, so text in non-Latin scripts is no longer rejected early. Coupon names are measured after trimming, as the server does.

## [0.17.0] — 2026-10-10

Customers signed in to a merchant's site can enter the store's customer portal without email verification. Matches `@waffo/pancake-ts@0.26.0`.

### Added

- **`Auth.CreateCustomerPortalLink(ctx, CreateCustomerPortalLinkParams{StoreID, BuyerIdentity}, opts...)`** → `*CustomerPortalLink{PortalURL, ExpiresAt, Warnings}`. Calls `issue-session-token` with `purpose: "portal"` and returns the portal URL with the session token appended as a fragment (`#token=...`), the same convention as `CheckoutURL` from authenticated checkout. The portal environment is the API Key's environment. Returns `*Error` (`ErrorLayerSDK`) when the platform response has no `portalUrl` or no `token`.

### Changed

- **Required string fields reject whitespace-only values.** Every check that rejected `""` with `Missing required field: <field>` (`*Error`, 400, `ErrorLayerSDK`) now also rejects strings that are only whitespace, before any request is sent — e.g. `BuyerIdentity: "  "`, a blank `Name`, `Reason` or GraphQL `Query`. This matches `@waffo/pancake-ts`, which trims before checking. A call that passed such a value and relied on the platform to answer now gets the SDK error instead. Non-blank values are sent unchanged (no trimming).
- `IssueSessionToken` keeps its signature, request body and response.
- **Documentation only — `ExpiresInSeconds` in `docs/api-reference.md`.** The API reference now states the platform's current rule: the default session TTL is 24 hours (it was documented as 45 minutes), and the recommended range is 60 to 604800 seconds (1 minute to 7 days). Out-of-range values are accepted and logged by the platform today and may be rejected by a future platform release; the SDK forwards what you pass, as before.

## [0.16.0] — 2026-09-22

Refund payloads carry what the refunded payment actually collected. Matches `@waffo/pancake-ts@0.25.0`.

### Added

- **`WebhookEventData.OriginalChargedAmount` (`*string`)** — what the payment being refunded actually collected, as reported by the payment channel. Present only on refund events (`refund.succeeded`, `refund.failed`), and **nil** when the channel reported no amount for that payment — never zero-filled. It is the ceiling a refund can reach; `OriginalPayment.Total` next to it is the list price snapshot taken when the order was placed. The two differ when a prorated credit or a zero-amount card check applied to that payment, and refunding up to the list price is then rejected by the channel.

### Changed

- Nothing in the refund payload changes value or shape: `Amount`, `RefundedAmount`, the `OriginalPayment` block and the six deprecated fields are byte-for-byte what they were.

## [0.15.0] — 2026-09-20

Webhook amount fields now say whose amount they are, and the six generic ones are deprecated. Matches `@waffo/pancake-ts@0.24.0`.

### Added

- **`WebhookEventData.ChargedAmount` / `RefundedAmount` (`*string`)** — what this event's transaction actually moved, as reported by the payment channel. `ChargedAmount` appears only on payment events (`order.completed`, `subscription.payment_succeeded`), `RefundedAmount` only on refund events. Either is **nil** when the channel reported no amount — never zero-filled, so a non-nil pointer is itself the signal that the figure is known.
- **`WebhookEventData.ListPrice` / `OriginalPayment` / `PlanPrice` (`*WebhookAmountBreakdown`)** — the object the event's figure refers to: the list price snapshot behind a charge, the original payment behind a refund, the plan price behind a subscription status change. At most one is non-nil on a given event, and each is nil when the underlying snapshot is.
- **`WebhookAmountBreakdown`** — `Total`, `Subtotal`, `TaxAmount`, `TaxRate`, `TaxName`. The struct deliberately does not reuse the name `Amount`.

### Deprecated

- **`WebhookEventData.Amount` / `Total` / `Subtotal` / `TaxAmount` / `TaxRate` / `TaxName`** — one name per three different subjects, depending on the event family. Each now carries a `// Deprecated:` comment pointing at its per-family replacement. They keep being sent, their types do not change, and — except for `Amount` on payment events, below — their values do not change either. Removal is no earlier than 12 months away and ships with the next major version.

### Changed

- **On payment events `Amount` reports the amount actually charged** (equal to `ChargedAmount`), falling back to the list price total when the channel reported no amount. This is a value change for the minority of charges where a prorated credit or a zero-amount card check makes the charge differ from the list price; every other event family's `Amount` is untouched. The effective date is in the webhook API reference — a payload produced before it still carries the list price.

## [0.14.0] — 2026-09-20

Plan changes can now be started from the SDK, and product groups expose the switch that lets customers start one themselves. **The SDK also stops sending idempotency keys on its own** — see the BREAKING entries under Changed before upgrading. Matches `@waffo/pancake-ts@0.23.0`.

### Added

- **`Checkout.CreatePlanChangeSession(ctx, params)`** — issues a link that changes an existing subscription to another plan. It hits the same `create-session` endpoint as a new purchase, in the mode selected by `OriginOrderID`, and returns a `CheckoutURL` pointing at the change confirmation page (`…/store/{slug}/change/{sessionId}`). `ChangeAmount` (charge this much) and `ChangeCreditAmount` (credit this much) are two ways to price the same change, mutually exclusive and rejected together with a 400; they and `WithTrial` are merchant-credential only. The mode rules are not enforced client-side — the SDK forwards what you pass.
- **`Checkout.Authenticated.CreatePlanChange(ctx, params)`** — the authenticated form: same `BuyerIdentity` split as `Authenticated.Create`, with the issued token appended to the confirmation URL as `#token=...`.
- **`CreatePlanChangeSessionParams` / `AuthenticatedPlanChangeParams`** — plan change params with **`OriginOrderID` required**. `CreateCheckoutSessionParams` (and therefore the `AnonymousCheckoutParams` alias) carries no plan change field, and `Checkout.Anonymous` has no plan change method: a Store Slug session is anonymous and the platform answers 403 for it.
- **`ChangeTiming`** (`ChangeTimingImmediate` / `ChangeTimingNextPeriod`) — when the new plan takes effect. Leave it nil and the platform derives the tier from the change direction; the derived tier is not echoed back, so pass it when you need certainty.
- **`CustomerSession.CreatePlanChangeSession(ctx, params)`** — the self-service half: a customer switches one of their own subscriptions to another plan, using their session token. This is the call `SelfServicePlanChange` actually gates. The platform applies three checks here that merchant-issued links never face, each a 403: the subscription is the session customer's, the target plan is in the **same product group**, and that group's switch is on.
- **`CustomerPlanChangeParams`** — deliberately narrower than the merchant struct. A customer-session request carries no merchant id, so the platform silently drops every API-Key-only field; rather than accept and ignore them, the struct omits `ChangeAmount`, `ChangeCreditAmount`, `WithTrial`, `PriceSnapshot`, `ExpiresInSeconds`, `Metadata`, `OrderMerchantExternalID`, `IncludePaymentMethods` and `ExcludePaymentMethods`. What remains: `OriginOrderID`, `ProductID`, `Currency`, `ChangeTiming`, `SuccessURL`, `DarkMode`, `Language`.
- **`GroupRules.SelfServicePlanChange`** — the group-level master switch for customers changing plans within the group from the customer portal. While it is off, `CustomerSession.CreatePlanChangeSession` is rejected with a 403; merchant-issued links are unaffected.

### Changed

- **BREAKING: the SDK no longer sends `X-Idempotency-Key` on its own.** Until now every write carried a key derived as `sha256(merchantID + path + body)` (with a 60-second window on checkout-session calls), which made the gateway deduplicate writes for 24 hours whether you wanted it or not — and made identical calls replay an old response.
  - **What you lose by doing nothing**: writes are no longer deduplicated. A request that times out and is retried executes twice — two stores, two refund tickets, two checkout sessions.
  - **What to do if you want idempotency**: pass the new option, e.g. `client.Stores.Create(ctx, params, pancake.WithIdempotencyKey("MER_store-create-9f2c"))`. Uniqueness is yours to guarantee (≤256 chars of letters, numbers, `-`, `_`; malformed keys are rejected with a 400). Same key within 24h returns the first response; same key while the original is in flight returns 409.
  - **No compensating behavior was added** — no automatic retry, no local dedup, no fallback key.
- **BREAKING: every write method gained a trailing `opts ...RequestOption` parameter**, and the internal `postOptions` (`IdempotencyWindow` / `NoIdempotency`) is gone. Variadic keeps existing call sites compiling — `client.Stores.Create(ctx, params)` is unchanged — while `WithIdempotencyKey` is available where you need it. `GraphQLResource.Query` and `CustomerGraphQLResource.Query` take no options: a key on a read would serve cached data. `CustomerSession`'s methods take the option too, and its transport now sends the header when one is given; the gateway keys off the header, not the credential.
- **`CustomerSession` documents that its writes are not idempotent by default** — the same rule as every other method now that no client derives a key. A retried customer write executes twice unless you pass `WithIdempotencyKey`.
- **The plan change methods validate their input; `Checkout.CreateSession` still does not.** They share a resource type, so the difference is now stated in its GoDoc rather than left implicit. Reasoning: local validation is the SDK-wide default for resource methods (and matches sdk-ts), while `CreateSession` is the single documented escape hatch for full control. The plan change methods are the only entry points to their flow, and every other method taking an `ORD_` id validates its format. What is validated stays purely formal (Short ID shape, currency, amount strings); no mode rule is enforced client-side.
- **BREAKING: `GroupRules` split into an entity type and an input type.** `GroupRules` (returned on a group) keeps plain `bool` fields and gains `SelfServicePlanChange` — the platform always reports a complete set, an unset switch as `false`. Group create / update now take the new `GroupRulesInput`, whose switches are `*bool` to match the platform's field-by-field merge: sending only `SelfServicePlanChange` leaves `SharedTrial` at its stored value. Migration: `Rules: &pancake.GroupRules{SharedTrial: true}` becomes `Rules: &pancake.GroupRulesInput{SharedTrial: pancake.Ptr(true)}`. Reading `group.Rules` is unchanged.
- Feature parity target updated to `@waffo/pancake-ts@0.23.x` (`doc.go` and `README.md` updated with it).

## [0.13.0] — 2026-09-19

Subscription webhooks carry the payment channel's billing period number. Matches `@waffo/pancake-ts@0.22.0`.

### Added

- **`WebhookEventData.PeriodNumber` (`*int`, JSON `periodNumber`)** — which billing period the event refers to, exactly as reported by the payment channel: `1` on the first charge, `N` on the Nth renewal. A failed charge still consumes a period, so it is not a count of successful charges; `0` means the channel authorized the subscription but has not charged it yet. On payment events it is the period of that charge, on refund events the period of the **refunded** charge. Present on the subscription domain events and on `subscription.payment_succeeded`; **nil on one-time orders and their refunds**. Several events in one period share the number, so it is not a deduplication key — use `ID` or `EventID`.

### Changed

- Feature parity target updated to `@waffo/pancake-ts@0.22.x` (`doc.go` and `README.md` still declared `0.20.x`).

## [0.11.0] — 2026-09-02

Subscription period and status now travel on the subscription events only. Matches `@waffo/pancake-ts@0.20.0`.

### Removed

- **BREAKING: `WebhookEventTypeSubscriptionUpdated` (`subscription.updated`)** — the platform has no publisher for it; plan changes are published as `subscription.plan_changed`. Migration: switch the constant to `WebhookEventTypeSubscriptionPlanChanged`. Code that matched on the raw string never fired and can be deleted.
- **BREAKING: `NotificationSettings.NotifySubscriptionUpdated` renamed to `NotifySubscriptionPlanChanged`** (JSON tag `notifySubscriptionPlanChanged`) — the old key was never accepted by `update-store`, so a settings struct built from the previous field was silently dropped server-side. Migration: rename the field at the call site; the value semantics are unchanged.
- **`subscription.payment_succeeded` no longer carries `BillingPeriod`, `CurrentPeriodStart`, `CurrentPeriodEnd`, `CanceledAt` or `OrderStatus`.** No struct field changed — those five stay on `WebhookEventData` for the events that do carry them, but they arrive nil on this event. `docs/webhook-guide.md` has the field-by-event table and a per-use-case migration path.

### Added

- **`WebhookEventTypeSubscriptionRenewed` (`subscription.renewed`)** — emitted when the current billing period actually rolls forward, carrying the new period. The first period is not a renewal and does not emit it.
- **`WebhookEventTypeSubscriptionRecovered` (`subscription.recovered`)** — emitted when a retried charge brings a past-due subscription back to active, closing the loop with `subscription.past_due`.
- **`WebhookEventTypeSubscriptionPlanChanged` / `...PlanChangeScheduled` / `...PlanChangeFailed`** — the three plan-change events.
- **`NotificationSettings.EmailSubscriptionPlanChanged`** — the platform-managed toggle shared by the three plan-change customer emails. Read-only from this SDK, like the other `Email*` fields.

### Changed

- Feature parity target updated to `@waffo/pancake-ts@0.20.x` (`doc.go` and `README.md` still declared `0.18.x`).

## [0.10.0] — 2026-08-18

Subscription products can now charge for the trial period. Matches `@waffo/pancake-ts@0.19.0`.

### Added

- **`PriceInfo.TrialAmount`** — trial period price as a display string, subscription products only. Leave it nil for a free trial. It requires `metadata.trialDays` on the product and must be lower than `Amount`; the API rejects either violation with HTTP 400.
- **`PriceSnapshot`** — the struct `CreateCheckoutSessionParams.PriceSnapshot` accepts. Same fields as `PriceInfo` without `TrialAmount`.

### Changed

- **BREAKING: `CreateCheckoutSessionParams.PriceSnapshot` is `*PriceSnapshot` rather than `*PriceInfo`.** A session-level override replaces the regular period price; the trial price comes from the product version locked into the session, so a `TrialAmount` passed here would be dropped server-side. Go resolves struct types by name, so existing `&PriceInfo{...}` literals stop compiling. Migration: rename the literal to `&PriceSnapshot{...}` — field names and JSON tags are identical.
- Feature parity target updated to `@waffo/pancake-ts@0.19.x`.

## [0.9.0] — 2026-08-08

Customer sessions never reached the API, and webhook retries were rejected as replays. Matches the same two fixes in `@waffo/pancake-ts@0.18.0`.

### Fixed

- **Customer session requests now send `X-Environment`.** A session token carries no environment of its own, so the gateway requires the header next to the Bearer credential and rejects the request with HTTP 400 `Incomplete JWT authentication headers` without it. The header was missing, which made every `CustomerSession` method unusable: `CancelSubscription`, `CancelOnetimeOrder`, `ReactivateSubscription`, `CreateRefundTicket`, `ResubmitRefundTicket`, and `GraphQL.Query`. API Key requests were never affected — the gateway derives their environment from the key.
- **Webhook verification no longer rejects legitimate retries.** The signature timestamp is stamped once, before the first delivery attempt, and retries reuse the original header — so the last retry of a schedule arrives with a timestamp as old as the schedule itself (observed above 31 minutes). Against the old 5-minute window every late retry failed verification as a suspected replay. `VerifyWebhook` now allows timestamps up to **45 minutes** old.

### Added

- **`Config.Environment`** — `EnvironmentTest` or `EnvironmentProd`, the environment customer sessions operate in.
- **`(*Client).CustomerWithEnvironment(token, environment)`** — overrides `Config.Environment` for a single session.
- **`VerifyWebhookOptions.FutureToleranceMS`** — how far in the future a signature timestamp may be, default `60000` (1 minute). Raise it for a receiving server with known clock skew.
- **`DefaultWebhookFutureToleranceMS`** — the exported default for the above.

### Changed

- **`Config.Environment` is required for customer sessions.** `Customer(token)` keeps its signature and still performs no I/O; when no environment is available the first session method returns `*Error` (400, `ErrorLayerSDK`) before sending anything. There is no default — guessing would route the call to the other environment. Migration: set `Config.Environment`, or use `CustomerWithEnvironment`.
- **`DefaultWebhookToleranceMS` raised from `300000` to `2700000`, and the window is now asymmetric** — matching the gateway's API Key check, which pairs a wide past-facing window with a tight future-facing one. `ToleranceMS` now means "how far in the past"; the future direction is `FutureToleranceMS`. A negative `ToleranceMS` still disables the check entirely. A captured request stays replayable for longer under the wider window, so keep your handler idempotent on the event `ID` — that, not the window, is the real defense.
- Feature parity target updated to `@waffo/pancake-ts@0.18.x`.

---

## [0.8.0] — 2026-08-03

`SupportEmail` and `Website` were never applied by the update-store endpoint — passing them was silently ignored.

### Removed

- **BREAKING** `UpdateStoreParams.SupportEmail` and `UpdateStoreParams.Website` — the endpoint never wrote these fields, so passing them had no effect. They are derived from ownership verification and are set only by the flows that prove it: email code binding, domain verification, or KYB approval. Both remain readable on `Store`. Migration: drop them from your `Stores.Update` calls; a `NullValuePtr` you were passing to "clear" them was never clearing anything. Matches the same removal in `@waffo/pancake-ts@0.17.0`.

### Fixed

- `docs/api-reference.md` — `Name` is limited to 48 characters, not 100 (100 is the DB column width; the application layer caps at 48) and rejects control characters as of store-service 2026.8.3.

## [0.7.0] — 2026-07-28

Adds per-transaction payment method selection on the hosted checkout page. Brings
feature parity with `@waffo/pancake-ts@0.17.0`.

### Added

- `CashierLanguage` enum + `CreateCheckoutSessionParams.Language` — default language of the hosted checkout page (IETF BCP 47, 22 tags). Catches up with `@waffo/pancake-ts@0.13.0`, which shipped `language` three minor versions ago.
- `PaymentMethod` enum — `PaymentMethodCard` / `PaymentMethodApplePay` / `PaymentMethodGooglePay` / `PaymentMethodWeChat`
- `CreateCheckoutSessionParams.IncludePaymentMethods` — whitelist: offer only these. Every value must be supported by the product type × currency pair (one-time `USD` supports all four, `CNY` supports `wechat`, the other currencies support card / applepay / googlepay); unsupported values are rejected with a 400.
- `CreateCheckoutSessionParams.ExcludePaymentMethods` — blacklist: offer everything the currency supports except these. Values the currency does not offer are ignored, so one blacklist can be reused across currencies. Mutually exclusive with `IncludePaymentMethods`.

### Changed

- Currencies outside the payment method matrix are now rejected at checkout session creation (400) instead of falling through to the provider. Affects one-time `THB` and subscription `CNY`, neither of which has ever produced a successful charge.

---

## [0.6.0] — 2026-07-18

Adds content-safety prompt scanning for AIGC generation. Brings feature parity
with `@waffo/pancake-ts@0.14.0`.

### Added

- `client.ContentSafety.ScanPrompt(ctx, params)` — scan a user prompt before
  AIGC generation; returns a redacted verdict (`Action` = allow / review /
  block, continue only when allow). Stateless (prompt text never stored); fails
  closed to `review` if the safety service is briefly unavailable. POSTs to
  `/v1/actions/verification/scan-prompt`.
- Types: `ScanPromptParams`, `ScanResult`; enums `ScanAction`,
  `ScanReasonCode`, `ScanPolicyCategory`, `ScanSemanticMode`,
  `ScanSemanticStatus`.

## [0.5.0] — 2026-07-14

Renames the "buyer" persona to "customer" across the public API, matching
Waffo terminology (the session-token JWT role is `customer`).

### Changed

- Customer-named identifiers are now the primary public API:
  `CustomerSession`, `CustomerGraphQLResource`, `(*Client).Customer(token)`,
  and `pancake.CustomerGraphQLQuery[T]`. Files `buyer.go` /
  `buyer_http_client.go` are now `customer.go` / `customer_http_client.go`,
  and `examples/buyer` is now `examples/customer`.

### Deprecated

- `BuyerSession` and `BuyerGraphQLResource` remain as type aliases of the
  customer-named types; `(*Client).Buyer(token)` and
  `pancake.BuyerGraphQLQuery[T]` remain as thin wrappers. All carry
  `Deprecated:` godoc markers and are kept for one release.

### Notes

- The wire contract is unchanged: JSON fields `buyerIdentity`, `buyerEmail`,
  and every other `buyer*` wire field are untouched, as are the Go struct
  fields mapped to them (`BuyerIdentity`, `BuyerEmail`,
  `MerchantProvidedBuyerIdentity`). HTTP paths, headers, and GraphQL query
  text are unchanged.

## [0.4.0] — 2026-06-01

Brings feature parity with `@waffo/pancake-ts@0.10.0`: the full 19-field
`NotificationSettings` schema (8 consumer-email + 11 merchant-notify toggles).

### Added

- `NotificationSettings` gains 11 fields aligning with the platform schema:
  - Consumer email (platform-managed, silently dropped if included):
    `EmailTrialStarted`, `EmailTrialEnding`
  - Merchant notify (merchant-writable): `NotifySubscriptionCanceled`,
    `NotifySubscriptionEnded`, `NotifySubscriptionPastDue`,
    `NotifySubscriptionRenewed`, `NotifySubscriptionUncanceled`,
    `NotifySubscriptionUpdated`, `NotifyChargeback`, `NotifyPayoutCompleted`,
    `NotifyPayoutFailed`

### Notes

Non-breaking and purely additive — all new fields are `*bool` and `omitempty`.
Unlike `@waffo/pancake-ts@0.10.0`, this SDK does **not** introduce a separate
`MerchantWritableNotificationSettings` type because Go cannot express
compile-time field-set narrowing on a single struct. The `Email*` toggles
remain present on `NotificationSettings` for response decoding (the server
returns all 19 fields) but are documented as silently dropped on update.

## [0.3.1] — 2026-05-21

### Fixed

- `CreateCheckoutSessionParams.OrderMerchantExternalID` was published as
  `OrderMerchantExternalId` (lowercase `d`) in v0.3.0, breaking the build for
  any caller that referenced the canonical Go-style `ID` suffix used by every
  other identifier in this package. v0.3.1 restores the correct `ID` casing.
  Wire-level JSON tag is unchanged (`orderMerchantExternalId`).

### Notes

- v0.3.0 is retracted via `go.mod` so the Go toolchain skips it automatically.
  Upgrade directly to v0.3.1.

## [0.3.0] — 2026-05-21

Brings feature parity with `@waffo/pancake-ts@0.9.0`: flat dual-key external-id
fields across write inputs, response entities, and webhook payload. The same
field name now appears at every layer (REST request body / response / webhook
payload / GraphQL types).

### Added

- `CreateCheckoutSessionParams.OrderMerchantExternalID` — order business
  identifier (optional, max 128 chars). Propagates to order/payment records
  and surfaces in webhook payload (`data.orderMerchantExternalId`) and
  GraphQL (`Order.orderMerchantExternalId` / `Payment.orderMerchantExternalId`
  / `Refund.orderMerchantExternalId`).
- `CreateRefundTicketParams.RefundTicketMerchantExternalID` — refund-ticket
  business identifier. Propagates to the executed refund record on PSP
  success and surfaces in webhook payload
  (`data.refundTicketMerchantExternalId`) and GraphQL
  (`RefundTicket.refundTicketMerchantExternalId` /
  `Refund.refundTicketMerchantExternalId`).
- `RefundTicket.RefundTicketMerchantExternalID` — read-side response field
  (immutable across resubmits).
- `WebhookEventData.OrderMerchantExternalID` and
  `WebhookEventData.RefundTicketMerchantExternalID` — both coexist on
  `refund.*` events; order/payment events carry only the order key.

### Notes

Non-breaking; all four new fields are pointer types with `omitempty`. JSON
tags use camelCase keys aligned with `@waffo/pancake-ts` and the webhook
envelope. Visitor / store-slug checkout flows silently drop
`OrderMerchantExternalID` (accepted on the wire, not persisted) because
merchant business identifiers are not meant to be supplied client-side.

## [0.2.0] — 2026-05-17

Brings feature parity with `@waffo/pancake-ts@0.8.0`: unified envelope handling
across REST and GraphQL, with `Notice` warnings surfaced to callers.

### Fixed

- **GraphQL queries actually return data.** Prior versions assumed a
  double-wrapped envelope (`{data:{data,errors,warnings}}`) and stripped one
  layer too many, leaving `GraphQLResponse.Data` as an empty `json.RawMessage`
  regardless of what the server returned. The wire is in fact the standard
  single-layer GraphQL envelope (`{data, errors?, warnings?}`); the SDK now
  returns it verbatim.
- **GraphQL queries no longer carry `X-Idempotency-Key`.** Queries are
  read-only; the gateway was caching them for 24h and serving stale snapshots
  on subsequent identical requests. Side-effect-free queries now hit the live
  DB on every call. `GraphQLResource.Query` and `BuyerGraphQLResource.Query`
  set `postOptions.NoIdempotency` internally.
- **REST `warnings` are no longer dropped.** Every REST action endpoint can
  return `warnings: Notice[]` (handbook `command-layer.md`); prior
  `httpClient.post` returned only the unwrapped `data` field, throwing away
  migration `AIHint` notices like `update-store`'s `webhookSettings field
  ignored → Switch to client.Webhooks.Add/Update/Remove`.

### Added

- **`Notice` type** (`{Message, Layer, AIHint, Locations, Path}`) — unified
  shape used by both REST and GraphQL `errors[]` / `warnings[]`. `APIError`,
  `GraphQLError`, and `GraphQLWarning` are kept as type aliases for backwards
  compatibility (see `errors.go`, `types.go`).
- **`Warnings []Notice` field on every `*Result` struct** (`CreateStoreResult`,
  `AddMerchantResult`, `OnetimeProductResult`, `SubscriptionProductResult`,
  `SubscriptionProductGroupResult`, `CancelSubscriptionResult`,
  `CheckoutSessionResult`, `CancelOnetimeOrderResult`,
  `ReactivateSubscriptionResult`, `RefundTicketResult`, `SessionToken`,
  `AddWebhookResult`, `AuthenticatedCheckoutResult`, `RemoveMerchantResult`,
  `UpdateRoleResult`). The `(*Result, error)` signature is unchanged; callers
  read `res.Warnings` to see server advisories.
- **`postOptions.NoIdempotency`** — boolean to suppress the
  `X-Idempotency-Key` header on a per-call basis.
- **`resource_helpers.go`** — package-level generics `postAction[T]` /
  `buyerPostAction[T]` factor out the throw-on-errors + extract-warnings policy
  shared by every resource method.
- **README "Warnings (Migration Notices)" section** with REST + GraphQL Go
  examples and explicit guidance for LLM/agent consumers to act on `AIHint`.

### Changed

- **Transport refactored**: `httpClient.post` / `buyerHTTPClient.post` now
  return `(status, *envelope, error)` without throwing on `errors[]`. Throw /
  unwrap / warnings handling moved to the resource layer via the new
  `postAction[T]` and `buyerPostAction[T]` generics in `resource_helpers.go`.
  `GraphQLResource.Query` / `BuyerGraphQLResource.Query` consume the envelope
  directly and return it verbatim.

### Notes

- Backwards compatible at the call site: `(*Result, error)` signatures are
  unchanged. Existing code keeps compiling; the new `Result.Warnings` slice is
  empty unless the server actually returns warnings.
- Test coverage of the core package raised to ≥ 90% statements.

## [0.1.1] — 2026-05-13

### Notes

- Republishes v0.1.0 under a fresh tag because v0.1.0 was retracted: the tag
  was force-updated to a new commit during the brief window between the first
  successful `go get` and the sum.golang.org cache settling, leaving a hash
  mismatch. `go.mod` carries a `retract v0.1.0` directive so the Go toolchain
  skips it automatically.
- No code changes vs. v0.1.0 — identical SDK content, just on a stable tag.

## [0.1.0] — 2026-05-13 (retracted)

### Added

- Initial release. Feature parity with `@waffo/pancake-ts@0.7.x`.
- `Client` with auto-signed (RSA-SHA256) requests and deterministic idempotency keys.
- 11 resource namespaces: `Auth`, `Stores`, `StoreMerchants`, `OnetimeProducts`,
  `SubscriptionProducts`, `SubscriptionProductGroups`, `Orders`, `Checkout`,
  `GraphQL`, `Webhooks`, plus the `Buyer(token)` factory for buyer self-service.
- `Checkout.Authenticated.Create` runs the token + session calls concurrently and
  appends `#token=<jwt>` to the returned URL.
- Webhook verification with built-in test/prod public keys, four-level fallback
  resolution chain, and 5-minute replay tolerance.
- Generic helpers `pancake.GraphQLQuery[T]`, `pancake.BuyerGraphQLQuery[T]`, and
  `pancake.VerifyWebhookTyped[T]` for type-safe payloads.
- Zero runtime dependencies.

### Retracted

Hash mismatch with sum.golang.org. Use v0.1.1 instead.

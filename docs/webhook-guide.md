# Webhook Guide

Waffo Pancake sends webhook events to your configured endpoint when payment, subscription, and refund state changes occur. The SDK provides `pancake.VerifyWebhook()` (and `client.Webhooks.Verify()`) to validate signatures and parse events.

## Overview

- **Algorithm**: RSA-SHA256 with environment-specific key pairs
- **Dual environment**: Test and production use separate key pairs; the SDK resolves the correct key automatically
- **Multi-level key loading**: Per-call option → config field → environment variable → built-in hardcoded key
- **Replay protection**: 45-minute past / 1-minute future timestamp tolerance by default
- **Environment auto-detection**: Tries the production key first, falls back to test
- **Zero I/O**: Verification is a pure local cryptographic operation

## Signature Verification

```
1. Parse X-Waffo-Signature header → t (timestamp) + v1 (Base64 signature)
2. Build signature input: t + "." + rawBody
3. Verify v1 with RSA-SHA256 using the Waffo public key
4. Check timestamp (default: up to 45 minutes old, up to 1 minute ahead)
```

The timestamp is stamped once, before the first delivery attempt. Retries reuse
the original header, so the final retry of a schedule arrives with a timestamp as
old as the schedule itself — the past-facing window has to cover it. Treat the
window as a bound on how long a captured request stays replayable, not as your
primary defense: every event carries a stable `EventType` + `EventID` pair, and
your handler should be idempotent on it (see [Best Practices](#best-practices)).

## Usage

### `net/http` (standard library)

```go
package main

import (
    "encoding/json"
    "io"
    "log"
    "net/http"

    pancake "github.com/waffo-com/waffo-pancake-sdk-go"
)

func webhookHandler(w http.ResponseWriter, r *http.Request) {
    // IMPORTANT: use the raw body — parsing and re-serializing breaks the signature.
    body, err := io.ReadAll(r.Body)
    if err != nil {
        http.Error(w, "read body", http.StatusBadRequest)
        return
    }
    sig := r.Header.Get("X-Waffo-Signature")

    event, err := pancake.VerifyWebhook(string(body), sig, nil)
    if err != nil {
        http.Error(w, "Invalid signature", http.StatusUnauthorized)
        return
    }

    // Respond immediately, process asynchronously.
    w.WriteHeader(http.StatusOK)
    _, _ = w.Write([]byte("OK"))

    // Deduplicate on (event.EventType, event.EventID), not on event.ID.
    switch event.EventType {
    case string(pancake.WebhookEventTypeOrderCompleted):
        var data pancake.WebhookEventData
        _ = json.Unmarshal(event.Data, &data)
        log.Printf("Order %s completed", data.OrderID)
    case string(pancake.WebhookEventTypeSubscriptionActivated):
        var data pancake.WebhookEventData
        _ = json.Unmarshal(event.Data, &data)
        log.Printf("Subscription activated for %s", data.BuyerEmail)
    case string(pancake.WebhookEventTypeSubscriptionCanceled):
        var data pancake.WebhookEventData
        _ = json.Unmarshal(event.Data, &data)
        log.Printf("Subscription canceled: %s", data.OrderID)
    case string(pancake.WebhookEventTypeRefundSucceeded):
        var data pancake.WebhookEventData
        _ = json.Unmarshal(event.Data, &data)
        if data.RefundedAmount != nil {
            log.Printf("Refund %s %s", *data.RefundedAmount, data.Currency)
        }
    case string(pancake.WebhookEventTypeCheckoutCompleted), string(pancake.WebhookEventTypeCheckoutExpired):
        // checkout.* events carry a checkout session, not an order.
        var data pancake.WebhookCheckoutSessionData
        _ = json.Unmarshal(event.Data, &data)
        log.Printf("Checkout session %s %s", data.SessionID, data.Status)
    }
}

func main() {
    http.HandleFunc("/webhooks", webhookHandler)
    log.Fatal(http.ListenAndServe(":8080", nil))
}
```

### Typed verification (skip the manual `json.Unmarshal`)

```go
event, err := pancake.VerifyWebhookTyped[pancake.WebhookEventData](
    string(body),
    r.Header.Get("X-Waffo-Signature"),
    nil,
)
if err != nil {
    http.Error(w, "Invalid signature", http.StatusUnauthorized)
    return
}
// event.Data is pancake.WebhookEventData (struct, not raw bytes)
log.Printf("Order %s completed", event.Data.OrderID)
```

### chi / gin (third-party routers)

The pattern is identical — read the raw body, pull the header, call `pancake.VerifyWebhook`:

```go
// chi
r.Post("/webhooks", webhookHandler)

// gin
r.POST("/webhooks", func(c *gin.Context) {
    body, _ := io.ReadAll(c.Request.Body)
    sig := c.GetHeader("X-Waffo-Signature")

    event, err := pancake.VerifyWebhook(string(body), sig, nil)
    if err != nil {
        c.String(http.StatusUnauthorized, "Invalid signature")
        return
    }
    c.String(http.StatusOK, "OK")
    _ = event
})
```

### Options

```go
// Specify environment explicitly (skip auto-detection)
event, err := pancake.VerifyWebhook(body, sig, &pancake.VerifyWebhookOptions{
    Environment: pancake.EnvironmentProd,
})

// Disable replay protection (useful for testing) — negative value disables the check
event, err := pancake.VerifyWebhook(body, sig, &pancake.VerifyWebhookOptions{
    ToleranceMS: -1,
})

// Custom past-facing tolerance window (10 minutes)
event, err := pancake.VerifyWebhook(body, sig, &pancake.VerifyWebhookOptions{
    ToleranceMS: 600_000,
})

// Loosen the future-facing window for a server with known clock skew
event, err := pancake.VerifyWebhook(body, sig, &pancake.VerifyWebhookOptions{
    FutureToleranceMS: 300_000,
})
```

## Parameters

| Parameter         | Type                            | Description                                                               |
| ----------------- | ------------------------------- | ------------------------------------------------------------------------- |
| `payload`         | `string`                        | Raw request body string (must be unparsed)                                |
| `signatureHeader` | `string`                        | `X-Waffo-Signature` header value (format: `t=<timestamp>,v1=<signature>`) |
| `opts`            | `*pancake.VerifyWebhookOptions` | Optional configuration; pass `nil` for defaults                           |

### `VerifyWebhookOptions`

| Field         | Type                          | Default          | Description                                                                                                              |
| ------------- | ----------------------------- | ---------------- | ------------------------------------------------------------------------------------------------------------------------ |
| `Environment` | `pancake.Environment`         | auto-detect      | Which environment's key to resolve. Zero value (`""`) means try prod first then test. Ignored when `PublicKey` is set.   |
| `ToleranceMS` | `int64`                       | `2700000` (45 min) | How far in the past a timestamp may be, in ms. Set to a **negative** value to skip the timestamp check entirely; zero selects the default |
| `FutureToleranceMS` | `int64`                 | `60000` (1 min)  | How far in the future a timestamp may be, in ms. Zero selects the default; ignored when `ToleranceMS` is negative      |
| `PublicKey`   | `string`                      | —                | Per-call public key override (highest priority, skips all resolution)                                                    |
| `PublicKeys`  | `*pancake.WebhookPublicKeys`  | —                | Config-level key(s) for the resolution chain. Typically injected automatically by `client.Webhooks.Verify()`             |

```go
// WebhookPublicKeys layout:
type WebhookPublicKeys struct {
    Shared string // single key used for both environments
    Test   string
    Prod   string
}
```

## Dual-Environment Public Key Architecture

Waffo Pancake uses **separate RSA key pairs** for test and production environments. Webhook events from test mode are signed with the test private key; production events are signed with the production private key. The SDK must use the corresponding public key to verify each event.

```
                           ┌──────────────────┐
                           │   Waffo Server    │
                           ├──────────────────┤
                           │ Test Private Key  │──sign──→ test webhook events
                           │ Prod Private Key  │──sign──→ prod webhook events
                           └──────────────────┘
                                    │
                                    ▼
                           ┌──────────────────┐
                           │   Your Server     │
                           │   (SDK verify)    │
                           ├──────────────────┤
                           │ Test Public Key   │──verify──→ test webhook events
                           │ Prod Public Key   │──verify──→ prod webhook events
                           └──────────────────┘
```

When `Environment` is set, the SDK uses only the key for that environment. When the zero value is passed, the SDK **auto-detects** by trying the production key first, then falling back to the test key.

### Why Dual Keys?

- **Isolation**: Test and production environments are cryptographically separated. A test key cannot verify a production event and vice versa.
- **Key rotation**: Keys can be rotated independently per environment without affecting the other.
- **Security boundary**: Even if a test private key is compromised, production webhook integrity is unaffected.

## Multi-Level Public Key Resolution

For each environment, the SDK resolves the public key by walking a **6-level fallback chain**. The first non-empty value wins:

```
┌─────────────────────────────────────────────────────────┐
│                     Resolution Chain                     │
│                  (per environment: test/prod)            │
├─────┬───────────────────────────────────────────────────┤
│  1  │  opts.PublicKey (per-call override)               │ ← highest priority
├─────┼───────────────────────────────────────────────────┤
│  2  │  Config.WebhookPublicKey.Test / .Prod             │
│     │  (per-environment config field)                   │
├─────┼───────────────────────────────────────────────────┤
│  3  │  Config.WebhookPublicKey.Shared                   │
│     │  (shared config field for both envs)              │
├─────┼───────────────────────────────────────────────────┤
│  4  │  WAFFO_WEBHOOK_TEST_PUBLIC_KEY (test)             │
│     │  WAFFO_WEBHOOK_PROD_PUBLIC_KEY (prod)             │
│     │  (environment variable, per-env)                  │
├─────┼───────────────────────────────────────────────────┤
│  5  │  WAFFO_WEBHOOK_PUBLIC_KEY                         │
│     │  (environment variable, shared)                   │
├─────┼───────────────────────────────────────────────────┤
│  6  │  Built-in hardcoded key                           │ ← default fallback
│     │  (SDK-embedded Waffo public key)                  │
└─────┴───────────────────────────────────────────────────┘
```

### Level 1 — Per-call Override (`opts.PublicKey`)

The highest priority. When set, the SDK uses this key directly and **skips the entire resolution chain** — config keys, env vars, and built-in keys are all ignored. The `Environment` option is also ignored.

```go
// Use a specific key for this one call
event, err := pancake.VerifyWebhook(body, sig, &pancake.VerifyWebhookOptions{
    PublicKey: "-----BEGIN PUBLIC KEY-----\nMIIBIjAN...",
})

// Or via the client instance
event, err := client.Webhooks.Verify(body, sig, &pancake.VerifyWebhookOptions{
    PublicKey: rotatedKey,
})
```

**Use cases**: Key rotation testing, debugging with a known key, temporary override during migration.

### Level 2 — Config Per-Environment Keys (`WebhookPublicKey.Test` / `.Prod`)

Set the `Test` and/or `Prod` fields on `pancake.WebhookPublicKeys`. The SDK picks the key matching the resolved environment.

```go
client, err := pancake.New(pancake.Config{
    MerchantID: "MER_xxx",
    PrivateKey: "...",
    WebhookPublicKey: pancake.WebhookPublicKeys{
        Test: os.Getenv("MY_TEST_PUB_KEY"),
        Prod: os.Getenv("MY_PROD_PUB_KEY"),
    },
})

// Uses test key
event, err := client.Webhooks.Verify(body, sig, &pancake.VerifyWebhookOptions{
    Environment: pancake.EnvironmentTest,
})

// Uses prod key
event, err := client.Webhooks.Verify(body, sig, &pancake.VerifyWebhookOptions{
    Environment: pancake.EnvironmentProd,
})

// Auto-detect: tries prod first, then test
event, err := client.Webhooks.Verify(body, sig, nil)
```

You can provide only one environment — the other falls through to env vars or built-in keys:

```go
WebhookPublicKey: pancake.WebhookPublicKeys{
    Prod: customProdKey,
    // Test: "" → falls through to env var → built-in test key
}
```

### Level 3 — Config Shared Key (`WebhookPublicKey.Shared`)

A single string key applies to **both** environments. Useful when you use the same key pair for test and production (e.g., self-hosted deployments).

```go
client, err := pancake.New(pancake.Config{
    MerchantID: "MER_xxx",
    PrivateKey: "...",
    WebhookPublicKey: pancake.WebhookPublicKeys{
        Shared: os.Getenv("WAFFO_PUB_KEY"), // used for both test and prod
    },
})
```

### Level 4 — Environment Variables (Per-Environment) ⭐ Recommended Migration Path

When no config key is found, the SDK reads from process environment variables via `os.Getenv`:

| Environment | Variable Name                   |
| ----------- | ------------------------------- |
| test        | `WAFFO_WEBHOOK_TEST_PUBLIC_KEY` |
| prod        | `WAFFO_WEBHOOK_PROD_PUBLIC_KEY` |

> **When built-in hardcoded keys become invalid (e.g., Waffo rotates platform keys, or you migrate to a self-hosted deployment), the minimum-effort fix is to set environment variables. No code changes, no redeployment of application code — just update the env vars in your hosting platform (Fly.io, Render, AWS, Docker, etc.) and the SDK picks them up automatically on the next request.**

```bash
# .env, systemd EnvironmentFile, Docker env, AWS Parameter Store, etc.
WAFFO_WEBHOOK_TEST_PUBLIC_KEY="-----BEGIN PUBLIC KEY-----\nMIIBIjAN..."
WAFFO_WEBHOOK_PROD_PUBLIC_KEY="-----BEGIN PUBLIC KEY-----\nMIIBIjAN..."
```

```go
// No code changes needed — same code as before
event, err := pancake.VerifyWebhook(body, sig, nil)
// SDK auto-reads from env vars when built-in keys fail to match

// Or via client — also zero code change
client, _ := pancake.New(pancake.Config{
    MerchantID: "MER_xxx",
    PrivateKey: "...",
    // No WebhookPublicKey needed — env vars take effect automatically
})
event, err := client.Webhooks.Verify(body, sig, &pancake.VerifyWebhookOptions{
    Environment: pancake.EnvironmentProd,
})
// → reads WAFFO_WEBHOOK_PROD_PUBLIC_KEY
```

**Migration checklist when hardcoded keys expire:**

1. Obtain the new public keys from the Waffo dashboard or your platform admin
2. Set `WAFFO_WEBHOOK_PROD_PUBLIC_KEY` (and `WAFFO_WEBHOOK_TEST_PUBLIC_KEY` if needed) in your environment
3. Done — no code changes, no module upgrade, no redeployment of application code

### Level 5 — Environment Variable (Shared)

A single env var for both environments:

| Variable Name              | Used for           |
| -------------------------- | ------------------ |
| `WAFFO_WEBHOOK_PUBLIC_KEY` | Both test and prod |

```bash
WAFFO_WEBHOOK_PUBLIC_KEY="-----BEGIN PUBLIC KEY-----\nMIIBIjAN..."
```

### Level 6 — Built-in Hardcoded Keys (Default)

If no custom key is found at any level, the SDK uses its embedded Waffo public keys. These are the official Waffo Pancake platform keys and are the default for most users.

**No configuration required** — this is the zero-config default.

```go
// Simplest usage — built-in keys handle everything
event, err := pancake.VerifyWebhook(body, sig, nil)
```

### Resolution Examples

| Scenario            | Config                                                 | Env Var                               | Result (prod)            |
| ------------------- | ------------------------------------------------------ | ------------------------------------- | ------------------------ |
| Default (no config) | —                                                      | —                                     | Built-in prod key        |
| Shared config key   | `WebhookPublicKey: { Shared: "KEY_A" }`                | —                                     | `KEY_A`                  |
| Per-env config      | `WebhookPublicKey: { Prod: "KEY_B" }`                  | —                                     | `KEY_B`                  |
| Env var only        | —                                                      | `WAFFO_WEBHOOK_PROD_PUBLIC_KEY=KEY_C` | `KEY_C`                  |
| Config + env var    | `WebhookPublicKey: { Prod: "KEY_D" }`                  | `WAFFO_WEBHOOK_PROD_PUBLIC_KEY=KEY_E` | `KEY_D` (config wins)    |
| Per-call override   | `WebhookPublicKey: { Prod: "KEY_F" }` + `opts.PublicKey` | —                                   | `opts.PublicKey` wins    |

## Public Key Formats

All public key inputs at every level (config, env vars, per-call) are automatically **normalized** by the SDK. The following formats are accepted:

| Format                  | Example                                                     | Notes                                   |
| ----------------------- | ----------------------------------------------------------- | --------------------------------------- |
| Standard SPKI PEM       | `-----BEGIN PUBLIC KEY-----\n...\n-----END PUBLIC KEY-----` | Recommended                             |
| PKCS#1 PEM              | `-----BEGIN RSA PUBLIC KEY-----\n...`                       | Also accepted                           |
| Literal `\n` (env vars) | `"-----BEGIN PUBLIC KEY-----\\nMIIB..."`                    | Common in `.env` files and CI secrets   |
| Windows line endings    | `\r\n`                                                      | Converted to `\n`                       |
| Raw base64 (no headers) | `MIIBIjANBgkqhki...`                                        | Wrapped with SPKI headers automatically |
| Single-line base64      | Header + all base64 on one line + footer                    | Re-wrapped to 64-char lines             |

Normalization is applied **on every call**. Invalid keys produce a descriptive `error` value at verification time (no panics, no eager construction-time validation).

## Two Verification APIs

### Standalone Function — `pancake.VerifyWebhook()`

Best for simple setups where you don't need the SDK client (e.g. a small webhook-only service). Uses env vars and built-in keys by default.

```go
import pancake "github.com/waffo-com/waffo-pancake-sdk-go"

event, err := pancake.VerifyWebhook(body, sig, nil) // built-in keys
event, err := pancake.VerifyWebhook(body, sig, &pancake.VerifyWebhookOptions{
    Environment: pancake.EnvironmentProd,
}) // explicit env
event, err := pancake.VerifyWebhook(body, sig, &pancake.VerifyWebhookOptions{
    PublicKey: customKey,
}) // per-call key
```

There is also a generic helper that unmarshals `event.Data` into a typed struct in one step:

```go
event, err := pancake.VerifyWebhookTyped[pancake.WebhookEventData](body, sig, nil)
// event.Data is pancake.WebhookEventData (no manual json.Unmarshal needed)

// You can also use your own struct if you only care about a subset of fields:
type MyOrderData struct {
    OrderID    string `json:"orderId"`
    BuyerEmail string `json:"buyerEmail"`
}
event, err := pancake.VerifyWebhookTyped[MyOrderData](body, sig, nil)
```

### Client Instance Method — `client.Webhooks.Verify()`

Best when you already have a `*pancake.Client`. Automatically injects config-level keys into the resolution chain.

```go
client, _ := pancake.New(pancake.Config{
    MerchantID: "MER_...",
    PrivateKey: "...",
    WebhookPublicKey: pancake.WebhookPublicKeys{
        Test: testKey,
        Prod: prodKey,
    },
})

event, err := client.Webhooks.Verify(body, sig, nil) // auto-detect with config keys
event, err := client.Webhooks.Verify(body, sig, &pancake.VerifyWebhookOptions{
    Environment: pancake.EnvironmentTest,
}) // explicit env
event, err := client.Webhooks.Verify(body, sig, &pancake.VerifyWebhookOptions{
    PublicKey: oneOff,
}) // per-call override
```

Both APIs share the same underlying verification logic and resolution chain.

## Event Payload

### `pancake.WebhookEvent`

The verified envelope returned by `VerifyWebhook`. `Data` is held as `json.RawMessage` so callers can unmarshal into either the canonical `WebhookEventData` struct or a custom struct (via `VerifyWebhookTyped`).

| Field       | Type                  | Description                                                         |
| ----------- | --------------------- | ------------------------------------------------------------------- |
| `ID`        | `string`              | ID of the entity the event is about (e.g. payment ID; the complaint ID `DSP_…` for `dispute.*`) — shared by several events, not a deduplication key on its own |
| `Timestamp` | `string`              | Event timestamp (ISO 8601 UTC)                                      |
| `EventType` | `string`              | Event type (e.g. `"order.completed"`)                               |
| `EventID`   | `string`              | Event key — unique per occurrence within an `EventType`; deduplicate on `EventType` + `EventID` |
| `StoreID`   | `string`              | Store ID the event belongs to                                       |
| `StoreName` | `string`              | Store name                                                          |
| `Mode`      | `pancake.Environment` | Environment (`"test"` or `"prod"`)                                  |
| `Data`      | `json.RawMessage`     | Raw event payload (unmarshal into `WebhookEventData`, `WebhookCheckoutSessionData` for `checkout.*` events, the store or dispute data type for `store.*` / `dispute.*` events — see [Event Types](#event-types) — or your own struct) |

### `pancake.TypedWebhookEvent[T]`

The typed envelope produced by `VerifyWebhookTyped[T]`. Same fields as `WebhookEvent` except `Data T` is the caller-provided struct, fully unmarshaled.

### `pancake.WebhookEventData`

The payload of the order, subscription and refund events. All of them include the **Order**, **Amount**, and **Product** sections. Additional sections are conditionally present based on event type. The `checkout.*` events carry a different payload — see [`pancake.WebhookCheckoutSessionData`](#pancakewebhookcheckoutsessiondata). The `chargeback.*` events also use `WebhookEventData`, with the common order and payment fields plus `Chargeback` (see **Chargeback fields** below); the store and dispute events have their own payloads — see [Store Events](#store-events) and [Dispute Events](#dispute-events).

**Order fields** (always present):

| Field                            | Type                | Required | Description                                                                                                                                              |
| -------------------------------- | ------------------- | -------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `OrderID`                        | `string`            | Yes      | Associated order ID                                                                                                                                      |
| `OrderStatus`                    | `*string`           | No       | Order status (e.g., `"completed"`, `"active"`, `"canceling"`)                                                                                            |
| `BuyerEmail`                     | `string`            | Yes      | Customer email address                                                                                                                                      |
| `MerchantProvidedBuyerIdentity`  | `*string`           | No       | Merchant-provided customer identity from checkout session                                                                                                   |
| `OrderMerchantExternalID`        | `*string`           | No       | Order business-side identifier set at checkout creation (max 128 chars). Present on order / payment / subscription events and on refund events (inherited from the originating order). |
| `RefundTicketMerchantExternalID` | `*string`           | No       | Refund-ticket business-side identifier set at refund-ticket creation. **Only present on `refund.*` events**; coexists with `OrderMerchantExternalID` on the same refund payload. |
| `Currency`                       | `string`            | Yes      | Currency code (ISO 4217)                                                                                                                                 |
| `BillingDetail`                  | `map[string]any`    | No       | Billing/shipping address (structured map)                                                                                                                |
| `OrderMetadata`                  | `map[string]string` | No       | Order-level metadata from checkout session (flat key-value pairs)                                                                                        |

**Amount fields** — this event's own figure:

| Field            | Type       | Required | Description                                                                                            |
| ---------------- | ---------- | -------- | ------------------------------------------------------------------------------------------------------ |
| `ChargedAmount`  | `*string`  | No       | Amount actually charged, in display format. Payment events only; nil when the channel reported none     |
| `RefundedAmount` | `*string`  | No       | Amount actually refunded, in display format. Refund events only; nil when the channel reported none     |
| `Amount`         | `string`   | Yes      | **Deprecated** — see the deprecation table below                                                       |
| `TaxAmount`      | `string`   | Yes      | **Deprecated** — see the deprecation table below                                                       |
| `TaxRate`        | `*float64` | No       | **Deprecated** — see the deprecation table below                                                       |
| `TaxName`        | `*string`  | No       | **Deprecated** — see the deprecation table below                                                       |
| `Subtotal`       | `*string`  | No       | **Deprecated** — see the deprecation table below                                                       |
| `Total`          | `*string`  | No       | **Deprecated** — see the deprecation table below                                                       |

**Amount fields** — the object this event's figure refers to. Each block is a `*WebhookAmountBreakdown` (`Total`, `Subtotal`, `TaxAmount`, `TaxRate`, `TaxName`, `ListTotal`, `DiscountAmount`), and at most one of them is non-nil on a given event:

| Field             | Type                      | Present on                                                                                                              |
| ----------------- | ------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| `ListPrice`       | `*WebhookAmountBreakdown` | Payment events — the amount expected for this payment, after any discount; the price before the discount is `ListTotal` |
| `OriginalPayment` | `*WebhookAmountBreakdown` | Refund events — the amount expected for the payment being refunded, after any discount                                  |
| `PlanPrice`       | `*WebhookAmountBreakdown` | Subscription status events — the plan's list price for the current phase                                                |

**Discounts in the block.** `ListPrice` and `OriginalPayment` carry `ListTotal` (price before the discount, tax included) and `DiscountAmount` (tax-inclusive discount) when the payment was recorded with them; both are nil for payments recorded before these keys were introduced. Without a discount `DiscountAmount` is zero and `ListTotal` equals `Total`. With a coupon or promotion code, `Total` and `TaxAmount` are the discounted amounts expected for that payment while `Subtotal` stays the pre-discount amount excluding tax, so `Subtotal + TaxAmount` does not equal `Total` — use `ListTotal - DiscountAmount = Total`. On a subscription each payment carries the amounts for its own period: `DiscountAmount` is zero once the coupon's duration has run out. `PlanPrice` never carries the two fields; it is always the list price before any discount.

```go
// event from pancake.VerifyWebhookTyped[pancake.WebhookEventData]
if lp := event.Data.ListPrice; lp != nil && lp.ListTotal != nil && lp.DiscountAmount != nil {
    fmt.Printf("list %s, discount %s, expected %s\n", *lp.ListTotal, *lp.DiscountAmount, lp.Total)
}
```

Alongside the block, refund events carry the same subject as a flat display string:

| Field                   | Type      | Required | Description                                                                                                                                                                                                                                                                                                      |
| ----------------------- | --------- | -------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `OriginalChargedAmount` | `*string` | No       | What the payment being refunded actually collected. Refund events only; nil when the channel reported no amount for that payment. Use it as the refundable ceiling — `OriginalPayment.Total` is the amount expected for that payment (after any discount) and refunding up to it is rejected when the two differ |

**Deprecated amount fields.** These six keep being sent and their types do not change, but their meaning drifts across event families, so each has a subject-specific replacement. Removal is no earlier than 12 months away and ships with the next major version.

| Deprecated  | Payment events        | Refund events               | Subscription status events |
| ----------- | --------------------- | --------------------------- | -------------------------- |
| `Amount`    | `ChargedAmount`       | `RefundedAmount`            | `PlanPrice.Total`          |
| `Total`     | `ListPrice.Total`     | `OriginalPayment.Total`     | `PlanPrice.Total`          |
| `Subtotal`  | `ListPrice.Subtotal`  | `OriginalPayment.Subtotal`  | `PlanPrice.Subtotal`       |
| `TaxAmount` | `ListPrice.TaxAmount` | `OriginalPayment.TaxAmount` | `PlanPrice.TaxAmount`      |
| `TaxRate`   | `ListPrice.TaxRate`   | `OriginalPayment.TaxRate`   | `PlanPrice.TaxRate`        |
| `TaxName`   | `ListPrice.TaxName`   | `OriginalPayment.TaxName`   | `PlanPrice.TaxName`        |

On payment events `Amount` is the amount actually charged, equal to `ChargedAmount`; when the channel reported no amount it falls back to `ListPrice.Total`, the amount expected for the payment. On every other event its value is unchanged, as are all five other deprecated fields.

**Product fields** (always present):

| Field                | Type                | Required | Description                                                   |
| -------------------- | ------------------- | -------- | ------------------------------------------------------------- |
| `ProductName`        | `string`            | Yes      | Product name                                                  |
| `ProductDescription` | `*string`           | No       | Product description                                           |
| `ProductMetadata`    | `map[string]string` | No       | Product-level metadata set when creating/updating the product |

**Payment fields** (on `order.completed`, `subscription.payment_succeeded`, `refund.succeeded` and `refund.failed`; refunds refer to the original payment):

| Field                  | Type      | Description                                                                           |
| ---------------------- | --------- | ------------------------------------------------------------------------------------- |
| `PaymentID`            | `*string` | Payment ID                                                                            |
| `PaymentStatus`        | `*string` | Payment status (e.g., `"succeeded"`, `"failed"`)                                      |
| `PaymentMethod`        | `*string` | Payment method type (e.g., `"card"`)                                                  |
| `PaymentMethodBrand`   | `*string` | Optional wallet or card brand, e.g. `"wechatpay"`, `"alipay"`, `"alipayhk"`, `"visa"` |
| `PaymentLast4`         | `*string` | Last 4 digits of payment instrument                                                   |
| `PaymentFailureReason` | `*string` | Payment failure reason (present when failed)                                          |
| `PaymentDate`          | `*string` | Payment date (ISO 8601 date, e.g., `"2026-04-18"`)                                    |
| `PaymentTimestamp`     | `*string` | When Waffo recorded the payment (ISO 8601 UTC, ms); `PaymentDate` is its date part    |

**Subscription fields** — present on the subscription domain events, **not** on `subscription.payment_succeeded`:

| Field                | Type      | Description                                                           |
| -------------------- | --------- | --------------------------------------------------------------------- |
| `BillingPeriod`      | `*string` | Billing period: `"weekly"`, `"monthly"`, `"quarterly"`, `"yearly"`    |
| `CurrentPeriodStart` | `*string` | Current billing period start date (ISO 8601)                          |
| `CurrentPeriodEnd`   | `*string` | Current billing period end date (ISO 8601)                            |
| `CanceledAt`         | `*string` | Subscription cancellation timestamp (ISO 8601, present when canceled) |

Which events carry that block:

| Event                                                                                                                                                                                                 | Subscription block | `OrderStatus` |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------ | ------------- |
| `subscription.activated`, `subscription.renewed`, `subscription.recovered`, `subscription.plan_changed`, `subscription.plan_change_scheduled`, `subscription.plan_change_failed`, `subscription.canceling`, `subscription.uncanceled`, `subscription.canceled`, `subscription.past_due` | Yes                | Yes           |
| `subscription.payment_succeeded`                                                                                                                                                                      | No                 | No            |
| `order.completed`, `refund.succeeded`, `refund.failed`                                                                                                                                                | No                 | Yes           |

### Migrating off the subscription fields on `subscription.payment_succeeded`

`subscription.payment_succeeded` is a pure payment event: it describes one charge and leaves
`BillingPeriod`, `CurrentPeriodStart`, `CurrentPeriodEnd`, `CanceledAt` and `OrderStatus` nil.
The subscription's period and status now travel on the subscription domain events only, where
they are written and published inside the same request — so they no longer arrive empty.

If your handler reads any of those five fields off `subscription.payment_succeeded`:

| You used it for                     | Read it from instead                                                                                |
| ----------------------------------- | --------------------------------------------------------------------------------------------------- |
| Extending access after a renewal    | `subscription.renewed` — emitted whenever the current period actually rolls forward                  |
| Detecting the first paid period     | `subscription.activated` — now always carries the full period                                        |
| Knowing the subscription is healthy | `subscription.recovered` — emitted when a retried charge brings a past-due subscription back to active |
| Reading the subscription status     | any subscription domain event (`OrderStatus`), or query the order via GraphQL                        |

The renewal receipt itself is unchanged: `subscription.payment_succeeded` still carries the
payment fields (`PaymentID`, `PaymentStatus`, `Amount`, `TaxAmount`, …) and `OrderID`, so a
handler that only uses those needs no change.

**Refund fields** (present for `refund.succeeded`, `refund.failed`):

| Field             | Type      | Description                               |
| ----------------- | --------- | ----------------------------------------- |
| `RefundStatus`    | `*string` | Refund status (`"succeeded"`, `"failed"`) |
| `RefundReason`    | `*string` | Refund reason                             |
| `RefundCreatedAt` | `*string` | Refund creation timestamp (ISO 8601)      |

**Chargeback fields** (`Chargeback *WebhookChargeback`, present for `chargeback.filed`, `chargeback.updated`). The rest of the data describes the disputed payment and its order with the common order and payment fields (`OrderID`, `BuyerEmail`, `Currency`, `Amount`, `PaymentID`, ...). The payment-event-only amount fields `ChargedAmount` and `ListPrice` are not included; use `Chargeback.DisputedAmount` for the disputed amount. Money fields are display strings; `Status` and `LifeCycle` are passed through from the payment channel as an open set. Each field is nil when the channel did not report it.

| Field             | Type      | Description                                                         |
| ----------------- | --------- | ------------------------------------------------------------------- |
| `ChargebackID`    | `*string` | Chargeback ID (`CHB_xxx`)                                           |
| `PSPChargebackID` | `*string` | Chargeback ID assigned by the payment channel                       |
| `LifeCycle`       | `*string` | Chargeback cycle (e.g., `"FIRST_CYCLE"`, `"SECOND_CYCLE"`)          |
| `Status`          | `*string` | Current status as reported by the payment channel                   |
| `PreviousStatus`  | `*string` | Status before the change; only sent on `chargeback.updated`         |
| `DisputedAmount`  | `*string` | Disputed amount (display string)                                    |
| `Currency`        | `*string` | Currency of `DisputedAmount`                                        |
| `ChargebackFee`   | `*string` | Chargeback fee (display string), in `FeeCurrency`                   |
| `FeeCurrency`     | `*string` | Currency of `ChargebackFee`                                         |
| `Deadline`        | `*string` | Deadline to respond (ISO 8601)                                      |

### Store Events

`store.domain_changed` and `store.domain_unbound` describe the store itself: no order, payment or amount fields.

`store.domain_changed` — `pancake.WebhookStoreDomainChangedData`:

| Field         | Type      | Description                                                              |
| ------------- | --------- | ------------------------------------------------------------------------ |
| `StoreID`     | `string`  | Store ID (`STO_xxx`)                                                     |
| `StoreName`   | `string`  | Store name                                                               |
| `OldDomain`   | `*string` | Verified domain before the change; nil when the store had no domain bound |
| `NewDomain`   | `*string` | Domain the store switched to                                             |
| `EffectiveAt` | `*string` | When the new domain took effect (ISO 8601)                               |

`store.domain_unbound` — `pancake.WebhookStoreDomainUnboundData`:

| Field       | Type      | Description                                          |
| ----------- | --------- | ---------------------------------------------------- |
| `StoreID`   | `string`  | Store ID (`STO_xxx`)                                 |
| `Domain`    | `*string` | Domain that was unbound                              |
| `UnboundAt` | `*string` | When the domain was unbound (ISO 8601)               |
| `Method`    | `*string` | `"merchant"` (the store owner) or `"admin"` (Waffo)  |

### `pancake.WebhookCheckoutSessionData`

The payload of `checkout.completed` and `checkout.expired`. Only the one-page checkout sends these events, and it sends them **in addition to** the order and subscription events: a completed one-time session also sends `order.completed`, a subscription also `subscription.activated`.

- `checkout.completed` — sent once per session when it completes: the one-time order was paid, or the subscription was activated.
- `checkout.expired` — the session expired without completing. It may never have had an order.
- A session the customer moved back to the legacy checkout sends neither event.

The envelope's `ID` and `EventID` are both the session ID.

| Field       | Type      | Required | Description                                                                                                            |
| ----------- | --------- | -------- | ---------------------------------------------------------------------------------------------------------------------- |
| `SessionID` | `string`  | Yes      | Checkout session ID (`cs_` followed by a UUID, not a Short ID) — the `SessionID` returned when the session was created |
| `Status`    | `string`  | Yes      | `"completed"` or `"expired"`, matching the event type                                                                  |
| `OrderID`   | `*string` | Yes      | Associated order ID (`ORD_xxx`); nil (`null`) when the session expired before an order was created                     |
| `Recovery`  | `*WebhookCheckoutSessionRecovery` | No | Abandoned-checkout recovery details; nil (key absent) when the session has nothing to do with a recovery |

The payload carries no product, amount, customer or metadata. On completion, the order's own `order.completed` (one-time) or `subscription.activated` (subscription) event carries the full order details; look the order up by `OrderID`.

`Recovery` (`pancake.WebhookCheckoutSessionRecovery`) is set only when the session takes part in an abandoned-checkout recovery. Each field is present only when it applies — flags are `true` or absent (`false`), strings are set or nil — and it carries no abandonment type, recovery link or customer email:

| Field                     | Type      | When set                                                                                                    |
| ------------------------- | --------- | ----------------------------------------------------------------------------------------------------------- |
| `IsRecoveredOrder`        | `bool`    | `checkout.completed` only: this order completed a recovery (paid on the original or on a recovery session)  |
| `RecoveredType`           | `*string` | With `IsRecoveredOrder`: `"clicked"` (paid after opening a recovery link) or `"self"` (paid after the emails) |
| `IsRecoverySession`       | `bool`    | The session was opened from a recovery link                                                                 |
| `OriginalSessionID`       | `*string` | With `IsRecoverySession`: the original session (`cs_` + UUID)                                               |
| `OriginalOrderID`         | `*string` | With `IsRecoverySession`, when the original session created an order (`ORD_xxx`)                            |
| `IsTransferredToRecovery` | `bool`    | `checkout.expired` only: the session ended because the customer opened a recovery link                      |
| `RecoverySessionID`       | `*string` | With `IsTransferredToRecovery`: the recovery session that took over (`cs_` + UUID)                          |

```go
event, err := pancake.VerifyWebhookTyped[pancake.WebhookCheckoutSessionData](string(body), sig, nil)
if err != nil {
    http.Error(w, "Invalid signature", http.StatusUnauthorized)
    return
}
if event.Data.OrderID == nil {
    log.Printf("session %s %s before an order was created", event.Data.SessionID, event.Data.Status)
}
```

### Dispute Events

`dispute.created`, `dispute.updated` and `dispute.message_received` — `pancake.WebhookDisputeEventData` (`Dispute WebhookDispute`). Complaints come from the customer portal (`Source` `"portal"`) or from a payment channel such as WeChat Pay (`Source` `"wechat"`). The envelope's `ID` is the complaint ID (`DSP_xxx`).

| Field            | Type                     | Description                                                                                                       |
| ---------------- | ------------------------ | ----------------------------------------------------------------------------------------------------------------- |
| `DisputeID`      | `string`                 | Complaint ID (`DSP_xxx`)                                                                                          |
| `Source`         | `string`                 | `"portal"` or `"wechat"`                                                                                          |
| `Status`         | `string`                 | Status when the event occurred: `"open"`, `"in_progress"`, `"waiting_buyer"`, `"pending_refund"`, `"resolved"`, `"closed"` |
| `PreviousStatus` | `*string`                | Status before the change; only on `dispute.updated`                                                               |
| `Escalated`      | `bool`                   | Whether the payment channel has escalated the complaint                                                           |
| `Category`       | `*string`                | Category chosen in the customer portal; nil for payment channel complaints                                        |
| `Reason`         | `*string`                | Reason reported by the payment channel; nil for portal complaints                                                 |
| `Description`    | `string`                 | Complaint text written by the customer (at most 2000 characters)                                                  |
| `RespondBy`      | `*string`                | Deadline for the merchant to respond (ISO 8601)                                                                   |
| `PaymentID`      | `string`                 | Payment the complaint is about (`PAY_xxx`)                                                                        |
| `OrderID`        | `*string`                | Order of that payment (`ORD_xxx`)                                                                                 |
| `BuyerEmail`     | `*string`                | Customer email                                                                                                    |
| `Amount`         | `*string`                | Payment amount (display string)                                                                                   |
| `Currency`       | `*string`                | Currency of `Amount`                                                                                              |
| `PSPDisputeID`   | `*string`                | Complaint ID assigned by the payment channel; nil for portal complaints                                           |
| `Message`        | `*WebhookDisputeMessage` | Only on `dispute.message_received`: `MessageID` (`DMSG_xxx`), `AuthorType` (`"buyer"` / `"channel"`), `Body`, `AttachmentCount`, `CreatedAt` |

Each `dispute.message_received` delivery carries one message; several new messages arrive as one delivery each.

## Event Types

Use `pancake.WebhookEventType` constants. When matching against `event.EventType` (a plain `string`), convert with `string(...)`:

```go
switch event.EventType {
case string(pancake.WebhookEventTypeOrderCompleted):
    // ...
case string(pancake.WebhookEventTypeRefundSucceeded):
    // ...
}
```

| Constant                                            | String                           | Trigger                                                         |
| --------------------------------------------------- | -------------------------------- | --------------------------------------------------------------- |
| `WebhookEventTypeOrderCompleted`                    | `order.completed`                | One-time order first payment succeeded                          |
| `WebhookEventTypeSubscriptionActivated`             | `subscription.activated`         | New subscription activated                                      |
| `WebhookEventTypeSubscriptionPaymentSucceeded`      | `subscription.payment_succeeded` | Subscription payment succeeded (pure payment event)             |
| `WebhookEventTypeSubscriptionRenewed`               | `subscription.renewed`           | Current billing period rolled forward (renewal)                 |
| `WebhookEventTypeSubscriptionRecovered`             | `subscription.recovered`         | Past-due subscription recovered by a successful retry           |
| `WebhookEventTypeSubscriptionPlanChanged`           | `subscription.plan_changed`      | Plan change took effect (upgrade/downgrade)                     |
| `WebhookEventTypeSubscriptionPlanChangeScheduled`   | `subscription.plan_change_scheduled` | Plan change confirmed, effective next billing period        |
| `WebhookEventTypeSubscriptionPlanChangeFailed`      | `subscription.plan_change_failed` | Plan change did not complete, current plan stays in effect      |
| `WebhookEventTypeSubscriptionCanceling`             | `subscription.canceling`         | Customer initiated cancellation (expires at end of billing period) |
| `WebhookEventTypeSubscriptionUncanceled`            | `subscription.uncanceled`        | Customer withdrew cancellation request                             |
| `WebhookEventTypeSubscriptionCanceled`              | `subscription.canceled`          | Subscription fully terminated                                   |
| `WebhookEventTypeSubscriptionPastDue`               | `subscription.past_due`          | Renewal payment failed (past due)                               |
| `WebhookEventTypeRefundSucceeded`                   | `refund.succeeded`               | Refund completed successfully                                   |
| `WebhookEventTypeRefundFailed`                      | `refund.failed`                  | Refund failed                                                   |
| `WebhookEventTypeChargebackFiled`                   | `chargeback.filed`               | New chargeback case filed against a payment (including a second-cycle case) |
| `WebhookEventTypeChargebackUpdated`                 | `chargeback.updated`             | Chargeback status changed                                       |
| `WebhookEventTypeStoreDomainChanged`                | `store.domain_changed`           | Store's verified domain replaced after review                   |
| `WebhookEventTypeCheckoutCompleted`                 | `checkout.completed`             | One-page checkout session completed (order paid or subscription activated); data is `WebhookCheckoutSessionData` |
| `WebhookEventTypeCheckoutExpired`                   | `checkout.expired`               | One-page checkout session expired without completing; data is `WebhookCheckoutSessionData` |
| `WebhookEventTypeStoreDomainUnbound`                | `store.domain_unbound`           | Store's domain unbound                                          |
| `WebhookEventTypeDisputeCreated`                    | `dispute.created`                | Customer complaint became visible to the merchant               |
| `WebhookEventTypeDisputeUpdated`                    | `dispute.updated`                | Complaint status changed                                        |
| `WebhookEventTypeDisputeMessageReceived`            | `dispute.message_received`       | Complaint received a new message from the customer or the payment channel |

Type parameter for `VerifyWebhookTyped[T]` per event:

| Events                                                           | `T`                             |
| ---------------------------------------------------------------- | ------------------------------- |
| `order.*`, `subscription.*`, `refund.*`, `chargeback.*`          | `WebhookEventData`              |
| `store.domain_changed`                                           | `WebhookStoreDomainChangedData` |
| `store.domain_unbound`                                           | `WebhookStoreDomainUnboundData` |
| `checkout.completed`, `checkout.expired`                         | `WebhookCheckoutSessionData`    |
| `dispute.created`, `dispute.updated`, `dispute.message_received` | `WebhookDisputeEventData`       |

When one endpoint receives several families, verify once with `VerifyWebhook`, switch on `EventType`, and `json.Unmarshal(event.Data, &data)` into the matching type.

## Key Rotation & Migration

### Scenario: Built-in hardcoded keys are no longer valid

This can happen when Waffo rotates its platform key pair, or when you switch to a self-hosted deployment with custom keys.

**Minimum-effort fix — set environment variables (zero code change):**

```bash
# Just add these to your hosting environment:
WAFFO_WEBHOOK_PROD_PUBLIC_KEY="-----BEGIN PUBLIC KEY-----\nMIIBIjAN..."
WAFFO_WEBHOOK_TEST_PUBLIC_KEY="-----BEGIN PUBLIC KEY-----\nMIIBIjAN..."
```

The SDK automatically checks env vars before falling back to hardcoded keys. Your existing `pancake.VerifyWebhook(body, sig, nil)` or `client.Webhooks.Verify(body, sig, nil)` calls continue to work without any code change.

### Scenario: Gradual key rotation

When rotating keys, the old key remains valid for a transition period:

```go
// During transition: both old and new keys work
// The SDK auto-detect tries multiple keys, so both will be accepted

// After transition: update the env var to the new key
// Old signed events will fail verification — this is expected
```

### Choosing the right level

| Situation                   | Recommended Level  | Why                                     |
| --------------------------- | ------------------ | --------------------------------------- |
| Standard Waffo Pancake user | Level 6 (default)  | Built-in keys just work, zero config    |
| Built-in keys expired       | Level 4 (env var)  | No code changes, set env var and done   |
| Self-hosted deployment      | Level 2/3 (config) | Custom keys are part of your app config |
| Testing a new key           | Level 1 (per-call) | One-off override, no permanent change   |
| CI/CD with different keys   | Level 4 (env var)  | Each environment sets its own env var   |

## Error Handling

`VerifyWebhook` returns plain `error` values (created with `errors.New` / `fmt.Errorf`) for all signature, timestamp, and key-resolution failures — there are no sentinel error variables to compare against. In practice you only need to distinguish "did verification succeed" from "did it fail", so a single `err != nil` check is enough:

```go
event, err := pancake.VerifyWebhook(string(body), sig, nil)
if err != nil {
    // All cases — bad signature, expired timestamp, malformed header, missing key —
    // are surfaced as an error. Log err.Error() for diagnostics, return 401.
    log.Printf("webhook verify failed: %v", err)
    http.Error(w, "Invalid signature", http.StatusUnauthorized)
    return
}
```

If you need to differentiate a *transport* error (e.g., the SDK could not parse a configured PEM) from a *signature* error during debugging, inspect the error message — message prefixes are stable:

- `missing X-Waffo-Signature header`
- `malformed X-Waffo-Signature header: missing t or v1`
- `invalid timestamp in X-Waffo-Signature header`
- `webhook timestamp outside tolerance window (possible replay attack)`
- `invalid webhook signature (custom key)`
- `invalid webhook signature (<env> key)`
- `invalid webhook signature (tried both prod and test keys)`
- `decode webhook event: ...`

Note that `*pancake.Error` (the typed API error used by REST/GraphQL calls) is **not** produced by `VerifyWebhook` — `errors.As(err, &perr)` will always be false on webhook verification failures.

## Retry Mechanism

When delivery fails (non-2xx response or timeout), the system automatically retries using **exponential backoff** (managed by the underlying message queue). Default: 3 retries.

| Delivery Status | Description                               |
| --------------- | ----------------------------------------- |
| `pending`       | Created, waiting for delivery or retrying |
| `success`       | Delivery successful (server returned 2xx) |
| `failed`        | All retries exhausted, final failure      |

You can view each delivery's status, HTTP status code, and response content in the dashboard's Webhook logs.

> **Note**: The same business event (same `EventType` + `EventID`) creates only one delivery record and won't be duplicated. However, the same delivery may arrive multiple times due to retries — always deduplicate on `EventType` + `EventID`. Don't deduplicate on `event.ID` alone: it identifies the entity the event is about, not the occurrence — every `dispute.*` event for one complaint carries the same `event.ID` (the complaint ID `DSP_…`), so keying on it would drop that complaint's later status changes and messages.

## Best Practices

1. **Respond quickly** — Return 200 immediately and process the event asynchronously (e.g., enqueue it onto a channel or goroutine). Waffo retries on timeout.
2. **Deduplicate** — Use `EventType` + `EventID` as the idempotency key to handle redeliveries. `event.ID` is the entity ID and repeats across events (all `dispute.*` events of one complaint share it), so it is not a deduplication key on its own.
3. **Verify all events** — Always call `pancake.VerifyWebhook` before processing. Never trust unverified payloads.
4. **Use raw body** — The signature is computed over the raw request body. `io.ReadAll(r.Body)` before any JSON decoding; do not let middleware decode-and-re-encode the body.
5. **Specify environment when known** — If your endpoint only receives test or prod events, pass `Environment: pancake.EnvironmentTest` or `pancake.EnvironmentProd` to skip unnecessary key attempts and get clearer error messages.
6. **Use env vars for secrets** — Prefer `WAFFO_WEBHOOK_PROD_PUBLIC_KEY` env vars over hardcoding keys in source code. The SDK reads them automatically via `os.Getenv`.
7. **Key rotation** — During rotation, temporarily use `opts.PublicKey` per-call to test the new key, then update config/env vars once confirmed.

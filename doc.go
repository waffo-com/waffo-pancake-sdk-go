// Package pancake is the official Go SDK for the Waffo Pancake Merchant of
// Record (MoR) payment platform.
//
// All merchant API requests are auto-signed with RSA-SHA256. Idempotency is
// opt-in: pass pancake.WithIdempotencyKey to a write call and the key travels as
// X-Idempotency-Key; without it no key is sent and nothing is deduplicated.
// Webhook verification, GraphQL queries, and customer self-service flows are
// supported out of the box. The SDK has zero external runtime dependencies —
// only the Go standard library.
//
// # Quickstart
//
//	client, err := pancake.New(pancake.Config{
//	    MerchantID: os.Getenv("WAFFO_MERCHANT_ID"), // MER_{base62}
//	    PrivateKey: os.Getenv("WAFFO_PRIVATE_KEY"), // RSA PEM
//	})
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	ctx := context.Background()
//
//	storeRes, err := client.Stores.Create(ctx, pancake.CreateStoreParams{
//	    Name: "My Store",
//	})
//
//	checkout, err := client.Checkout.Authenticated.Create(ctx, pancake.AuthenticatedCheckoutParams{
//	    CreateCheckoutSessionParams: pancake.CreateCheckoutSessionParams{
//	        ProductID: "PROD_...",
//	        Currency:  "USD",
//	    },
//	    BuyerIdentity: "customer@example.com",
//	})
//
//	event, err := pancake.VerifyWebhook(rawBody, signatureHeader, nil)
//
// Client.Benefits supports Create, Update, Activate, Deactivate and SetProduct.
// These methods and WebhookEventData.Benefits match the product benefits
// API in the @waffo/pancake-ts 0.31.0 release candidate.
package pancake

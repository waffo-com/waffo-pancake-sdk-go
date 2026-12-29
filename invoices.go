package pancake

import "context"

// InvoicesResource gets the invoices of payments.
type InvoicesResource struct {
	http *httpClient
}

// CreateDownloadLink gets the invoice of a payment: its number, a temporary PDF
// download link, the invoice page link and the current billing details.
//
// Every successful payment has one invoice, including each subscription charge;
// refunds and disputes do not remove it. The payment must belong to one of the
// merchant's stores and to the API key's environment.
//
// Each call renders the PDF with the billing details as they are at that moment.
// DownloadURL works without signing in and expires after 1 hour, so call again
// when you need the file instead of storing the link. The PDF uses the language
// the customer saw at checkout, English when it is unknown, unsupported or
// Arabic; it cannot be chosen.
//
// An idempotency key has no effect on this endpoint, so the method takes no
// RequestOption; retrying is safe.
//
// Refusals return *Error: 404 when the payment is not found, 403 when it is in
// the other environment, 409 when it has no invoice (not successful), 503 when
// the invoice is temporarily unavailable and the call can be retried.
//
// Example:
//
//	invoice, err := client.Invoices.CreateDownloadLink(ctx, pancake.CreateInvoiceDownloadLinkParams{
//	    PaymentID: "PAY_...",
//	})
//	// invoice.DownloadURL is valid until invoice.ExpiresAt
func (r *InvoicesResource) CreateDownloadLink(ctx context.Context, p CreateInvoiceDownloadLinkParams) (*CreateInvoiceDownloadLinkResult, error) {
	if err := validateShortID("paymentId", p.PaymentID, "PAY"); err != nil {
		return nil, err
	}
	out, warnings, err := postAction[CreateInvoiceDownloadLinkResult](ctx, r.http, "/v1/actions/invoice/create-download-link", p, nil)
	if err != nil {
		return nil, err
	}
	out.Warnings = warnings
	return out, nil
}

package pancake

import (
	"context"
	"errors"
	"testing"
)

const testPaymentID = "PAY_AbCdEfGhIjKlMnOpQrStUv"

func TestInvoices_CreateDownloadLink(t *testing.T) {
	client, _, server := newSignedTestClient(t)
	server.respond = func(_ recordedRequest) (int, any) {
		return 200, map[string]any{
			"data": map[string]any{
				"paymentId":     testPaymentID,
				"invoiceNumber": "INV-202612-RSTUV",
				"downloadUrl":   "https://files.test/receipt.pdf",
				"expiresAt":     "2026-12-29T09:00:00.000Z",
				"invoiceUrl":    "https://portal.test/invoice/x?token=tok",
				"billingDetail": map[string]any{
					"name": "Jane Doe", "businessName": "Acme Inc.", "taxId": nil, "country": "US",
					"city": "San Francisco", "state": "CA", "postcode": "94105",
				},
				"revisedAt":  "2026-12-24T01:02:03.000Z",
				"buyerEmail": "customer@example.com",
			},
			"warnings": []map[string]any{{"message": "heads up", "layer": "order"}},
		}
	}

	res, err := client.Invoices.CreateDownloadLink(context.Background(), CreateInvoiceDownloadLinkParams{PaymentID: testPaymentID})
	if err != nil {
		t.Fatalf("create download link: %v", err)
	}

	for _, c := range []struct{ field, got, want string }{
		{"PaymentID", res.PaymentID, testPaymentID},
		{"InvoiceNumber", res.InvoiceNumber, "INV-202612-RSTUV"},
		{"DownloadURL", res.DownloadURL, "https://files.test/receipt.pdf"},
		{"ExpiresAt", res.ExpiresAt, "2026-12-29T09:00:00.000Z"},
		{"InvoiceURL", res.InvoiceURL, "https://portal.test/invoice/x?token=tok"},
		{"BuyerEmail", res.BuyerEmail, "customer@example.com"},
	} {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.field, c.got, c.want)
		}
	}
	bd := res.BillingDetail
	for _, c := range []struct {
		field string
		got   *string
		want  string
	}{
		{"RevisedAt", res.RevisedAt, "2026-12-24T01:02:03.000Z"},
		{"Name", bd.Name, "Jane Doe"},
		{"BusinessName", bd.BusinessName, "Acme Inc."},
		{"Country", bd.Country, "US"},
		{"City", bd.City, "San Francisco"},
		{"State", bd.State, "CA"},
		{"Postcode", bd.Postcode, "94105"},
	} {
		if c.got == nil || *c.got != c.want {
			t.Errorf("%s = %v, want %q", c.field, c.got, c.want)
		}
	}
	if bd.TaxID != nil {
		t.Errorf("TaxID = %q, want nil", *bd.TaxID)
	}
	if len(res.Warnings) != 1 || res.Warnings[0].Message != "heads up" {
		t.Errorf("Warnings = %+v, want one notice", res.Warnings)
	}

	reqs := server.requests()
	if len(reqs) != 1 {
		t.Fatalf("expected 1 request, got %d", len(reqs))
	}
	if reqs[0].Path != "/v1/actions/invoice/create-download-link" {
		t.Errorf("path = %q", reqs[0].Path)
	}
	if got, want := string(reqs[0].Body), `{"paymentId":"`+testPaymentID+`"}`; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestInvoices_CreateDownloadLink_NeverRevised(t *testing.T) {
	client, _, server := newSignedTestClient(t)
	server.respond = func(_ recordedRequest) (int, any) {
		return 200, map[string]any{"data": map[string]any{"paymentId": testPaymentID, "revisedAt": nil}}
	}

	res, err := client.Invoices.CreateDownloadLink(context.Background(), CreateInvoiceDownloadLinkParams{PaymentID: testPaymentID})
	if err != nil {
		t.Fatalf("create download link: %v", err)
	}
	if res.RevisedAt != nil {
		t.Errorf("RevisedAt = %q, want nil", *res.RevisedAt)
	}
}

func TestInvoices_CreateDownloadLink_APIErrors(t *testing.T) {
	for _, tc := range []struct {
		status  int
		message string
	}{
		{403, "Payment belongs to a different environment"},
		{404, "Payment not found"},
		{409, "No invoice available for this payment"},
		{503, "Invoice is temporarily unavailable, please retry"},
	} {
		t.Run(tc.message, func(t *testing.T) {
			client, _, server := newSignedTestClient(t)
			server.respond = func(_ recordedRequest) (int, any) {
				return tc.status, map[string]any{"data": nil, "errors": []map[string]any{{"message": tc.message, "layer": "order"}}}
			}

			_, err := client.Invoices.CreateDownloadLink(context.Background(), CreateInvoiceDownloadLinkParams{PaymentID: testPaymentID})
			var perr *Error
			if !errors.As(err, &perr) {
				t.Fatalf("expected *Error, got %T (%v)", err, err)
			}
			if perr.Status != tc.status || perr.Errors[0].Message != tc.message {
				t.Errorf("got %d %q, want %d %q", perr.Status, perr.Errors[0].Message, tc.status, tc.message)
			}
		})
	}
}

func TestInvoices_CreateDownloadLink_InvalidPaymentID(t *testing.T) {
	client, _, server := newSignedTestClient(t)
	for _, id := range []string{"", "PAY_short", "ORD_AbCdEfGhIjKlMnOpQrStUv"} {
		_, err := client.Invoices.CreateDownloadLink(context.Background(), CreateInvoiceDownloadLinkParams{PaymentID: id})
		var perr *Error
		if !errors.As(err, &perr) || perr.Errors[0].Layer != ErrorLayerSDK {
			t.Errorf("paymentId %q: expected SDK-layer *Error, got %v", id, err)
		}
	}
	if n := len(server.requests()); n != 0 {
		t.Errorf("expected no request, got %d", n)
	}
}

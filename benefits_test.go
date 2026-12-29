package pancake

import (
	"context"
	"encoding/json"
	"testing"
)

func TestBenefitsUnbindProduct(t *testing.T) {
	client, _, srv := newSignedTestClient(t)
	product := "PROD_AbCdEfGhIjKlMnOpQrStUv"
	srv.respond = func(req recordedRequest) (int, any) {
		var body map[string]any
		if err := json.Unmarshal(req.Body, &body); err != nil {
			t.Fatal(err)
		}
		id, ok := body["benefitId"]
		if !ok || id != nil || body["productId"] != product {
			t.Errorf("unexpected binding request: %v", body)
		}
		return 200, map[string]any{"data": map[string]any{"productId": product, "benefitId": nil}}
	}
	result, err := client.Benefits.SetProduct(context.Background(), SetProductBenefitParams{StoreID: "STO_AbCdEfGhIjKlMnOpQrStUv", ProductID: product})
	if err != nil {
		t.Fatal(err)
	}
	if result.ProductID != product || result.BenefitID != nil {
		t.Fatalf("unexpected result: %+v", result)
	}
}

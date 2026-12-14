package pancake

import (
	"encoding/json"
	"testing"
)

func TestCheckoutDisabledPaymentMethodsMarshal(t *testing.T) {
	cases := []struct {
		name string
		in   CheckoutDisabledPaymentMethods
		want string
	}{
		{"only test", CheckoutDisabledPaymentMethods{Test: []string{"applepay"}}, `{"test":["applepay"]}`},
		{"empty prod clears", CheckoutDisabledPaymentMethods{Prod: []string{}}, `{"prod":[]}`},
		{"both", CheckoutDisabledPaymentMethods{Test: []string{"alipay"}, Prod: []string{"card", "wechat"}}, `{"prod":["card","wechat"],"test":["alipay"]}`},
		{"none", CheckoutDisabledPaymentMethods{}, `{}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := json.Marshal(c.in)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.want {
				t.Fatalf("got %s, want %s", got, c.want)
			}
		})
	}
}

func TestCheckoutSettingsDisabledPaymentMethodsOmitted(t *testing.T) {
	got, err := json.Marshal(CheckoutSettings{})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["disabledPaymentMethods"]; ok {
		t.Fatalf("disabledPaymentMethods should be omitted when nil: %s", got)
	}
}

func TestCheckoutSettingsDisabledPaymentMethodsUnmarshal(t *testing.T) {
	var s CheckoutSettings
	if err := json.Unmarshal([]byte(`{"defaultDarkMode":false,"disabledPaymentMethods":{"test":["applepay"],"prod":[]}}`), &s); err != nil {
		t.Fatal(err)
	}
	if s.DisabledPaymentMethods == nil || len(s.DisabledPaymentMethods.Test) != 1 || s.DisabledPaymentMethods.Test[0] != "applepay" {
		t.Fatalf("unexpected test list: %+v", s.DisabledPaymentMethods)
	}
	if s.DisabledPaymentMethods.Prod == nil || len(s.DisabledPaymentMethods.Prod) != 0 {
		t.Fatalf("prod should be a non-nil empty slice: %+v", s.DisabledPaymentMethods)
	}
}

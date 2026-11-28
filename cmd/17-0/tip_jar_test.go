package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTipJarAppearsOnlyWithFourStripePaymentLinks(t *testing.T) {
	valid := map[string]string{
		"STRIPE_TIP_1_URL":     "https://buy.stripe.com/fixtureOne",
		"STRIPE_TIP_2_URL":     "https://buy.stripe.com/fixtureTwo",
		"STRIPE_TIP_5_URL":     "https://buy.stripe.com/fixtureFive",
		"STRIPE_TIP_OTHER_URL": "https://buy.stripe.com/fixtureCustom",
	}
	for _, tc := range []struct {
		name, other string
		visible     bool
	}{
		{"valid", valid["STRIPE_TIP_OTHER_URL"], true},
		{"missing", "", false},
		{"lookalike host", "https://buy.stripe.com.example.test/fixtureCustom", false},
		{"unsecured", "http://buy.stripe.com/fixtureCustom", false},
		{"test mode", "https://buy.stripe.com/test_fixtureCustom", false},
		{"credentials", "https://x@buy.stripe.com/fixtureCustom", false},
		{"query", "https://buy.stripe.com/fixtureCustom?draft=abc", false},
		{"duplicate", valid["STRIPE_TIP_2_URL"], false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range valid {
				t.Setenv(k, v)
			}
			t.Setenv("STRIPE_TIP_OTHER_URL", tc.other)
			w := httptest.NewRecorder()
			(&application{}).handler().ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
			body := w.Body.String()
			if w.Code != 200 || strings.Contains(body, `id="tip-jar"`) != tc.visible {
				t.Fatalf("wrong tip jar visibility or status %d", w.Code)
			}
			for _, dest := range valid {
				if strings.Contains(body, `href="`+dest+`"`) != tc.visible {
					t.Error("wrong checkout link visibility")
				}
			}
			if tc.visible && (!strings.Contains(body, "Tip the creator of 17–0") || !strings.Contains(body, ">Other</a>")) {
				t.Error("missing approved copy or Other option")
			}
		})
	}
}

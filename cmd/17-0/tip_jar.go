package main

import (
	"bytes"
	"html/template"
	"log"
	"os"
	"regexp"
)

// Accept only direct Stripe-hosted Payment Links, with no query or draft data.
var tipPaymentLink = regexp.MustCompile(`^https://buy\.stripe\.com/[A-Za-z0-9]+$`)

var tipJarTemplate = template.Must(template.New("tip-jar").Parse(`<details id="tip-jar" class="tip-jar">
  <summary>Tip jar</summary>
  <p>Tip the creator of 17–0. Tips are optional and help support this free game.</p>
  <div class="tip-amounts" role="group" aria-label="Tip amount (US dollars)">
    {{range .}}<a class="button secondary" href="{{.URL}}" target="_blank" rel="noopener noreferrer">{{.Label}}</a>{{end}}
  </div>
  <p class="tip-note">Checkout opens in a new tab on Stripe. Choose Other to enter your own amount there.</p>
</details>`))

func tipJarMarkup() []byte {
	links := []struct{ Label, URL string }{
		{"$1", os.Getenv("STRIPE_TIP_1_URL")},
		{"$2", os.Getenv("STRIPE_TIP_2_URL")},
		{"$5", os.Getenv("STRIPE_TIP_5_URL")},
		{"Other", os.Getenv("STRIPE_TIP_OTHER_URL")},
	}
	seen := make(map[string]bool, len(links))
	for _, link := range links {
		if link.URL != "" {
			seen[link.URL] = true
		}
	}
	if len(seen) == 0 {
		return nil
	}
	if len(seen) != len(links) {
		log.Print("tip jar disabled: four distinct Stripe Payment Links are required")
		return nil
	}
	for _, link := range links {
		if !tipPaymentLink.MatchString(link.URL) {
			log.Print("tip jar disabled: invalid Stripe Payment Link")
			return nil
		}
	}
	var markup bytes.Buffer
	if err := tipJarTemplate.Execute(&markup, links); err != nil {
		log.Print("tip jar disabled: unable to render payment links")
		return nil
	}
	return markup.Bytes()
}

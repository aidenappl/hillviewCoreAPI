package courier

import "strings"

// GenericTemplate is the template every HillviewTV email sends: the hillview org's
// template `generic` in Courier (courier-api starters/generic). The app has no template of
// that slug, so Courier resolves the org's. Its variables are in that starter's README;
// emails.Brand sets the HillviewTV look.
const GenericTemplate = "generic"

// NewsletterGroup is the Courier unsubscribe group for newsletter mail (bulk): Courier adds
// List-Unsubscribe and the footer links, and suppresses whoever unsubscribed. The video API
// owns sign-ups and unsubscribes; Core sends upload alerts in it.
const NewsletterGroup = "newsletter"

// CourierGroups are the unsubscribe groups courier-sync puts into Courier. The video API's
// courier-sync owns `newsletter` (it's the same Courier app): Core syncs none.
var CourierGroups = []CourierGroup{}

// RESTBase is Courier's API root from its SendGrid-compat URL
// (https://courier.appleby.cloud/compat/sendgrid → https://courier.appleby.cloud).
func RESTBase(compatURL string) string {
	return strings.TrimSuffix(strings.TrimRight(compatURL, "/"), "/compat/sendgrid")
}

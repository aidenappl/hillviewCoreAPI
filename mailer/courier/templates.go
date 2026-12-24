package courier

import "strings"

// GenericTemplate is the template every HillviewTV email sends: the hillview org's
// template `generic` in Courier (courier-api starters/generic). The app has no template of
// that slug, so Courier resolves the org's. Its variables are in that starter's README;
// emails.Brand sets the HillviewTV look.
const GenericTemplate = "generic"

// CourierGroups are the unsubscribe groups courier-sync puts into Courier (none: Core sends
// only transactional admin alerts).
var CourierGroups = []CourierGroup{}

// RESTBase is Courier's API root from its SendGrid-compat URL
// (https://courier.appleby.cloud/compat/sendgrid → https://courier.appleby.cloud).
func RESTBase(compatURL string) string {
	return strings.TrimSuffix(strings.TrimRight(compatURL, "/"), "/compat/sendgrid")
}

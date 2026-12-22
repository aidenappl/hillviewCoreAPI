package courier

import _ "embed"

// NewUploadTemplateID is the template routers/handleCreateVideo sends to admins when a
// student uploads a video. It's SendGrid's id; Courier holds the same template under that
// slug (SendGrid's copy can't be imported: the key is dead).
const NewUploadTemplateID = "d-75bbe45074674af6b480110344af7091"

// Variables: title, full_name, body (HTML; newlines kept), action_button_url, and optionally
// action_button_text.
//
//go:embed templates/new-upload-alert.html
var newUploadHTML string

// CourierGroups are the unsubscribe groups courier-sync puts into Courier (none: Core sends
// only transactional admin alerts).
var CourierGroups = []CourierGroup{}

// CourierTemplates are the templates courier-sync puts into Courier and publishes.
var CourierTemplates = []CourierTemplate{
	{Slug: NewUploadTemplateID, Name: "New upload alert", Subject: "{{title}}", HTML: newUploadHTML},
}

package namefilter

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const maxDeviceRunes = 80

var (
	deviceName = regexp.MustCompile(`^[\p{L}\p{M}\p{N} ()\[\]\-–_.,'’+/&#:®™©·]*$`)
	webAddress = regexp.MustCompile(`(?i)://|www\.|[\p{L}\p{N}-]\.(app|biz|cc|co|com|dev|gg|info|io|link|live|ly|me|net|org|ru|shop|site|to|top|tv|uk|us|xyz)([^\p{L}\p{N}]|$)`)
	notASCII   = regexp.MustCompile(`[^A-Za-z0-9]+`)
)

// DisplayDevice is the device name shown beside a score. A name that is not a
// device's, or that a player could not have, is shown as "Controller". What was
// sent stays in the database.
func DisplayDevice(label string) string {
	if utf8.RuneCountInString(label) > maxDeviceRunes || !deviceName.MatchString(label) || webAddress.MatchString(label) ||
		Rejects(strings.TrimSpace(notASCII.ReplaceAllString(label, " "))) {
		return "Controller"
	}
	return label
}

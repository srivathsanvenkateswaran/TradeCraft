package layouts

import "crypto/rand"

const idChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// read fills b with random bytes. A variable for the tests.
var read = rand.Read

// NewID is eight letters and digits from crypto/rand, drawn again while taken says the id is in use. A nil
// taken takes the first.
func NewID(taken func(id string) bool) string {
	for {
		id := make([]byte, 0, 8)
		for len(id) < cap(id) {
			var b [16]byte
			read(b[:]) // crypto/rand's Read doesn't fail
			for _, x := range b {
				// 248 is the most of the 256 values that the 62 characters share evenly.
				if x < 248 && len(id) < cap(id) {
					id = append(id, idChars[int(x)%len(idChars)])
				}
			}
		}
		if taken == nil || !taken(string(id)) {
			return string(id)
		}
	}
}

// ValidID is whether id can be a layout's id in a page's address, /app/chart/<id>/: 1 to 32 letters and digits.
// NewID's are 8 of them; one that a file has otherwise is a layout all the same, without an address.
func ValidID(id string) bool {
	if id == "" || len(id) > 32 {
		return false
	}
	for _, r := range id {
		if !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9') {
			return false
		}
	}
	return true
}

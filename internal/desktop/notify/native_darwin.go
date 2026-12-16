package notify

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework UserNotifications
#include <stdlib.h>

int tcBundled(void);
int tcAuthorize(double wait);
int tcPost(const char *title, const char *body, double wait);
*/
import "C"

import (
	"errors"
	"strings"
	"unsafe"
)

// How long the centre's answers are waited for, in seconds. The user may take a while over the question.
const (
	authorizeWait = 120
	postWait      = 10
)

func bundled() bool   { return C.tcBundled() != 0 }
func authorize() bool { return C.tcAuthorize(C.double(authorizeWait)) != 0 }

func post(title, body string) error {
	ct, cb := C.CString(strings.ToValidUTF8(title, "")), C.CString(strings.ToValidUTF8(body, ""))
	defer C.free(unsafe.Pointer(ct))
	defer C.free(unsafe.Pointer(cb))
	if C.tcPost(ct, cb, C.double(postWait)) != 0 {
		return errors.New("notify: the notification centre didn't take the notification")
	}
	return nil
}

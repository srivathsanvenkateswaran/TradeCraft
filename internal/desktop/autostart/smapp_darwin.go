package autostart

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework ServiceManagement

int tcSMUsable(void);
int tcSMStatus(void);
int tcSMRegister(int on);
int tcSMOpenSettings(void);
*/
import "C"

import "errors"

// SMAppServiceStatus's values that matter here.
const (
	smNotRegistered    = 0
	smEnabled          = 1
	smRequiresApproval = 2
)

// appService is SMAppService.mainApp. Tests replace mainApp: none may register the test binary.
type appService struct {
	usable       func() bool
	status       func() int
	register     func() error
	unregister   func() error
	openSettings func() error // System Settings › General › Login Items
}

var mainApp = appService{
	usable: func() bool { return C.tcSMUsable() != 0 },
	status: func() int { return int(C.tcSMStatus()) },
	register: func() error {
		if C.tcSMRegister(1) != 0 {
			return errors.New("the system didn't take TradeCraft as a login item")
		}
		return nil
	},
	unregister: func() error {
		if C.tcSMRegister(0) != 0 {
			return errors.New("the system didn't take TradeCraft off its login items")
		}
		return nil
	},
	openSettings: func() error {
		if C.tcSMOpenSettings() != 0 {
			return errors.New("System Settings couldn't be opened at Login Items")
		}
		return nil
	},
}

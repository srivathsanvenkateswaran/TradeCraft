// SMAppService.mainApp: launch at login for TradeCraft's .app on macOS 13 and later (smapp_darwin.go).

#import <Foundation/Foundation.h>
#import <ServiceManagement/ServiceManagement.h>

// tcSMUsable is whether the process is a .app's with a bundle identifier, on macOS 13 or later.
int tcSMUsable(void) {
	@autoreleasepool {
		if (@available(macOS 13.0, *)) {
			NSBundle *b = [NSBundle mainBundle];
			NSString *bid = [b bundleIdentifier];
			return bid != nil && [bid length] > 0 && [[b bundlePath] hasSuffix:@".app"];
		}
		return 0;
	}
}

// tcSMStatus is SMAppServiceStatus: 0 not registered, 1 enabled, 2 requires approval, 3 not found.
int tcSMStatus(void) {
	@autoreleasepool {
		if (@available(macOS 13.0, *)) {
			return (int)[[SMAppService mainAppService] status];
		}
		return 3;
	}
}

// tcSMOpenSettings opens System Settings › General › Login Items: 0 when it did.
int tcSMOpenSettings(void) {
	@autoreleasepool {
		if (@available(macOS 13.0, *)) {
			[SMAppService openSystemSettingsLoginItems];
			return 0;
		}
		return 1;
	}
}

// tcSMRegister registers (on) or unregisters the app: 0 when it worked.
int tcSMRegister(int on) {
	@autoreleasepool {
		if (@available(macOS 13.0, *)) {
			NSError *err = nil;
			BOOL ok = on ? [[SMAppService mainAppService] registerAndReturnError:&err]
			             : [[SMAppService mainAppService] unregisterAndReturnError:&err];
			return ok ? 0 : 1;
		}
		return 1;
	}
}

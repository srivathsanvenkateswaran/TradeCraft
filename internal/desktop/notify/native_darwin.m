// The macOS notification centre, for a TradeCraft that runs from its .app (native_darwin.go).

#import <Foundation/Foundation.h>
#import <UserNotifications/UserNotifications.h>

// tcBundled is whether the process is a bundle's with an identifier: UNUserNotificationCenter raises an
// exception in a process that isn't.
int tcBundled(void) {
	@autoreleasepool {
		NSString *bid = [[NSBundle mainBundle] bundleIdentifier];
		return bid != nil && [bid length] > 0;
	}
}

// tcAuthorize asks for alerts and sounds, and waits for the answer at most wait seconds: 1 when granted.
int tcAuthorize(double wait) {
	@autoreleasepool {
		__block int granted = 0;
		dispatch_semaphore_t done = dispatch_semaphore_create(0);
		UNUserNotificationCenter *c = [UNUserNotificationCenter currentNotificationCenter];
		[c requestAuthorizationWithOptions:(UNAuthorizationOptionAlert | UNAuthorizationOptionSound)
			completionHandler:^(BOOL ok, NSError *err) {
				granted = ok && err == nil;
				dispatch_semaphore_signal(done);
			}];
		if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, (int64_t)(wait * NSEC_PER_SEC))) != 0) {
			return 0;
		}
		return granted;
	}
}

// tcPost shows a notification and waits for the centre to take it, at most wait seconds: 0 when it did.
int tcPost(const char *title, const char *body, double wait) {
	@autoreleasepool {
		UNMutableNotificationContent *content = [[UNMutableNotificationContent alloc] init];
		content.title = [NSString stringWithUTF8String:title];
		content.body = [NSString stringWithUTF8String:body];
		NSString *ident = [[NSUUID UUID] UUIDString];
		UNNotificationRequest *req = [UNNotificationRequest requestWithIdentifier:ident content:content trigger:nil];
		__block int failed = 1;
		dispatch_semaphore_t done = dispatch_semaphore_create(0);
		[[UNUserNotificationCenter currentNotificationCenter] addNotificationRequest:req
			withCompletionHandler:^(NSError *err) {
				failed = err != nil;
				dispatch_semaphore_signal(done);
			}];
		if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, (int64_t)(wait * NSEC_PER_SEC))) != 0) {
			return 1;
		}
		return failed;
	}
}

package notify

func osNotifier() notifier { return busNotifier{object: sessionNotifications} }

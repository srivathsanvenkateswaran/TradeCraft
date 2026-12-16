package notify

func osNotifier() notifier { return macNotifier{run: runProgram} }

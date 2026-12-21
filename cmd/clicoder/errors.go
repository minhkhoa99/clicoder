package main

import "errors"

var (
	// errBadSessionID means --resume named something that is not a bare session id.
	errBadSessionID = errors.New("session id must be a bare name, not a path")

	// errSessionSetting means a flag tried to change a resumed session's model or effort.
	errSessionSetting = errors.New("model and effort are fixed per session; start a new session to change them")

	// errBadPick means the answer to the session picker is not one of the listed numbers.
	errBadPick = errors.New("not a listed session number")

	// errBusy means a provider or model change came while a turn runs, which reads them.
	errBusy = errors.New("a turn is running; try again when it ends")

	// errTurnRunning means a turn did not stop in time on quit, so its session log was left to it.
	errTurnRunning = errors.New("a turn was still running; its session log was not closed")

	// errDenied means a "!" command matched the harness deny list.
	errDenied = errors.New("denied by the deny list")
)

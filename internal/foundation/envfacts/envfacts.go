// Package envfacts holds the fixed paths of the original Linux server.
//
// They are fallbacks: configuration and discovery override them. Keeping one
// definition avoids the same literal drifting between the web console, the
// config generator and service discovery.
package envfacts

const (
	RootRun    = "/root/run"
	RootStop   = "/root/stop"
	GameRoot   = "/home/neople"
	GameBinary = GameRoot + "/game/df_game_r"
)

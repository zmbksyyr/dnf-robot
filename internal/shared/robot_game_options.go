package shared

// EnsureRobotGameOptionsSQL seeds the default options saved by the game client.
// The 72-byte option payload allows party and guild invitations. Existing
// records with either malformed historical default are repaired on login.
const EnsureRobotGameOptionsSQL = "INSERT INTO taiwan_login.member_game_option " +
	"(m_id, option_1, option_2, option_3, shortcut_emoticon) VALUES (?, " +
	"X'48000000789C63646064F85FCFCC90028408F0BF9E9181112C0382CC50B117CC20F114A038023042210009AC0C9B', '', '', " +
	"X'10020000789C636018058319686115D5C62AAA83555417ABA81E56517D06003C02010C') " +
	"ON DUPLICATE KEY UPDATE option_1 = IF(option_1 IN (" +
	"X'048000000789C63646064F85FCFCC90028408F0BF9E9181112C038023042210009AC0C9B', " +
	"X'048000000789C63646064F85FCF90028408F0BF9E9181112C0382CC50B117CC20F114A038023042210009AC0C9'), " +
	"VALUES(option_1), option_1)"

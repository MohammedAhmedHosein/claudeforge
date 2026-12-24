package setup

import "github.com/MohammedAhmedHosein/steelgate/internal/settings"

// Rules are the permission rules Steelgate owns: a second layer behind the guard hook that holds
// even when the hook cannot run. Allow rules cover steelgate commands that change nothing; one of
// them, `catalog search`, may reach skills.sh with a few checked words when the user has turned
// online search on. Reading an online skill or unlocking a restricted one always asks.
func Rules() settings.Desired {
	return settings.Desired{Permissions: map[string][]string{
		"allow": {
			"Bash(steelgate catalog search *)", "Bash(steelgate catalog show *)", "Bash(steelgate catalog status)",
			"Bash(steelgate map)", "Bash(steelgate map *)", "Bash(steelgate gate detect*)", "Bash(steelgate gate report*)",
			"Bash(steelgate status)", "Read(~/.steelgate/catalog/**)", "Read(~/.steelgate/outputs/**)",
			// the former name runs the same program until 0.5.0
			"Bash(claudeforge catalog search *)", "Bash(claudeforge catalog show *)", "Bash(claudeforge catalog status)",
			"Bash(claudeforge map)", "Bash(claudeforge map *)", "Bash(claudeforge gate detect*)", "Bash(claudeforge gate report*)",
			"Bash(claudeforge status)",
		},
		"ask": {
			"Bash(railway up*)", "Bash(railway redeploy*)", "Bash(railway down*)", "Bash(terraform apply*)", "Bash(terraform destroy*)",
			"Bash(kubectl delete *)", "Bash(npm publish*)", "Bash(git push --force*)", "Bash(git push -f *)", "Bash(dropdb *)",
			"Edit(//**/.env.production*)",
			"Bash(steelgate catalog show *-online*)", "Bash(steelgate catalog *-online* show *)", "Bash(steelgate catalog *-authorized*)", "Bash(steelgate catalog online on*)",
			// the former name runs the same program until 0.5.0
			"Bash(claudeforge catalog show *-online*)", "Bash(claudeforge catalog *-online* show *)", "Bash(claudeforge catalog *-authorized*)", "Bash(claudeforge catalog online on*)",
		},
		"deny": {
			"Bash(rm -rf /)", "Bash(rm -rf ~)", "Bash(rm -rf ~/)", "Bash(rm -rf $HOME)",
			"Bash(git push --force origin main)", "Bash(git push --force origin master)", "Bash(git push -f origin main)", "Bash(git push -f origin master)",
			"Bash(claude *--dangerously-skip-permissions*)",
			"Read(~/.ssh/id_rsa)", "Read(~/.ssh/id_ed25519)", "Read(~/.ssh/id_ecdsa)", "Read(~/.aws/credentials)", "Read(~/.netrc)",
		},
	}}
}

package guard

import (
	"regexp"
	"strings"

	"github.com/MohammedAhmedHosein/steelgate/internal/shell"
)

type askRule struct {
	pattern *regexp.Regexp
	reason  string
}

func r(pattern, reason string) askRule { return askRule{regexp.MustCompile(pattern), reason} }

// ask maps a program to the subcommands that need the user's approval.
var ask = map[string]askRule{
	"railway":          r(`^(up|deploy|redeploy|down|delete|remove|restart|scale|link --environment prod\w*|variables? (set|--set|delete)|environment (delete|new))\b|--set\b`, "changes a Railway deployment"),
	"vercel":           r(`--prod\b|^(promote|rollback|rm|remove|env (add|rm)|alias)\b`, "changes production on Vercel"),
	"netlify":          r(`^deploy\b.*--prod|^(sites:delete|env:set)`, "changes production on Netlify"),
	"wrangler":         r(`^(deploy|publish|delete|rollback|pages (deploy|publish|project delete)|versions deploy|secret (put|delete)|(kv|r2|d1|queues)\b.*\b(delete|execute.*--remote|migrations apply.*--remote))\b`, "changes live Cloudflare resources"),
	"cf":               r(`^(deploy|delete)\b|\bdelete\b`, "changes live Cloudflare resources"),
	"fly":              r(`^(deploy|destroy|apps destroy|secrets (set|unset)|scale|machine (destroy|stop))\b`, "changes a Fly.io app"),
	"heroku":           r(`^(apps:destroy|config:set|config:unset|pg:reset|ps:scale|releases:rollback|container:release)`, "changes a Heroku app"),
	"firebase":         r(`^(deploy|firestore:delete|database:(remove|set)|hosting:disable)`, "changes live Firebase resources"),
	"supabase":         r(`^(db (push|reset)|functions deploy|projects delete|secrets set|migration (up|repair))`, "changes a Supabase project"),
	"terraform":        r(`^(apply|destroy|import|state (rm|mv|push)|taint|workspace delete)\b`, "changes infrastructure"),
	"pulumi":           r(`^(up|destroy|cancel|state)\b`, "changes infrastructure"),
	"cdk":              r(`^(deploy|destroy)\b`, "changes AWS infrastructure"),
	"serverless":       r(`^(deploy|remove|rollback)\b`, "changes a serverless deployment"),
	"helm":             r(`^(install|upgrade|uninstall|delete|rollback)\b`, "changes a Kubernetes release"),
	"docker":           r(`^(push|system prune|volume (rm|prune)|(image|container) prune -a|compose .*\bdown\b.*(\s-v\b|--volumes)|stack (deploy|rm)|service (update|rm))`, "publishes an image or removes data"),
	"gh":               r(`^(pr merge|release (create|delete|edit)|repo (delete|archive|edit)|workflow run|secret (set|delete)|variable (set|delete)|api .*(-X|--method)[ =]?(DELETE|PUT|PATCH|POST))\b`, "changes the GitHub repository"),
	"npm":              r(`^(publish|unpublish|deprecate|dist-tag|config set strict-ssl false)\b`, "publishes a package or weakens TLS"),
	"eas":              r(`^(submit|update|build.*--profile[ =]prod\w*)\b`, "ships a mobile release"),
	"eb":               r(`^(deploy|terminate|setenv|scale)\b`, "changes an AWS application"),
	"fastlane":         r(`\b(release|deploy|upload\w*|deliver|supply|production|beta)\b`, "ships a mobile release"),
	"kamal":            r(`^(deploy|rollback|remove|redeploy|env push|app (stop|remove))\b`, "changes a Kamal deployment"),
	"cap":              r(`\bdeploy\b`, "runs a Capistrano deploy"),
	"sam":              r(`^(deploy|delete|sync)\b`, "changes an AWS SAM stack"),
	"cargo":            r(`^(publish|yank|owner)\b`, "publishes a Rust crate"),
	"twine":            r(`^upload\b`, "publishes a Python package"),
	"gem":              r(`^(push|yank)\b`, "publishes a Ruby gem"),
	"poetry":           r(`^publish\b`, "publishes a Python package"),
	"uv":               r(`^publish\b`, "publishes a Python package"),
	"dotnet":           r(`^nuget (push|delete)\b`, "publishes a NuGet package"),
	"dropdb":           r(``, "drops a database"),
	"prisma":           r(`^(migrate (reset|deploy|resolve)|db (push|execute))\b`, "changes a database schema"),
	"drizzle-kit":      r(`^(push|drop|migrate)\b`, "changes a database schema"),
	"knex":             r(`^migrate:(latest|rollback|up|down)\b`, "changes a database schema"),
	"sequelize":        r(`^db:(drop|migrate)`, "changes a database schema"),
	"typeorm":          r(`\b(schema:drop|schema:sync|migration:revert|migration:run|query)\b`, "changes a database schema"),
	"flyway":           r(`\b(clean|migrate|repair|undo)\b`, "changes a database schema"),
	"liquibase":        r(`\b(update|drop-?all|rollback)\b`, "changes a database schema"),
	"alembic":          r(`^(upgrade|downgrade|stamp)\b`, "changes a database schema"),
	"redis-cli":        r(`(?i)\b(flushall|flushdb|config set|shutdown)\b`, "clears or reconfigures Redis"),
	"ansible-playbook": r(``, "changes remote machines"),
}

var aliases = map[string]string{"sequelize-cli": "sequelize", "typeorm-ts-node-commonjs": "typeorm", "typeorm-ts-node-esm": "typeorm", "flyctl": "fly",
	"tofu": "terraform", "sls": "serverless", "oc": "kubectl", "pnpm": "npm", "yarn": "npm", "bun": "npm", "podman": "docker"}

// localOK: migration commands that are routine against a local database.
var localOK = map[string]func(string) bool{
	"prisma": func(s string) bool {
		return strings.HasPrefix(s, "migrate deploy") || (strings.HasPrefix(s, "db push") && !strings.Contains(s, "accept-data-loss") && !strings.Contains(s, "force-reset"))
	},
	"knex":        regexp.MustCompile(`^migrate:(latest|up)`).MatchString,
	"alembic":     regexp.MustCompile(`^upgrade`).MatchString,
	"flyway":      regexp.MustCompile(`\bmigrate\b`).MatchString,
	"drizzle-kit": regexp.MustCompile(`^(push|migrate)`).MatchString,
	"sequelize": func(s string) bool {
		return strings.HasPrefix(s, "db:migrate") && !strings.HasPrefix(s, "db:migrate:undo")
	},
	"typeorm": regexp.MustCompile(`migration:run`).MatchString,
}

// cloud CLIs are judged by their verb, not by resource names (an id like "create-order" is not a change).
var cloud = map[string]string{"aws": "changes AWS resources", "kubectl": "changes a Kubernetes cluster", "gcloud": "changes Google Cloud resources", "az": "changes Azure resources"}

var (
	cloudValues = set("--profile --region --output --endpoint-url --query --color -n --namespace --context --cluster --user --kubeconfig -l --selector -o -c --container --project --subscription -g --resource-group --format --zone --account --configuration")
	awsChange   = regexp.MustCompile(`^(delete|terminate|remove|put|update|modify|stop|reboot|create|deploy|detach|revoke|purge|rm|rb|mv|restore|reset|disable|attach|replace|batch-(write|delete)|deregister|cancel)(-|$)`)
	kubeChange  = set("apply create delete replace patch edit scale drain cordon uncordon taint set label annotate expose run exec cp autoscale")
	gcloudVerbs = set("deploy delete update create stop reset restore import add-iam-policy-binding remove-iam-policy-binding set-iam-policy resize patch")
	azVerbs     = set("delete create update stop restart purge deploy set swap config-zip up start import")
)

func cloudChange(name string, args []string) bool {
	var words []string
	skip := false
	for _, a := range args {
		switch {
		case skip:
			skip = false
		case strings.HasPrefix(a, "-"):
			skip = cloudValues[a]
		default:
			words = append(words, a)
		}
	}
	switch name {
	case "aws":
		op := ""
		if len(words) > 1 {
			op = words[1]
		}
		return awsChange.MatchString(op) || (len(words) > 1 && words[0] == "s3" && words[1] == "sync" && contains(args, "--delete"))
	case "kubectl":
		return len(words) > 0 && (kubeChange[words[0]] || (words[0] == "rollout" && len(words) > 1 && (words[1] == "undo" || words[1] == "restart")))
	case "az":
		if len(words) > 1 && words[0] == "account" && words[1] == "set" {
			return false
		}
		for _, w := range words {
			if azVerbs[w] {
				return true
			}
		}
	case "gcloud":
		for _, w := range words {
			if gcloudVerbs[w] {
				return true
			}
		}
	}
	return false
}

// steelgateAsk decides `steelgate catalog ...`: reading an online skill pulls third-party
// instructions into the session, --authorized unlocks offensive-security skills, and turning online
// search on sends words to skills.sh; all three are the user's call, and so is pointing the catalog
// at another settings folder or skill server, or arguments only known at run time. Flags are read the way Go's
// flag package reads them: one or two dashes, anywhere, with or without =value.
func steelgateAsk(args, assignments []string) string {
	if len(args) > 0 && (args[0] == "uninstall" || (args[0] == "rollback" && strings.Contains(strings.Join(args, " "), "across-rename"))) {
		return "switches Steelgate off (its guard and checks stop until it is installed again)"
	}
	if len(args) > 0 && (args[0] == "update" || args[0] == "install" || args[0] == "setup") {
		for _, a := range assignments {
			if forgeLocation(a) {
				return "takes Steelgate itself from another source or folder"
			}
		}
	}
	if len(args) == 0 || args[0] != "catalog" {
		return ""
	}
	for _, a := range args {
		if strings.ContainsAny(a, "$`{}*?[") || strings.Contains(a, shell.Runtime) {
			return "has catalog arguments that are only known when it runs"
		}
	}
	for _, a := range assignments {
		if forgeLocation(a) {
			return "points the catalog at other settings or another skill server"
		}
	}
	var positional []string
	online, authorized := false, false
	for i := 1; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			positional = append(positional, a)
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		on := !hasValue || !(value == "false" || value == "0" || value == "f" || value == "F" || value == "FALSE" || value == "False")
		switch name {
		case "online":
			online = on
		case "authorized":
			authorized = on
		case "tag", "from", "limit":
			if !hasValue {
				i++ // the next word is this flag's value
			}
		}
	}
	switch {
	case authorized:
		return "unlocks a restricted skill"
	case online && len(positional) > 0 && positional[0] == "show":
		return "reads a third-party skill from the internet"
	case len(positional) > 1 && positional[0] == "online" && positional[1] == "on":
		return "turns online skill search on"
	}
	return ""
}

// forgeLocation reports an assignment that moves Steelgate's settings, skill server, download source,
// plugin source or program (under either name). Names are
// compared without case because Windows treats environment names that way.
func forgeLocation(assignment string) bool {
	name, _, _ := strings.Cut(strings.ToUpper(assignment), "=")
	if name == "HOME" || name == "USERPROFILE" {
		return true
	}
	for _, prefix := range []string{"STEELGATE_", "CLAUDEFORGE_"} {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		switch strings.TrimPrefix(name, prefix) {
		case "HOME", "SKILLS_URL", "BASE_URL", "API_URL", "MARKETPLACE", "BIN":
			return true
		}
	}
	return false
}

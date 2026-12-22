package catalog

import (
	"regexp"
	"strings"
)

var stop = toSet(`a an and any are as at be been but by can could do does for from get give had has have help how i if in into is it its
just let like make me my need new no not now of on or our please should skill skills so some that the their them then
there these this to up us use used user users using want was we what when where which will with work would you your
also all brother check file files thing things one two more about project code app add create build write using based
via task tasks guide best practice practices expert include includes including ensure provide provides across`)

var aliases = map[string]string{"k8s": "kubernetes", "postgres": "postgresql", "ts": "typescript", "js": "javascript", "py": "python", "nextjs": "next",
	"nodejs": "node", "tf": "terraform", "gha": "actions", "ws": "websocket", "websockets": "websocket", "springboot": "spring",
	"golang": "go", "reactjs": "react", "vuejs": "vue", "dotnet": "net", "authn": "authentication", "auth": "authentication",
	"db": "database", "perf": "performance", "a11y": "accessibility", "i18n": "internationalization", "debugging": "debug"}

// tech words: a skill named after a technology the query does not mention is rarely the right one.
var tech = toSet(`react vue angular svelte next nuxt astro remix expo flutter swift swiftui kotlin android ios java spring rust go golang python django fastapi flask
ruby rails php laravel wordpress shopify odoo magento net dotnet csharp azure aws gcp gcloud firebase supabase neon upstash cloudflare vercel netlify
stripe paypal twilio salesforce hubspot jira notion slack discord telegram linkedin twitter figma canva langchain langgraph openai gemini codex cursor
huggingface mongodb mysql postgresql redis sqlite oracle snowflake databricks dbt kafka rabbitmq elasticsearch kubernetes terraform ansible helm
unity godot unreal makepad electron tauri graphql grpc prisma drizzle fp effect x402 solidity ethereum solana gltf ffmpeg remotion gpu cuda`)

func toSet(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}

var wordPattern = regexp.MustCompile(`[a-z][a-z0-9+#]*|\d+[a-z]+\w*`)
var dotJS = regexp.MustCompile(`([a-z])\.(js)\b`)

// Tokens splits text into search terms: lower case, aliases applied, simple plurals folded, stop words dropped.
func Tokens(text string) []string {
	text = dotJS.ReplaceAllString(strings.ToLower(text), "$1$2")
	var out []string
	for _, word := range wordPattern.FindAllString(text, -1) {
		if a, ok := aliases[word]; ok {
			word = a
		}
		if len(word) > 4 && !tech[word] && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") && !strings.HasSuffix(word, "us") && !strings.HasSuffix(word, "is") {
			word = word[:len(word)-1]
			if a, ok := aliases[word]; ok {
				word = a
			}
		}
		if len(word) > 1 && !stop[word] {
			out = append(out, word)
		}
	}
	return out
}

// Frontmatter returns the top-level keys of a SKILL.md header (enough YAML for name, description and flags).
func Frontmatter(text string) map[string]string {
	if !strings.HasPrefix(text, "---") {
		return nil
	}
	end := regexp.MustCompile(`\n---\s*(\n|$)`).FindStringIndex(text)
	if end == nil {
		return nil
	}
	fields, key := map[string]string{}, ""
	keyLine := regexp.MustCompile(`^([A-Za-z_][\w-]*):\s*(.*)$`)
	for _, line := range strings.Split(text[3:end[0]], "\n") {
		if m := keyLine.FindStringSubmatch(line); m != nil {
			key = m[1]
			value := strings.TrimSpace(m[2])
			if regexp.MustCompile(`^[|>][+-]?$`).MatchString(value) {
				value = ""
			}
			fields[key] = strings.Trim(value, `'"`)
		} else if key != "" && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			fields[key] = strings.TrimSpace(fields[key] + " " + strings.TrimSpace(line))
		}
	}
	return fields
}

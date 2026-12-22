package handlers

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/MohammedAhmedHosein/claudeforge/internal/catalog"
	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/history"
	"github.com/MohammedAhmedHosein/claudeforge/internal/hook"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

var (
	critical = regexp.MustCompile(`(?i)\b(payments?|billing|checkout|refunds?|stripe|authentication|authorization|oauth|sso|jwt|passwords?|log-?in|sign-?in|rbac|permissions?|encrypt\w*|personal data|pii|gdpr|prod(uction)? (database|db|infra\w*|data|deploy\w*)|deploy\w* (it |this )?to prod\w*|financial|bank\w*|wallet)\b`)
	advanced = regexp.MustCompile(`(?i)\b(architect\w*|microservices?|refactor (the )?(whole|entire|module|service)|migrations?|schema change|websockets?|sse|webhooks?|real-?time|message queue|kafka|rabbitmq|concurren\w*|race condition|distributed|multi-?tenant|integrat(e|ion) with|zero[- ]downtime|kubernetes|terraform)\b`)
	// work verbs in any inflection (adds, added, adding, updates), plus symptoms of trouble
	work = regexp.MustCompile(`(?i)\b(add|build|built|implement|create|make|made|fix|debug|change|update|refactor|migrate|design|review|optimi[sz]e|improve|secure|test|deploy|integrate|set ?up|write|wrote|written|convert|upgrade|remove|delete|investigate|audit|scale|configure|generate|plan|develop|package|publish|automate|harden|prepare|analy[sz]e|organi[sz]e|validate|verify|slow|broken|fail|failing|error|bug|crash\w*|leak\w*)(s|es|d|ed|ing)?\b`)
	// Words that are also nouns ("which model", "the release") count as a request: at the start of
	// the prompt or a sentence, or after please, let's, can you, now, next, need to and the like.
	request = regexp.MustCompile(`(?i)(^|[.!?:]\s+|\b(please|let'?s|let us|can you|could you|would you|help me|i want to|i need to|i'?d like you to|we need to|need to|needs to|we should|should|go ahead and|now|then|next)\s+)(model|draft|document|structure|tune|launch|ship|release|handle|manage|monitor|schedule|support|port)\b`)
	// "Porting the payments module to Go": the -ing form opening a sentence, unless it is a question.
	gerund = regexp.MustCompile(`(?i)(^|[.!:]\s+)(modell?|draft|document|structur|tun|launch|shipp|releas|handl|manag|monitor|schedul|support|port)ing\s+\S+\s+\S+`)
	small  = regexp.MustCompile(`(?i)\b(typo|grammar|spelling|rename|wording|rephrase|translate this|what is|what does|explain|how do i|thanks|thank you|again|re-?run|retry)\b`)
)

// Score floors calibrated on the real catalog (v22.9.0, about 3,600 approved skills) and a
// typical set of about 100 installed skills: below them, suggestions were mostly noise.
const libraryFloor, nativeFloor = 11.0, 7.4

func init() {
	hook.Register("user-prompt-submit", hook.Handler{Name: "skill-routing", Order: 20, Run: routePrompt})
}

func routePrompt(ctx *hook.Context) (*hook.Result, error) {
	prompt := strings.TrimSpace(ctx.In.Prompt)
	if len(prompt) < 15 || strings.HasPrefix(prompt, "/") || strings.HasPrefix(prompt, "!") || strings.HasPrefix(prompt, "<") ||
		!(work.MatchString(prompt) || request.MatchString(prompt) || (gerund.MatchString(prompt) && !strings.HasSuffix(strings.TrimSpace(prompt), "?"))) || (small.MatchString(prompt) && len(prompt) < 200) {
		return nil, nil
	}
	if len(prompt) > 1500 {
		prompt = prompt[:1500]
	}
	db, err := store.Open(store.Path(ctx.ForgeHome))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var lines []string
	if err := catalog.RefreshNative(db, env.ClaudeDir(ctx.Getenv), false); err == nil {
		hits, _ := catalog.Search(db, "native", prompt, 3, false)
		if good := catalog.Confident(hits, prompt, nativeFloor); len(good) > 0 {
			names := make([]string, len(good))
			for i, h := range good {
				names[i] = h.ID
			}
			lines = append(lines, "Installed skills matching this prompt: "+strings.Join(names, ", ")+".")
		}
	}
	libraryFound := false
	if active := db.Get("catalog.active"); active != "" {
		hits, _ := catalog.Search(db, "catalog:"+active, prompt, 3, false)
		if good := catalog.Confident(hits, prompt, libraryFloor); len(good) > 0 {
			libraryFound = true
			parts := make([]string, len(good))
			for i, h := range good {
				desc := h.Description
				if len(desc) > 70 {
					desc = desc[:70]
				}
				parts[i] = fmt.Sprintf("%s (%s)", h.ID, strings.TrimSpace(desc))
			}
			lines = append(lines, "Reviewed catalog skills matching it, for gaps the installed ones leave (`claudeforge catalog show <id>`): "+strings.Join(parts, "; ")+".")
		}
	}
	if len(lines) == 0 && !libraryFound && history.LoadConfig(ctx.ForgeHome).Online.SkillsSh {
		// The user opted in: offer skills.sh for the gap. Claude picks a few search words, so
		// the prompt itself never leaves the computer.
		lines = append(lines, "No reviewed catalog skill matched well. The user turned on online skill search: if a skill would help, run `claudeforge catalog search --online <2-4 keywords>` (only those words go to skills.sh), then read one with `claudeforge catalog show --online <owner/repo@skill>`, which shows it only after security audits and ClaudeForge's review pass.")
	}
	if m := critical.FindString(prompt); m != "" {
		lines = append(lines, fmt.Sprintf("Risk: production-critical area (%s), so the production-critical workflow applies.", strings.ToLower(m)))
	} else if m := advanced.FindString(prompt); m != "" {
		lines = append(lines, fmt.Sprintf("Risk: advanced change (%s), so the advanced workflow applies.", strings.ToLower(m)))
	}
	if len(lines) == 0 {
		return nil, nil
	}
	return &hook.Result{AdditionalContext: strings.Join(lines, "\n")}, nil
}

package catalog

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

// corpus is a slice of the real catalog where plain BM25 used to pick the wrong skill.
var corpus = []Doc{
	{ID: "nestjs-expert", Description: "Nest.js framework expert specializing in module architecture, dependency injection, middleware, guards and interceptors.", Kind: "library"},
	{ID: "cooper-email", Description: "Send and track transactional email, verification email and newsletters from your app with templates.", Kind: "library"},
	{ID: "flutter-expert", Description: "Master Flutter development with Dart 3, advanced widgets and multi-platform deployment.", Kind: "library"},
	{ID: "screen-reader-testing", Description: "Test web screen readers and forms for accessibility with VoiceOver and NVDA.", Kind: "library"},
	{ID: "robius-state-management", Description: "State management patterns for Robius apps built with Makepad.", Kind: "library"},
	{ID: "godot-4-migration", Description: "Guide for moving a project between engine versions: GDScript 2.0 changes, renamed nodes, Tween and signals.", Kind: "library"},
	{ID: "godot-2d-movement", Description: "Character controllers and movement for 2D games in Godot.", Kind: "library"},
	{ID: "kubernetes-hardening", Description: "Lock down clusters: pod security standards, network policies, RBAC and audit logging.", Kind: "library"},
	{ID: "k8s-manifest-generator", Description: "Generate Kubernetes deployment, service and ingress manifests.", Kind: "library"},
	{ID: "mongodb", Description: "Document database design, indexes and aggregation pipelines.", Kind: "library"},
	{ID: "landing-page", Description: "Design and build a landing page that converts.", Kind: "library"},
}

func searchIndex(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "forge.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	// In the real catalog of about 3,600 skills, words such as state, management, form, screen,
	// design, schema and app appear in hundreds of descriptions; filler skills give them the same
	// low weight here.
	docs := append([]Doc{}, corpus...)
	common := []string{"state management for apps", "build a screen with a form", "design the schema and data model", "app architecture and design",
		"build and test web apps", "project setup and migration", "security policies and review", "user verification and email"}
	for i := 0; i < 400; i++ {
		docs = append(docs, Doc{ID: fmt.Sprintf("filler-%d", i), Description: common[i%len(common)] + " for team workflows", Kind: "library"})
	}
	if err := BuildIndex(db, "test", docs); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestSearchPrefersTheSkillTheQueryNames(t *testing.T) {
	db := searchIndex(t)
	for query, want := range map[string]string{
		"Build a NestJS module for user invitations with email verification":   "nestjs-expert",
		"Build a Flutter screen with a form and Riverpod state management":     "flutter-expert",
		"Migrate our Godot 3 project to Godot 4":                               "godot-4-migration",
		"Harden our Kubernetes cluster with network and pod security policies": "kubernetes-hardening",
		"Design the MongoDB schema for a chat app":                             "mongodb",
	} {
		hits, err := Search(db, "test", query, 3, false)
		if err != nil || len(hits) == 0 || hits[0].ID != want {
			t.Errorf("%q: got %v, want %s first", query, hits, want)
			continue
		}
		if good := Confident(hits, query, 0.1); len(good) == 0 || good[0].ID != want {
			t.Errorf("%q: %s ranked first but was not confident enough to suggest", query, want)
		}
	}
}

func TestNameBonusIgnoresGenericWords(t *testing.T) {
	asked := map[string]bool{"flutter": true, "expert": true}
	h := Hit{}
	if b := nameBonus(&h, "flutter-expert", asked); b != 1.6 || !h.NameMatch {
		t.Fatalf("flutter-expert: bonus %v, match %v", b, h.NameMatch)
	}
	h = Hit{}
	if b := nameBonus(&h, "code-review-expert", map[string]bool{"expert": true}); b != 1 || h.NameMatch {
		t.Fatalf("a generic word alone must not count: bonus %v", b)
	}
}

func TestVariants(t *testing.T) {
	for word, want := range map[string]string{"hardening": "harden", "migrate": "migration", "migration": "migrate", "model": "modeling", "cache": "caching", "running": "run", "cached": "cache"} {
		found := false
		for _, v := range variants(word) {
			found = found || v == want
		}
		if !found {
			t.Errorf("variants(%q) = %v, want %q among them", word, variants(word), want)
		}
	}
}

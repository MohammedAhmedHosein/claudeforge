package repomap

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root, name, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte(text), 0o644)
}

func TestMapResolvesImportsAndImpact(t *testing.T) {
	root := t.TempDir()
	write(t, root, "src/lib/money.ts", "export function refund(n: number) { return n }\n")
	write(t, root, "src/orders/service.ts", "import { refund } from '../lib/money'\nexport class OrderService {}\n")
	write(t, root, "src/orders/service.test.ts", "import { OrderService } from './service'\n")
	write(t, root, "src/app.tsx", "import { OrderService } from '@/orders/service'\n")
	write(t, root, "api/models.py", "class Order: pass\n")
	write(t, root, "api/views.py", "from .models import Order\n")
	write(t, root, "node_modules/x/index.js", "require('../../src/lib/money')\n")
	cache := t.TempDir()
	m, err := Build(root, cache)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Files["node_modules/x/index.js"]; ok {
		t.Fatal("node_modules was mapped")
	}
	impact := m.Impact("src/lib/money.ts")
	if len(impact) < 2 || impact[0][0] != "src/orders/service.ts" || !strings.Contains(strings.Join(impact[1], ","), "src/orders/service.test.ts") || !strings.Contains(strings.Join(impact[1], ","), "src/app.tsx") {
		t.Fatalf("impact: %v", impact)
	}
	if !m.Users["api/models.py"]["api/views.py"] {
		t.Fatal("python relative import not resolved")
	}
	if got := m.Find([]string{"orderservice"}); len(got) == 0 || !strings.Contains(got[0], "OrderService") {
		t.Fatalf("find: %v", got)
	}
	again, _ := Build(root, cache)
	if len(again.Changed) != 0 {
		t.Fatalf("unchanged files were re-read: %v", again.Changed)
	}
	write(t, root, "api/views.py", "from .models import Order\nimport os\n")
	again, _ = Build(root, cache)
	if len(again.Changed) != 1 || again.Changed[0] != "api/views.py" {
		t.Fatalf("changed: %v", again.Changed)
	}
}

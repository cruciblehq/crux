package compute

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/utils/httpx"
)

var shop = manifest.BlueprintID{
	Name:    "acme/shop",
	Version: "1.0.0",
}

func checkBlueprintPath(t *testing.T, r *http.Request) {
	t.Helper()
	if ns := r.PathValue(agent.ParamNamespace); ns != "acme" {
		t.Errorf("namespace = %q, want %q", ns, "acme")
	}
	if res := r.PathValue(agent.ParamResource); res != "shop" {
		t.Errorf("resource = %q, want %q", res, "shop")
	}
	if v := r.PathValue(agent.ParamVersion); v != "1.0.0" {
		t.Errorf("version = %q, want %q", v, "1.0.0")
	}
}

func serveBlueprintNoContent(t *testing.T, method, pattern string) *client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(route(method, pattern), func(w http.ResponseWriter, r *http.Request) {
		checkBlueprintPath(t, r)
		w.WriteHeader(http.StatusNoContent)
	})
	return serveClient(t, mux)
}

func TestCreateBlueprint(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPut, agent.PatternBlueprint), func(w http.ResponseWriter, r *http.Request) {
		checkBlueprintPath(t, r)
		var info agent.BlueprintInfo
		readBody(t, r, agent.MediaTypeBlueprintInfo, &info)
		if info.Compute != "c1" || info.Token != "token" || info.TokenRegistry != "https://hub.example.com" {
			t.Errorf("BlueprintInfo = %+v, want compute c1 with a token", info)
		}
		w.Header().Set(httpx.HeaderLocation, agent.BlueprintPath(shop))
		w.WriteHeader(http.StatusCreated)
	})
	c := serveClient(t, mux)

	info := agent.BlueprintInfo{
		Compute:       "c1",
		Token:         "token",
		TokenRegistry: "https://hub.example.com",
	}
	if err := c.CreateBlueprint(context.Background(), shop, info); err != nil {
		t.Errorf("CreateBlueprint() = %v, want nil", err)
	}
}

func TestCreateBlueprintExists(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPut, agent.PatternBlueprint), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeBlueprintExists, "blueprint exists")
	})
	c := serveClient(t, mux)

	if err := c.CreateBlueprint(context.Background(), shop, agent.BlueprintInfo{Compute: "c1"}); !errors.Is(err, agent.ErrBlueprintExists) {
		t.Errorf("CreateBlueprint() = %v, want %v", err, agent.ErrBlueprintExists)
	}
}

func TestStartBlueprint(t *testing.T) {
	c := serveBlueprintNoContent(t, http.MethodPost, agent.PatternBlueprintStart)

	if err := c.StartBlueprint(context.Background(), shop); err != nil {
		t.Errorf("StartBlueprint() = %v, want nil", err)
	}
}

func TestStopBlueprint(t *testing.T) {
	c := serveBlueprintNoContent(t, http.MethodPost, agent.PatternBlueprintStop)

	if err := c.StopBlueprint(context.Background(), shop); err != nil {
		t.Errorf("StopBlueprint() = %v, want nil", err)
	}
}

func TestStopBlueprintNotStarted(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternBlueprintStop), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeBlueprintNotStarted, "blueprint not started")
	})
	c := serveClient(t, mux)

	if err := c.StopBlueprint(context.Background(), shop); !errors.Is(err, agent.ErrBlueprintNotStarted) {
		t.Errorf("StopBlueprint() = %v, want %v", err, agent.ErrBlueprintNotStarted)
	}
}

func TestReadBlueprint(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodGet, agent.PatternBlueprint), func(w http.ResponseWriter, r *http.Request) {
		checkBlueprintPath(t, r)
		writeBody(t, w, http.StatusOK, agent.MediaTypeBlueprint, agent.Blueprint{
			ID:      shop,
			Started: true,
		})
	})
	c := serveClient(t, mux)

	b, err := c.ReadBlueprint(context.Background(), shop)
	if err != nil {
		t.Fatalf("ReadBlueprint() = %v, want nil", err)
	}
	if b.ID != shop || !b.Started {
		t.Errorf("ReadBlueprint() = %+v, want %v started", b, shop)
	}
}

func TestReadBlueprintNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodGet, agent.PatternBlueprint), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeBlueprintNotFound, "blueprint not found")
	})
	c := serveClient(t, mux)

	if _, err := c.ReadBlueprint(context.Background(), shop); !errors.Is(err, agent.ErrBlueprintNotFound) {
		t.Errorf("ReadBlueprint() = %v, want %v", err, agent.ErrBlueprintNotFound)
	}
}

func TestListBlueprints(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodGet, agent.PatternBlueprintList), func(w http.ResponseWriter, r *http.Request) {
		list := agent.BlueprintList{
			Blueprints: []manifest.BlueprintID{
				shop,
				{Name: "acme/shop", Version: "2.0.0"},
			},
		}
		writeBody(t, w, http.StatusOK, agent.MediaTypeBlueprintList, list)
	})
	c := serveClient(t, mux)

	ids, err := c.ListBlueprints(context.Background())
	if err != nil {
		t.Fatalf("ListBlueprints() = %v, want nil", err)
	}
	if len(ids) != 2 || ids[0] != shop || ids[1].Version != "2.0.0" {
		t.Errorf("ListBlueprints() = %v, want versions 1.0.0 and 2.0.0 of acme/shop", ids)
	}
}

func TestRemoveBlueprint(t *testing.T) {
	c := serveBlueprintNoContent(t, http.MethodDelete, agent.PatternBlueprint)

	if err := c.RemoveBlueprint(context.Background(), shop); err != nil {
		t.Errorf("RemoveBlueprint() = %v, want nil", err)
	}
}

func TestRemoveBlueprintStarted(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodDelete, agent.PatternBlueprint), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeBlueprintStarted, "blueprint started")
	})
	c := serveClient(t, mux)

	if err := c.RemoveBlueprint(context.Background(), shop); !errors.Is(err, agent.ErrBlueprintStarted) {
		t.Errorf("RemoveBlueprint() = %v, want %v", err, agent.ErrBlueprintStarted)
	}
}

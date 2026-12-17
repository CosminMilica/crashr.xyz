package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"jobs/internal/data/repositories"
	"jobs/internal/identity"
	"jobs/internal/models"
	"jobs/tests/testutil"
)

// A catalog job's vector is everyone's, a person's added job has a vector of theirs alone, and a vector made from an
// ad that has since changed is left out.
func TestJobEmbeddingsAreSharedForTheCatalogAndPrivateForAddedJobs(t *testing.T) {
	ctx := context.Background()
	schema := migrated(t)
	pool := asAppRole(t, schema)
	jobs := repositories.NewPgJobRepository(pool).WithScope(bindTenant(pool))
	importer := repositories.NewPgJobRepository(pool)
	embeddings := repositories.NewPgEmbeddingRepository(pool).WithScope(bindTenant(pool))
	ana, bob := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob")

	if _, err := importer.Import(ctx, models.ImportedJob{JobInput: models.JobInput{Title: "Platform Engineer", Company: "Genpact",
		City: "Iași", Country: "Romania", URL: "https://genpact.example/1", Source: "import", ReadFrom: "ats_api",
		MustHave: []string{"Kubernetes"}, NiceToHave: []string{"Terraform"}, Responsibilities: []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}},
		Origin: "workday", ExternalID: "1", Board: "genpact", AdHash: "v1"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	catalog, err := jobs.List(ctx, bob, models.JobFilter{Limit: 10})
	if err != nil || len(catalog) != 1 {
		t.Fatalf("the catalog: %+v %v", catalog, err)
	}
	added, err := jobs.Create(ctx, ana, models.JobInput{Title: "Consilier bancar", Company: "BRD", Country: "Romania",
		URL: "https://brd.example/1", Source: "link", ReadFrom: "page_text"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	catalogID := catalog[0].ID

	ads, err := embeddings.Ads(ctx, ana, []uuid.UUID{catalogID, added.ID})
	if err != nil || len(ads) != 2 {
		t.Fatalf("ana reads both ads: %+v %v", ads, err)
	}
	for _, ad := range ads {
		if ad.ID == catalogID && (ad.Mine || ad.Title != "Platform Engineer" || ad.AdHash == nil || *ad.AdHash != "v1" ||
			len(ad.Responsibilities) != repositories.AdsInEmbedding || len(ad.MustHave) != 1) {
			t.Errorf("the catalog ad: %+v", ad)
		}
		if ad.ID == added.ID && !ad.Mine {
			t.Errorf("ana's own ad is hers: %+v", ad)
		}
	}
	if seen, err := embeddings.Ads(ctx, bob, []uuid.UUID{catalogID, added.ID}); err != nil || len(seen) != 1 || seen[0].ID != catalogID {
		t.Fatalf("bob reads the catalog ad only: %+v %v", seen, err)
	}

	hash := "v1"
	if err := embeddings.Save(ctx, bob, []repositories.Embedding{{JobID: catalogID, Model: "bge-m3", AdHash: &hash, Vector: []float32{0.1, 0.2, 0.3}}}); err != nil {
		t.Fatalf("a request may keep a catalog vector: %v", err)
	}
	if err := embeddings.Save(ctx, ana, []repositories.Embedding{{JobID: added.ID, Model: "bge-m3", Mine: true, Vector: []float32{0.4, 0.5, 0.6}}}); err != nil {
		t.Fatalf("ana keeps her own: %v", err)
	}
	if got, err := embeddings.Vectors(ctx, ana, []uuid.UUID{catalogID, added.ID}, "bge-m3"); err != nil || len(got) != 2 || got[catalogID][2] != 0.3 || got[added.ID][0] != 0.4 {
		t.Fatalf("ana reads both vectors: %v %v", got, err)
	}
	if got, err := embeddings.Vectors(ctx, bob, []uuid.UUID{catalogID, added.ID}, "bge-m3"); err != nil || len(got) != 1 || got[catalogID] == nil {
		t.Fatalf("bob reads the shared vector only: %v %v", got, err)
	}
	if got, err := embeddings.Vectors(ctx, ana, []uuid.UUID{catalogID}, "another-model"); err != nil || len(got) != 0 {
		t.Fatalf("a vector of another model is not this one: %v %v", got, err)
	}
	if got, err := embeddings.Vectors(ctx, ana, nil, "bge-m3"); err != nil || len(got) != 0 {
		t.Fatalf("no ids, no vectors: %v %v", got, err)
	}
	if ads, err := embeddings.Ads(ctx, ana, nil); err != nil || len(ads) != 0 {
		t.Fatalf("no ids, no ads: %v %v", ads, err)
	}
	if err := embeddings.Save(ctx, ana, nil); err != nil {
		t.Fatalf("nothing to keep: %v", err)
	}

	// The importer reads the ad again and it changed: the old vector no longer holds.
	if _, err := importer.Import(ctx, models.ImportedJob{JobInput: models.JobInput{Title: "Platform Engineer", Company: "Genpact",
		City: "Iași", Country: "Romania", URL: "https://genpact.example/1", Source: "import", ReadFrom: "ats_api"},
		Origin: "workday", ExternalID: "1", Board: "genpact", AdHash: "v2"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got, err := embeddings.Vectors(ctx, ana, []uuid.UUID{catalogID}, "bge-m3"); err != nil || len(got) != 0 {
		t.Fatalf("a vector of the old ad is left out: %v %v", got, err)
	}
	changed := "v2"
	if err := embeddings.Save(ctx, ana, []repositories.Embedding{{JobID: catalogID, Model: "bge-m3", AdHash: &changed, Vector: []float32{0.9, 0.8, 0.7}}}); err != nil {
		t.Fatal(err)
	}
	if got, err := embeddings.Vectors(ctx, bob, []uuid.UUID{catalogID}, "bge-m3"); err != nil || len(got) != 1 || got[catalogID][0] != 0.9 {
		t.Fatalf("the new vector replaces the old one: %v %v", got, err)
	}

	if !refused(t, pool, bob.TenantID, "INSERT INTO job_embeddings (job_id, model, customer_id, vector) VALUES ($1, 'bge-m3', $2, '{1}')", added.ID, ana.TenantID) {
		t.Fatal("the database refuses a vector for another tenant")
	}
	if err := embeddings.Save(ctx, bob, []repositories.Embedding{{JobID: uuid.New(), Model: "bge-m3", Vector: []float32{1}}}); err == nil {
		t.Fatal("a vector for a job that does not exist is refused")
	}
}

// The whole path, through the real application: a request that names roles starts embedding the ads in the
// background (through an agents service, here a fake), and the next one carries each job's similarity.
func TestJobsCarryRoleSimilarityThroughTheApplication(t *testing.T) {
	var embedded atomic.Int32
	agents := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Input []string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		embedded.Add(int32(len(in.Input)))
		vectors := make([][]float32, len(in.Input))
		for i, text := range in.Input {
			vectors[i] = []float32{0, 1}
			if strings.Contains(strings.ToLower(text), "devops") {
				vectors[i] = []float32{1, 0}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"vectors": vectors, "model": "embed"})
	}))
	defer agents.Close()
	t.Setenv("AGENTS_SERVICE_URL", agents.URL)
	t.Setenv("GATEKEEPER_CLIENT_ID", "")
	t.Setenv("GATEKEEPER_CLIENT_SECRET", "")
	t.Setenv("GATEKEEPER_TOKEN_ENDPOINT", "")

	handler, pool := application(t, isolatedSchema(t))
	insertCatalog(t, pool)
	similarities := func(path string) map[string]any {
		status, list := testutil.Do(t, handler, http.MethodGet, path, nil)
		if status != http.StatusOK {
			t.Fatalf("%s: %d %v", path, status, list)
		}
		out := map[string]any{}
		for _, item := range list["items"].([]any) {
			card := item.(map[string]any)
			out[card["title"].(string)] = card["role_similarity"]
		}
		return out
	}

	for title, value := range similarities(jobsPath + "?role=DevOps+Engineer") {
		if value != nil {
			t.Errorf("%s has a similarity before its ad was embedded: %v", title, value)
		}
	}
	var got map[string]any
	for range 100 {
		if got = similarities(jobsPath + "?role=DevOps+Engineer"); got["Software Engineer"] != nil && got["DevOps Engineer"] != nil &&
			got["Snowflake Administrator DevOps"] != nil && got["System Administrator"] != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	want := map[string]any{"Snowflake Administrator DevOps": 1.0, "DevOps Engineer": 1.0, "Software Engineer": 0.0, "System Administrator": 0.0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("similarities: %v, want %v", got, want)
	}
	if embedded.Load() != 5 {
		t.Errorf("the role once and each ad once: %d texts embedded", embedded.Load())
	}

	for title, value := range similarities(jobsPath) {
		if value != nil {
			t.Errorf("%s: no role named, no similarity: %v", title, value)
		}
	}
	_, list := testutil.Do(t, handler, http.MethodGet, jobsPath+"?q=Snowflake", nil)
	id := list["items"].([]any)[0].(map[string]any)["id"].(string)
	if status, one := testutil.Do(t, handler, http.MethodGet, jobsPath+"/"+id+"?role=DevOps+Engineer", nil); status != http.StatusOK || one["role_similarity"] != 1.0 {
		t.Errorf("one job: %d %v", status, one["role_similarity"])
	}
}

// A person's role vectors are theirs alone: another person reads none of them, and saving again replaces them.
func TestRoleEmbeddingsArePrivate(t *testing.T) {
	ctx := context.Background()
	schema := migrated(t)
	pool := asAppRole(t, schema)
	embeddings := repositories.NewPgEmbeddingRepository(pool).WithScope(bindTenant(pool))
	ana, bob := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob")

	if err := embeddings.SaveRoles(ctx, ana, "bge-m3", map[string][]float32{"DevOps Engineer": {1, 0}, "SRE": {0, 1}}); err != nil {
		t.Fatal(err)
	}
	if err := embeddings.SaveRoles(ctx, ana, "bge-m3", map[string][]float32{"SRE": {0.5, 0.5}}); err != nil {
		t.Fatal(err)
	}
	got, err := embeddings.RoleVectors(ctx, ana, []string{"DevOps Engineer", "SRE", "QA"}, "bge-m3")
	if err != nil || !reflect.DeepEqual(got, map[string][]float32{"DevOps Engineer": {1, 0}, "SRE": {0.5, 0.5}}) {
		t.Fatalf("ana's roles: %v %v", got, err)
	}
	if got, err := embeddings.RoleVectors(ctx, ana, []string{"SRE"}, "another-model"); err != nil || len(got) != 0 {
		t.Errorf("another model's vectors: %v %v", got, err)
	}
	if got, err := embeddings.RoleVectors(ctx, bob, []string{"DevOps Engineer", "SRE"}, "bge-m3"); err != nil || len(got) != 0 {
		t.Errorf("bob reads ana's roles: %v %v", got, err)
	}
}

// Vectors read once are kept decoded, by job, model and ad_hash, at most the cache's size; the database still decides
// which are current and which the caller may read.
func TestJobVectorsAreKeptInMemoryByAdVersion(t *testing.T) {
	ctx := context.Background()
	schema := migrated(t)
	pool := asAppRole(t, schema)
	importer := repositories.NewPgJobRepository(pool)
	jobs := repositories.NewPgJobRepository(pool).WithScope(bindTenant(pool))
	embeddings := repositories.NewPgEmbeddingRepository(pool).WithScope(bindTenant(pool))
	ana, bob := identity.New(uuid.New(), "ana"), identity.New(uuid.New(), "bob")
	importJob := func(id, hash string) {
		t.Helper()
		if _, err := importer.Import(ctx, models.ImportedJob{JobInput: models.JobInput{Title: "Engineer " + id, Country: "Romania",
			URL: "https://x.example/" + id, Source: "import", ReadFrom: "ats_api"}, Origin: "workday", ExternalID: id, Board: "x", AdHash: hash}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	importJob("1", "v1")
	importJob("2", "v1")
	catalog, err := jobs.List(ctx, ana, models.JobFilter{})
	if err != nil || len(catalog) != 2 {
		t.Fatalf("catalog: %v %v", catalog, err)
	}
	if catalog[0].Title != "Engineer 1" {
		catalog[0], catalog[1] = catalog[1], catalog[0]
	}
	mine, err := jobs.Create(ctx, ana, models.JobInput{Title: "Mine", Source: "text", ReadFrom: "text"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	hash := "v1"
	rows := []repositories.Embedding{{JobID: catalog[0].ID, Model: "bge-m3", AdHash: &hash, Vector: []float32{1, 0}},
		{JobID: catalog[1].ID, Model: "bge-m3", AdHash: &hash, Vector: []float32{0, 1}}}
	if err := embeddings.Save(ctx, ana, rows); err != nil {
		t.Fatal(err)
	}
	if err := embeddings.Save(ctx, ana, []repositories.Embedding{{JobID: mine.ID, Model: "bge-m3", Mine: true, Vector: []float32{1, 1}}}); err != nil {
		t.Fatal(err)
	}
	ids := []uuid.UUID{catalog[0].ID, catalog[1].ID, mine.ID}
	if got, err := embeddings.Vectors(ctx, ana, ids, "bge-m3"); err != nil || len(got) != 3 || embeddings.Cached() != 3 {
		t.Fatalf("first read: %v %v, %d cached", got, err, embeddings.Cached())
	}
	// A vector rewritten under the same ad version is the one kept in memory; a person's own one stays theirs.
	if _, err := schema.Admin.Exec(ctx, "UPDATE "+schema.Name+".job_embeddings SET vector = '{9,9}'"); err != nil {
		t.Fatal(err)
	}
	if got, err := embeddings.Vectors(ctx, bob, ids, "bge-m3"); err != nil || len(got) != 2 || got[catalog[0].ID][0] != 1 || got[mine.ID] != nil {
		t.Fatalf("bob reads the kept catalog vectors only: %v %v", got, err)
	}
	// A changed ad leaves its vector out, and its new vector is read again.
	importJob("1", "v2")
	if got, err := embeddings.Vectors(ctx, ana, ids, "bge-m3"); err != nil || len(got) != 2 || got[catalog[0].ID] != nil {
		t.Fatalf("a changed ad's vector is left out: %v %v", got, err)
	}
	changed := "v2"
	if err := embeddings.Save(ctx, ana, []repositories.Embedding{{JobID: catalog[0].ID, Model: "bge-m3", AdHash: &changed, Vector: []float32{3, 4}}}); err != nil {
		t.Fatal(err)
	}
	if got, err := embeddings.Vectors(ctx, ana, ids, "bge-m3"); err != nil || len(got) != 3 || got[catalog[0].ID][0] != 3 {
		t.Fatalf("the new vector is read: %v %v", got, err)
	}
	small := embeddings.WithCacheSize(1)
	if got, err := small.Vectors(ctx, ana, ids, "bge-m3"); err != nil || len(got) != 3 || small.Cached() != 1 {
		t.Fatalf("a cache of one keeps one: %v %v, %d cached", got, err, small.Cached())
	}
}

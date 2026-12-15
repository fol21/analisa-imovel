package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type testAPITransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (t testAPITransport) RoundTrip(req *http.Request) (*http.Response, error) {
	switch req.URL.Hostname() {
	case "apigw.prod.quintoandar.com.br", "glue-api.zapimoveis.com.br":
		req = req.Clone(req.Context())
		req.URL.Scheme = t.target.Scheme
		req.URL.Host = t.target.Host
	}
	return t.base.RoundTrip(req)
}

func TestCLIHelper(t *testing.T) {
	if os.Getenv("METRICS_CLI_HELPER") != "1" {
		return
	}
	if target := os.Getenv("METRICS_TEST_API_URL"); target != "" {
		u, err := url.Parse(target)
		if err != nil {
			t.Fatal(err)
		}
		http.DefaultTransport = testAPITransport{target: u, base: http.DefaultTransport}
	}
	for i, arg := range os.Args {
		if arg == "--" {
			os.Args = append(os.Args[:1], os.Args[i+1:]...)
			flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
			main()
			return
		}
	}
	t.Fatal("missing --")
}

func TestCLISitesRunInSequence(t *testing.T) {
	for _, tc := range []struct {
		name        string
		siteFlag    string
		failQA      string
		failZap     bool
		wantOrder   []string
		wantOrigins []string
		wantError   bool
	}{
		{"default-success", "", "", false, []string{"qa:0", "zap:location", "zap:listings"}, []string{"quintoandar", "zapimoveis"}, false},
		{"default-first-fails", "", "first", false, []string{"qa:0", "zap:location", "zap:listings"}, []string{"zapimoveis"}, true},
		{"default-first-partial", "", "partial", false, []string{"qa:0", "qa:1", "zap:location", "zap:listings"}, []string{"quintoandar", "zapimoveis"}, true},
		{"reverse-first-fails", "zapimoveis,quintoandar", "", true, []string{"zap:location", "qa:0"}, []string{"quintoandar"}, true},
		{"both-fail", "", "first", true, []string{"qa:0", "zap:location"}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var order []string
			record := func(s string) {
				mu.Lock()
				defer mu.Unlock()
				order = append(order, s)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/house-listing-search/v3/search/list":
					var request struct {
						Pagination struct{ Offset int } `json:"pagination"`
					}
					if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					record(fmt.Sprintf("qa:%d", request.Pagination.Offset))
					if tc.failQA == "first" {
						http.Error(w, "unavailable", http.StatusServiceUnavailable)
						return
					}
					if tc.failQA == "partial" && request.Pagination.Offset > 0 {
						http.Error(w, "Pagination exceeds", http.StatusBadRequest)
						return
					}
					total := 1
					if tc.failQA == "partial" {
						total = 2
					}
					fmt.Fprintf(w, `{"hits":{"total":{"value":%d},"hits":[{"_id":"qa1","_source":{"salePrice":100}}]}}`, total)
				case "/v4/locations":
					record("zap:location")
					if tc.failZap {
						http.Error(w, "unavailable", http.StatusServiceUnavailable)
						return
					}
					fmt.Fprint(w, `{"result":[{"category":"neighborhood","address":{"city":"Rio de Janeiro","zone":"Zona Sul","state":"Rio de Janeiro","neighborhood":"Botafogo","locationId":"rio","point":{"lat":-22.9,"lon":-43.1}},"url":"/venda/apartamentos/rj+rio-de-janeiro+zona-sul+botafogo/"}]}`)
				case "/v4/listings":
					record("zap:listings")
					fmt.Fprint(w, `{"search":{"totalCount":1,"result":{"listings":[{"listing":{"id":"zap1","pricingInfos":[{"price":200,"businessType":"SALE"}]}}]}}}`)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()

			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			out := t.TempDir()
			args := []string{"-test.run=^TestCLIHelper$", "--", "-out", out, "-page-size", "1", "-workers", "1", "-delay", "0", "-retries", "0"}
			if tc.siteFlag != "" {
				args = append(args, "-site", tc.siteFlag)
			}
			cmd := exec.Command(exe, args...)
			cmd.Env = append(os.Environ(), "METRICS_CLI_HELPER=1", "METRICS_TEST_API_URL="+srv.URL)
			output, err := cmd.CombinedOutput()
			if (err != nil) != tc.wantError {
				t.Fatalf("exit error=%v, output=%s", err, output)
			}
			mu.Lock()
			gotOrder := append([]string(nil), order...)
			mu.Unlock()
			if strings.Join(gotOrder, ",") != strings.Join(tc.wantOrder, ",") {
				t.Fatalf("request order=%v, want %v; output=%s", gotOrder, tc.wantOrder, output)
			}
			dirs, err := os.ReadDir(out)
			if err != nil {
				t.Fatal(err)
			}
			if len(tc.wantOrigins) == 0 {
				if len(dirs) != 0 {
					t.Fatalf("unexpected output after all sites failed: %v", dirs)
				}
				return
			}
			if len(dirs) != 1 {
				t.Fatalf("expected one output directory, got %v", dirs)
			}
			name := dirs[0].Name()
			csvPath := filepath.Join(out, name, name+".csv")
			data, err := os.ReadFile(csvPath)
			if err != nil {
				t.Fatal(err)
			}
			rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))).ReadAll()
			if err != nil || len(rows) != len(tc.wantOrigins)+1 {
				t.Fatalf("CSV rows=%d, error=%v", len(rows), err)
			}
			originIndex := -1
			for i, header := range rows[0] {
				if header == "Origem" {
					originIndex = i
				}
			}
			if originIndex < 0 {
				t.Fatal("CSV missing origin column")
			}
			for i, want := range tc.wantOrigins {
				if got := rows[i+1][originIndex]; got != want {
					t.Errorf("row %d origin=%q, want %q", i+1, got, want)
				}
			}
			metricsData, err := os.ReadFile(csvPath + ".metrics.json")
			if err != nil {
				t.Fatal(err)
			}
			var report struct {
				Partial bool              `json:"partial"`
				Flags   map[string]string `json:"flags"`
			}
			if err := json.Unmarshal(metricsData, &report); err != nil {
				t.Fatal(err)
			}
			if report.Partial != tc.wantError {
				t.Errorf("partial=%t, want %t", report.Partial, tc.wantError)
			}
			if tc.siteFlag == "" && report.Flags["site"] != "quintoandar,zapimoveis" {
				t.Errorf("default site flag=%q", report.Flags["site"])
			}
		})
	}
}

func TestCLIRejectsUnknownSite(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestCLIHelper$", "--", "-site", "unknown")
	cmd.Env = append(os.Environ(), "METRICS_CLI_HELPER=1")
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), `unsupported site "unknown"`) {
		t.Fatalf("expected unsupported-site error, got err=%v output=%s", err, output)
	}
}

func TestSiteBaseURL(t *testing.T) {
	for _, tc := range []struct {
		site, override, want string
		primary              bool
	}{
		{"quintoandar", "", "https://apigw.prod.quintoandar.com.br", true},
		{"zapimoveis", "", "", true},
		{"zapimoveis", "https://example.com", "https://example.com", true},
		{"zapimoveis", "https://example.com", "", false},
		{"quintoandar", "https://example.com", "https://apigw.prod.quintoandar.com.br", false},
	} {
		if got := siteBaseURL(tc.site, tc.override, tc.primary); got != tc.want {
			t.Errorf("siteBaseURL(%q, %q, %t) = %q, want %q", tc.site, tc.override, tc.primary, got, tc.want)
		}
	}
}

func TestCLIMetrics(t *testing.T) {
	for _, tc := range []struct {
		name    string
		context string
		partial bool
		failed  bool
		limit   bool
	}{
		{"complete-sale", "SALE", false, false, false},
		{"partial-rent", "RENT", true, true, false},
		{"max-pages", "SALE", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request struct {
					Pagination struct{ Offset int } `json:"pagination"`
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				if tc.failed && request.Pagination.Offset > 0 {
					http.Error(w, "failed page", http.StatusInternalServerError)
					return
				}
				fmt.Fprint(w, `{"hits":{"total":{"value":2},"hits":[{"_id":"1","origin":"TRANSACTIONAL","_source":{"area":60,"bedrooms":2,"salePrice":100,"totalCost":25}}]}}`)
			}))
			defer srv.Close()

			out := t.TempDir()
			slug := "test-location"
			args := []string{
				"-site", "quintoandar", "-base", srv.URL + "?token=base-secret", "-out", out, "-slug", slug,
				"-context", tc.context, "-page-size", "1", "-workers", "1",
				"-delay", "0", "-retries", "0", "-area", "50-100",
				"-cookie", "cookie-secret", "-header", "Authorization: header-secret"}
			if tc.limit {
				args = append(args, "-max-pages", "1")
			}
			if tc.failed {
				exe, err := os.Executable()
				if err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(exe, append([]string{"-test.run=^TestCLIHelper$", "--"}, args...)...)
				cmd.Env = append(os.Environ(), "METRICS_CLI_HELPER=1")
				output, err := cmd.CombinedOutput()
				if err == nil {
					t.Fatalf("expected failure, output: %s", output)
				}
			} else {
				oldArgs, oldFlags := os.Args, flag.CommandLine
				t.Cleanup(func() { os.Args, flag.CommandLine = oldArgs, oldFlags })
				os.Args = append([]string{oldArgs[0]}, args...)
				flag.CommandLine = flag.NewFlagSet(oldArgs[0], flag.ContinueOnError)
				main()
			}
			runDirs, err := os.ReadDir(out)
			if err != nil {
				t.Fatal(err)
			}
			if len(runDirs) != 1 || !runDirs[0].IsDir() {
				t.Fatalf("expected one run subdirectory under %s, got %v", out, runDirs)
			}
			runName := runDirs[0].Name()
			prefix := slug + "_" + strings.ToLower(tc.context) + "_"
			if !strings.HasPrefix(runName, prefix) || len(runName) != len(prefix)+15 {
				t.Fatalf("unexpected run directory name %q", runName)
			}
			csvPath := filepath.Join(out, runName, runName+".csv")
			csvData, err := os.ReadFile(csvPath)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(csvData, []byte{0xEF, 0xBB, 0xBF}) {
				t.Fatal("CSV is missing its UTF-8 BOM")
			}
			records, err := csv.NewReader(bytes.NewReader(csvData[3:])).ReadAll()
			if err != nil || len(records) != 2 {
				t.Fatalf("CSV records = %v, error = %v", records, err)
			}
			row := make(map[string]string, len(records[0]))
			for i, header := range records[0] {
				row[header] = records[1][i]
			}
			priceHeader, price := "Preço de Venda (R$)", "100"
			if tc.context == "RENT" {
				priceHeader, price = "Custo Total (R$)", "25"
			}
			if row["ID"] != "1" || row["Área (m²)"] != "60" || row["Quartos"] != "2" ||
				row["Origem"] != "quintoandar" || row["Origem no QuintoAndar"] != "TRANSACTIONAL" ||
				row[priceHeader] != price {
				t.Fatalf("unexpected normalized CSV row: %+v", row)
			}

			data, err := os.ReadFile(csvPath + ".metrics.json")
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{"base-secret", "cookie-secret", "header-secret"} {
				if strings.Contains(string(data), secret) {
					t.Fatalf("metrics contain secret %q", secret)
				}
			}
			var report struct {
				Flags     map[string]string `json:"flags"`
				Collected int               `json:"collected"`
				Partial   bool              `json:"partial"`
				Prices    struct {
					Field   string  `json:"field"`
					Average float64 `json:"average"`
					P50     float64 `json:"p50"`
				} `json:"prices"`
			}
			if err := json.Unmarshal(data, &report); err != nil {
				t.Fatal(err)
			}
			field, percentile := "salePrice", 100.0
			if tc.context == "RENT" {
				field, percentile = "totalCost", 25
			}
			if report.Collected != 1 || report.Partial != tc.partial || report.Prices.Field != field ||
				report.Prices.Average != percentile || report.Prices.P50 != percentile ||
				report.Flags["area"] != "50-100" || report.Flags["site"] != "quintoandar" ||
				report.Flags["cookie"] != "[redacted]" ||
				report.Flags["header"] != "[redacted]" || report.Flags["base"] != srv.URL {
				t.Fatalf("unexpected report: %+v", report)
			}
			html, err := os.ReadFile(csvPath + ".metrics.html")
			if err != nil {
				t.Fatal(err)
			}
			status, priceText, priceLabel := "Não parcial", "R$ 100,00", "Preço de venda"
			if tc.partial {
				status = "Parcial"
			}
			if tc.context == "RENT" {
				priceText, priceLabel = "R$ 25,00", "Custo total"
			}
			for _, want := range []string{status, priceText, priceLabel, "Média", "50,00 m² a 100,00 m²"} {
				if !strings.Contains(string(html), want) {
					t.Errorf("HTML missing %q", want)
				}
			}
			for _, secret := range []string{"base-secret", "cookie-secret", "header-secret"} {
				if strings.Contains(string(html), secret) {
					t.Errorf("HTML contains secret %q", secret)
				}
			}
		})
	}
}

func TestParserFiles(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "zapimoveis")
	empty := filepath.Join(dir, "quintoandar")
	for _, d := range []string{folder, empty} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"b.html", "a.HTML", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(folder, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, err := parserFiles("x\\Zapimoveis.html," + folder)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(files["zapimoveis"]); got != 3 {
		t.Fatalf("zapimoveis files = %v", files["zapimoveis"])
	}
	if _, err := parserFiles(empty); err == nil {
		t.Fatal("expected error for empty folder")
	}
}

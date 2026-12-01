package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIHelper(t *testing.T) {
	if os.Getenv("METRICS_CLI_HELPER") != "1" {
		return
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

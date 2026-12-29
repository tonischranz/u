package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

const (
	unicodeURL      = "https://unicode.org/Public/UCD/latest/ucd/UnicodeData.txt"
	localFile       = "UnicodeData.txt"
	annotationsURL  = "https://raw.githubusercontent.com/unicode-org/cldr/main/common/annotations/"
	annotationsFile = "annotations-%s.xml"
	defaultListen   = ":2692"
)

var searchLanguages = []string{"en", "de", "fr"}

var allowedOrigins = map[string]struct{}{
	"https://tsd.life":      {},
	"http://localhost:5173": {},
}

type UnicodeChar struct {
	CodePoint      string                `json:"codePoint"`
	Char           string                `json:"char"`
	Name           string                `json:"name"`
	Category       string                `json:"category"`
	Annotations    []characterAnnotation `json:"-"`
	CombiningClass string                `json:"-"`
	BidiClass      string                `json:"-"`
	Decomposition  string                `json:"-"`
	Decimal        string                `json:"-"`
	Digit          string                `json:"-"`
	Numeric        string                `json:"-"`
	BidiMirrored   string                `json:"-"`
	searchText     string
}

type characterAnnotation struct {
	Language string
	Terms    string
}

type characterDetailPage struct {
	Character   UnicodeChar
	Properties  []characterProperty
	Annotations []characterAnnotation
	Sequence    []UnicodeChar
}

type characterProperty struct {
	Name  string
	Value string
}

var characters []UnicodeChar

func main() {
	dataDir := flag.String("d", ".", "directory for Unicode data and annotation files")
	listenAddr := flag.String("l", defaultListen, "HTTP listen address")
	flag.Parse()

	if err := os.MkdirAll(*dataDir, 0750); err != nil {
		log.Fatalf("Failed to create data directory %s: %v", *dataDir, err)
	}

	unicodeDataPath := filepath.Join(*dataDir, localFile)
	if err := ensureFileExists(unicodeDataPath, unicodeURL); err != nil {
		log.Fatalf("Failed to obtain UnicodeData.txt: %v", err)
	}

	var err error
	characters, err = parseUnicodeData(unicodeDataPath)
	if err != nil {
		log.Fatalf("Failed to parse UnicodeData.txt: %v", err)
	}
	log.Printf("Loaded %d Unicode characters into memory.", len(characters))

	annotations := make(map[string]map[string]string)
	for _, language := range searchLanguages {
		filename := filepath.Join(*dataDir, fmt.Sprintf(annotationsFile, language))
		url := annotationsURL + language + ".xml"
		if err := ensureFileExists(filename, url); err != nil {
			log.Fatalf("Failed to obtain %s annotations: %v", language, err)
		}

		languageAnnotations, err := parseUnicodeAnnotations(filename)
		if err != nil {
			log.Fatalf("Failed to parse %s annotations: %v", language, err)
		}
		annotations[language] = languageAnnotations
	}
	applyCharacterAnnotations(characters, annotations)
	log.Printf("Loaded search annotations for %s.", strings.Join(searchLanguages, ", "))

	mux := http.NewServeMux()
	mux.HandleFunc("/", handleIndex)
	mux.HandleFunc("GET /manifest.webmanifest", handleManifest)
	mux.HandleFunc("GET /icon.svg", handleIcon)
	mux.HandleFunc("/search", handleSearch)
	mux.HandleFunc("GET /character/{codePoint}", handleCharacter)

	log.Printf("Server listening on %s", *listenAddr)
	log.Fatal(http.ListenAndServe(*listenAddr, corsMiddleware(mux)))
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")

		origin := r.Header.Get("Origin")
		_, allowed := allowedOrigins[origin]
		if allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		}

		if r.Method == http.MethodOptions {
			if !allowed {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}

			w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func ensureFileExists(filepath, url string) error {
	if _, err := os.Stat(filepath); err == nil {
		log.Printf("Found local cache: %s", filepath)
		return nil
	}

	log.Printf("Downloading %s...", url)
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bad HTTP status: %s", resp.Status)
	}

	out, err := os.Create(filepath)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	log.Printf("Saved %s locally.", filepath)
	return err
}

func parseUnicodeData(filepath string) ([]UnicodeChar, error) {
	file, err := os.Open(filepath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var list []UnicodeChar
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Split(line, ";")
		if len(parts) < 11 {
			continue
		}

		hexCode := parts[0]
		name := parts[1]
		category := parts[2]
		oldName := parts[10]

		// Use Unicode 1.0 name for ASCII control characters
		if name == "<control>" && oldName != "" {
			name = oldName + " (control)"
		}

		// Skip surrogate ranges or private use markers that cannot be rendered
		if strings.HasSuffix(name, ", First>") || strings.HasSuffix(name, ", Last>") {
			continue
		}

		codeVal, err := strconv.ParseInt(hexCode, 16, 32)
		if err != nil {
			continue
		}

		charStr := ""
		// Avoid rendering raw control/surrogate characters in HTML
		if category != "Cc" && category != "Cs" {
			charStr = string(rune(codeVal))
		}

		list = append(list, UnicodeChar{
			CodePoint:      "U+" + hexCode,
			Char:           charStr,
			Name:           name,
			Category:       category,
			CombiningClass: parts[3],
			BidiClass:      parts[4],
			Decomposition:  parts[5],
			Decimal:        parts[6],
			Digit:          parts[7],
			Numeric:        parts[8],
			BidiMirrored:   parts[9],
		})
	}

	return list, scanner.Err()
}

func parseUnicodeAnnotations(filepath string) (map[string]string, error) {
	file, err := os.Open(filepath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	annotations := make(map[string]string)
	decoder := xml.NewDecoder(file)
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "annotation" {
			continue
		}

		var annotation struct {
			Char string `xml:"cp,attr"`
			Text string `xml:",chardata"`
		}
		if err := decoder.DecodeElement(&annotation, &start); err != nil {
			return nil, err
		}
		if len([]rune(annotation.Char)) != 1 {
			continue
		}
		annotations[annotation.Char] += " " + annotation.Text
	}

	return annotations, nil
}

func applyCharacterAnnotations(characters []UnicodeChar, annotations map[string]map[string]string) {
	for i := range characters {
		characters[i].Annotations = nil
		var searchText strings.Builder
		for _, language := range searchLanguages {
			terms := annotations[language][characters[i].Char]
			searchText.WriteString(" ")
			searchText.WriteString(strings.ToUpper(terms))
			displayTerms := strings.TrimSpace(terms)
			if displayTerms != "" {
				characters[i].Annotations = append(characters[i].Annotations, characterAnnotation{
					Language: language,
					Terms:    displayTerms,
				})
			}
		}
		characters[i].searchText = searchText.String()
	}
}

func handleSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(strings.ToUpper(r.URL.Query().Get("q")))
	var results []UnicodeChar

	if query != "" {
		terms := strings.Fields(query)
		for _, c := range characters {
			match := true
			for _, term := range terms {
				if !strings.Contains(c.Name, term) &&
					!strings.Contains(c.CodePoint, term) &&
					!strings.Contains(c.searchText, term) &&
					!strings.Contains(c.Char, term) {
					match = false
					break
				}
			}
			if match {
				results = append(results, c)
				if len(results) >= 1024 { // Cap results for fast rendering
					break
				}
			}
		}
	}

	if flag, ok := flagSearchResult(strings.TrimSpace(r.URL.Query().Get("q"))); ok {
		if len(results) >= 1024 {
			results = results[:1023]
		}
		results = append(results, flag)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

func flagSearchResult(query string) (UnicodeChar, bool) {
	if len(query) != 2 {
		return UnicodeChar{}, false
	}

	first, second := query[0], query[1]
	switch {
	case first >= 'A' && first <= 'Z' && second >= 'A' && second <= 'Z':
		first -= 'A'
		second -= 'A'
	case first >= 'a' && first <= 'z' && second >= 'a' && second <= 'z':
		first -= 'a'
		second -= 'a'
	default:
		return UnicodeChar{}, false
	}

	firstCodePoint := 0x1F1E6 + int(first)
	secondCodePoint := 0x1F1E6 + int(second)
	region := strings.ToUpper(query)
	return UnicodeChar{
		CodePoint: fmt.Sprintf("U+%04X U+%04X", firstCodePoint, secondCodePoint),
		Char:      string(rune(firstCodePoint)) + string(rune(secondCodePoint)),
		Name:      "FLAG: " + region,
		Category:  "Emoji flag sequence",
	}, true
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	tmpl := template.Must(template.New("index").Parse(htmlTemplate))
	tmpl.Execute(w, nil)
}

func handleManifest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	if _, err := w.Write(manifest); err != nil {
		log.Printf("Failed to serve PWA manifest: %v", err)
	}
}

func handleIcon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	if _, err := w.Write(icon); err != nil {
		log.Printf("Failed to serve PWA icon: %v", err)
	}
}

func handleCharacter(w http.ResponseWriter, r *http.Request) {
	parts := strings.Fields(r.PathValue("codePoint"))
	if len(parts) == 0 {
		http.Error(w, "invalid code point", http.StatusBadRequest)
		return
	}

	var sequence []UnicodeChar
	var codePoints []string
	var glyph strings.Builder
	var names []string
	for _, part := range parts {
		codePoint, err := strconv.ParseUint(strings.TrimPrefix(strings.ToUpper(part), "U+"), 16, 32)
		if err != nil || !utf8.ValidRune(rune(codePoint)) {
			http.Error(w, "invalid code point", http.StatusBadRequest)
			return
		}

		codePointName := fmt.Sprintf("U+%04X", codePoint)
		codePoints = append(codePoints, codePointName)
		var component *UnicodeChar
		for i := range characters {
			if characters[i].CodePoint == codePointName {
				component = &characters[i]
				break
			}
		}
		if component == nil {
			http.NotFound(w, r)
			return
		}

		sequence = append(sequence, *component)
		glyph.WriteString(component.Char)
		names = append(names, component.Name)
	}

	var character *UnicodeChar
	if len(sequence) == 1 {
		character = &sequence[0]
		sequence = nil
	} else {
		sequenceCharacter := UnicodeChar{
			CodePoint: strings.Join(codePoints, " "),
			Char:      glyph.String(),
			Name:      "SEQUENCE: " + strings.Join(names, " + "),
			Category:  "Unicode sequence",
		}
		if region, ok := flagRegionCode([]rune(sequenceCharacter.Char)); ok {
			sequenceCharacter.Name = "FLAG: " + region
			if countryName := flagCountryName(region); countryName != "" {
				sequenceCharacter.Name += " (" + countryName + ")"
			}
			sequenceCharacter.Category = "Emoji flag sequence"
		}
		character = &sequenceCharacter
	}

	properties := []characterProperty{
		{Name: "Category", Value: character.Category},
		{Name: "Canonical combining class", Value: character.CombiningClass},
		{Name: "Bidirectional class", Value: character.BidiClass},
		{Name: "Decomposition", Value: character.Decomposition},
		{Name: "Decimal value", Value: character.Decimal},
		{Name: "Digit value", Value: character.Digit},
		{Name: "Numeric value", Value: character.Numeric},
		{Name: "Bidirectional mirrored", Value: character.BidiMirrored},
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	tmpl := template.Must(template.New("character").Parse(characterTemplate))
	if err := tmpl.Execute(w, characterDetailPage{
		Character:   *character,
		Properties:  properties,
		Annotations: character.Annotations,
		Sequence:    sequence,
	}); err != nil {
		log.Printf("Failed to render character detail page: %v", err)
	}
}

func flagRegionCode(sequence []rune) (string, bool) {
	if len(sequence) != 2 || sequence[0] < 0x1F1E6 || sequence[0] > 0x1F1FF ||
		sequence[1] < 0x1F1E6 || sequence[1] > 0x1F1FF {
		return "", false
	}

	return string([]rune{
		'A' + sequence[0] - 0x1F1E6,
		'A' + sequence[1] - 0x1F1E6,
	}), true
}

func flagCountryName(regionCode string) string {
	region, err := language.ParseRegion(regionCode)
	if err != nil {
		return ""
	}

	name := display.English.Regions().Name(region)
	if name == "Unknown Region" {
		return ""
	}
	return name
}

//go:embed templates/index.html
var htmlTemplate string

//go:embed templates/character.html
var characterTemplate string

//go:embed manifest.webmanifest
var manifest []byte

//go:embed icon.svg
var icon []byte

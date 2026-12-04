package main

import (
	"cmp"
	_ "embed"
	"encoding/csv"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed index.html.tmpl
var indexTmpl string

var campuses = []string{"Central", "Medical", "North", "South", "Off Campus"} //nolint:gochecknoglobals

type Building struct {
	Key     string  `json:"key"`
	Name    string  `json:"name"`
	Campus  string  `json:"campus"`
	Address string  `json:"address,omitempty"` //exhaustruct:optional
	City    string  `json:"city"`
	Lat     float64 `json:"lat,omitzero"`   //exhaustruct:optional
	Lon     float64 `json:"lon,omitzero"`   //exhaustruct:optional
	Note    string  `json:"note,omitempty"` //exhaustruct:optional
}

func (b *Building) Mapped() bool { return b.Lat != 0 || b.Lon != 0 }

type Unit struct {
	Building   string `json:"building"`
	Placement  string `json:"placement"`
	Department string `json:"department"`
	Contact    string `json:"contact,omitempty"` //exhaustruct:optional
	Phone      string `json:"phone,omitempty"`   //exhaustruct:optional
	Tel        string `json:"tel,omitempty"`     //exhaustruct:optional
	Mobile     bool   `json:"mobile,omitzero"`   //exhaustruct:optional
	Note       string `json:"note,omitempty"`    //exhaustruct:optional

	B *Building `json:"-"`
}

type Data struct {
	Generated string      `json:"generated"`
	Buildings []*Building `json:"buildings"`
	Units     []*Unit     `json:"units"`
}

type Section struct {
	ID, Title string
	Units     []*Unit
}

func main() {
	bldPath := flag.String("buildings", "buildings.csv", "buildings")
	unitPath := flag.String("units", "units.csv", "units")
	webDir := flag.String("web", "web", "static files to copy")
	out := flag.String("out", "public", "output directory")

	flag.Parse()

	if err := run(*bldPath, *unitPath, *webDir, *out); err != nil {
		log.Fatal(err)
	}
}

func run(bldPath, unitPath, webDir, out string) error {
	d, err := load(bldPath, unitPath)
	if err != nil {
		return err
	}

	sections := make([]Section, 0, len(campuses))

	var mobile []*Unit

	for _, c := range campuses {
		var units []*Unit

		for _, u := range d.Units {
			if u.B.Campus == c && !u.Mobile {
				units = append(units, u)
			}
		}

		sections = append(sections, Section{ID: slug(c), Title: c, Units: units})
	}

	for _, u := range d.Units {
		if u.Mobile {
			mobile = append(mobile, u)
		}
	}

	nMapped := 0

	for _, b := range d.Buildings {
		if b.Mapped() {
			nMapped++
		}
	}

	if err := os.MkdirAll(out, 0o755); err != nil { // #nosec G301
		return err
	}

	dst, err := os.OpenRoot(out)
	if err != nil {
		return err
	}
	defer func() { _ = dst.Close() }()

	src, err := os.OpenRoot(webDir)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	if err := copyDir(src, dst); err != nil {
		return err
	}

	js, err := json.Marshal(d, jsontext.EscapeForHTML(true))
	if err != nil {
		return err
	}

	if err := dst.WriteFile("aed.json", js, 0o644); err != nil {
		return err
	}

	t := template.Must(template.New("index").Parse(indexTmpl))

	f, err := dst.Create("index.html")
	if err != nil {
		return err
	}

	err = t.Execute(f, map[string]any{
		"Sections": sections,
		"Mobile":   mobile,
		"Fixed":    len(d.Units) - len(mobile),
		"Mapped":   nMapped,
		"JSON":     template.JS(js), // #nosec G203
	})
	if cerr := f.Close(); err == nil {
		err = cerr
	}

	if err != nil {
		return err
	}

	log.Printf("%d units (%d mobile), %d buildings (%d on map) -> %s",
		len(d.Units), len(mobile), len(d.Buildings), nMapped, out)

	return nil
}

var keyRE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func load(bldPath, unitPath string) (*Data, error) {
	var errs []error

	bad := func(file string, line int, format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s:%d: %s", file, line, fmt.Sprintf(format, args...)))
	}

	brows, err := readCSV(bldPath, "key", "name", "campus", "address", "city", "lat", "lon", "note", "todo")
	if err != nil {
		return nil, err
	}

	urows, err := readCSV(unitPath, "building", "placement", "department", "contact", "phone", "mobile", "note", "todo")
	if err != nil {
		return nil, err
	}

	for _, in := range []struct {
		path string
		rows []row
	}{{bldPath, brows}, {unitPath, urows}} {
		for _, r := range in.rows {
			for _, col := range slices.Sorted(maps.Keys(r.f)) {
				if strings.ContainsAny(r.f[col], `'"`) {
					bad(in.path, r.line, "%s: use typographic quotes (’ “ ”), not straight ones", col)
				}
			}
		}
	}

	var (
		buildings []*Building
		units     []*Unit
	)

	byKey := map[string]*Building{}

	for _, r := range brows {
		b := &Building{Key: r.f["key"], Name: r.f["name"], Campus: r.f["campus"],
			Address: r.f["address"], City: r.f["city"], Note: r.f["note"]}
		switch {
		case !keyRE.MatchString(b.Key):
			bad(bldPath, r.line, "key %q must be lowercase letters, digits and single hyphens", b.Key)
		case byKey[b.Key] != nil:
			bad(bldPath, r.line, "duplicate key %q", b.Key)
		}

		if b.Name == "" || b.City == "" {
			bad(bldPath, r.line, "%s: name and city are required", b.Key)
		}

		if !slices.Contains(campuses, b.Campus) {
			bad(bldPath, r.line, "%s: campus %q is not one of %s", b.Key, b.Campus, strings.Join(campuses, ", "))
		}

		lat, lon := r.f["lat"], r.f["lon"]
		switch {
		case lat == "" && lon == "":
			if b.Note == "" && r.f["todo"] == "" {
				bad(bldPath, r.line, "%s: no coordinates; add them, or say why in note/todo", b.Key)
			}
		case lat == "" || lon == "":
			bad(bldPath, r.line, "%s: lat and lon must both be set or both be empty", b.Key)
		default:
			var e1, e2 error

			b.Lat, e1 = strconv.ParseFloat(lat, 64)

			b.Lon, e2 = strconv.ParseFloat(lon, 64)
			if e1 != nil || e2 != nil || b.Lat < -90 || b.Lat > 90 || b.Lon < -180 || b.Lon > 180 || !b.Mapped() {
				bad(bldPath, r.line, "%s: bad coordinates %q, %q", b.Key, lat, lon)
			}
		}

		byKey[b.Key] = b
		buildings = append(buildings, b)
	}

	used := map[string]bool{}

	for _, r := range urows {
		b := byKey[r.f["building"]]
		if b == nil {
			bad(unitPath, r.line, "unknown building key %q", r.f["building"])

			continue
		}

		used[b.Key] = true

		u := &Unit{Building: b.Key, Placement: r.f["placement"], Department: r.f["department"],
			Contact: r.f["contact"], Phone: r.f["phone"], Note: r.f["note"], B: b}

		switch r.f["mobile"] {
		case "":
		case "yes":
			u.Mobile = true
		default:
			bad(unitPath, r.line, "mobile must be empty or \"yes\", not %q", r.f["mobile"])
		}

		if u.Placement == "" && u.Note == "" {
			bad(unitPath, r.line, "placement is empty; say why in note")
		}

		if u.Phone != "" {
			tel, ok := e164(u.Phone)
			if !ok {
				bad(unitPath, r.line, "phone %q is not a 10-digit North American number", u.Phone)
			}

			u.Tel = tel
		}

		units = append(units, u)
	}

	for _, b := range buildings {
		if !used[b.Key] {
			errs = append(errs, fmt.Errorf("%s: building %q has no units", bldPath, b.Key))
		}
	}

	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}

	slices.SortStableFunc(units, func(a, b *Unit) int {
		return cmp.Or(
			cmp.Compare(slices.Index(campuses, a.B.Campus), slices.Index(campuses, b.B.Campus)),
			cmp.Compare(strings.ToLower(a.B.Name), strings.ToLower(b.B.Name)),
			cmp.Compare(a.Building, b.Building),
		)
	})

	return &Data{
		Generated: time.Now().UTC().Format(time.DateOnly),
		Buildings: buildings,
		Units:     units,
	}, nil
}

func e164(phone string) (string, bool) {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}

		return -1
	}, phone)
	if len(digits) == 11 && digits[0] == '1' {
		digits = digits[1:]
	}

	if len(digits) != 10 {
		return "", false
	}

	return "+1" + digits, true
}

type row struct {
	line int
	f    map[string]string
}

func readCSV(path string, cols ...string) ([]row, error) {
	f, err := os.Open(path) // #nosec G304
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	if len(recs) == 0 {
		return nil, fmt.Errorf("%s: empty file", path)
	}

	for _, c := range cols {
		if !slices.Contains(recs[0], c) {
			return nil, fmt.Errorf("%s: missing column %q", path, c)
		}
	}

	var out []row

	for i, r := range recs[1:] {
		m := make(map[string]string, len(r))
		for j, h := range recs[0] {
			m[h] = strings.TrimSpace(r[j])
		}

		out = append(out, row{i + 2, m})
	}

	return out, nil
}

func slug(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, " ", "-"))
}

func copyDir(src, dst *os.Root) error {
	return fs.WalkDir(src.FS(), ".", func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if e.IsDir() {
			return dst.MkdirAll(path, 0o755)
		}

		b, err := src.ReadFile(path)
		if err != nil {
			return err
		}

		return dst.WriteFile(path, b, 0o644)
	})
}

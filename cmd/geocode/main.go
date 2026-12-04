package main

import (
	"context"
	"encoding/csv"
	"encoding/json/v2"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"
)

func main() {
	path := flag.String("f", "buildings.csv", "buildings file (will be rewritten in place)")

	flag.Parse()

	if err := run(context.Background(), *path); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, path string) error {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	name := filepath.Base(path)

	f, err := root.Open(name)
	if err != nil {
		return err
	}

	recs, err := csv.NewReader(f).ReadAll()
	if cerr := f.Close(); err == nil {
		err = cerr
	}

	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	if len(recs) == 0 {
		return fmt.Errorf("%s: empty file", path)
	}

	idx := map[string]int{}

	for _, c := range []string{"name", "address", "city", "lat", "lon"} {
		i := slices.Index(recs[0], c)
		if i < 0 {
			return fmt.Errorf("%s: no %q column", path, c)
		}

		idx[c] = i
	}

	iName, iAddr, iCity, iLat, iLon := idx["name"], idx["address"], idx["city"], idx["lat"], idx["lon"]

	changed := false

	for _, r := range recs[1:] {
		if r[iLat] != "" {
			continue
		}

		if r[iAddr] == "" {
			log.Printf("%s: no address; place by hand", r[iName])

			continue
		}

		q := r[iAddr] + ", " + r[iCity] + ", Michigan"

		time.Sleep(1100 * time.Millisecond)

		lat, lon, disp, err := lookup(ctx, q)
		if err != nil {
			return fmt.Errorf("%q: %w", q, err)
		}

		if lat == "" {
			log.Printf("%s: %q not found", r[iName], q)

			continue
		}

		r[iLat], r[iLon] = lat, lon
		changed = true

		log.Printf("%s: %q -> %s", r[iName], q, disp)
	}

	if !changed {
		return nil
	}

	tmp := name + ".tmp"

	out, err := root.Create(tmp)
	if err != nil {
		return err
	}

	err = csv.NewWriter(out).WriteAll(recs)
	if cerr := out.Close(); err == nil {
		err = cerr
	}

	if err != nil {
		return err
	}

	if err := root.Rename(tmp, name); err != nil {
		return err
	}

	log.Print("Check the new points on the map; address matches can be imprecise.")

	return nil
}

func lookup(ctx context.Context, q string) (lat, lon, display string, err error) {
	u := "https://nominatim.openstreetmap.org/search?" + url.Values{
		"q": {q}, "format": {"jsonv2"}, "limit": {"1"}, "countrycodes": {"us"},
	}.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", "", "", err
	}

	req.Header.Set("User-Agent", "aed-map-prototype/0.1")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", "", err
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", "", "", fmt.Errorf("HTTP %s", resp.Status)
	}

	var res []struct {
		Lat     string `json:"lat"`
		Lon     string `json:"lon"`
		Display string `json:"display_name"`
	}
	if err := json.UnmarshalRead(resp.Body, &res); err != nil {
		return "", "", "", err
	}

	if len(res) == 0 {
		return "", "", "", nil
	}

	return round(res[0].Lat), round(res[0].Lon), res[0].Display, nil
}

func round(s string) string {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return s
	}

	return strconv.FormatFloat(f, 'f', 6, 64)
}

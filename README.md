# U-M Ann Arbor AED locations

## Files

**`buildings.csv`**

| column | |
|---|---|
| key | internal id used by units.csv |
| name, address, city | shown on the page |
| campus | Central, Medical, North, South or Off Campus |
| lat, lon | empty if unknown |
| note | known problems shown to readers |
| todo | unpublished maintainer notes |

**`units.csv`**

| column | |
|---|---|
| building | key from buildings.csv |
| placement | where in the building |
| department, contact, phone | phone must be a 10-digit number |
| mobile | `yes` for units kept in vehicles or kits, won't be mapped |
| note, todo | as above |

Generation will fail if any of the following conditions are present:

- a unit refers to an undefined building
- duplicate keys
- a building has no units
- a building has no coordinates but doesn't have a note/todo
- a phone number can't be turned into a `tel:` link
- non-typographic quotes are used

## Build

Go 1.27+ required for `encoding/json/v2` without `GOEXPERIMENT`.

    go run ./cmd/geocode    # fills empty lat/lon from the address via Nominatim
    go run ./cmd/site       # builds the site to public/

## Serve

Serve `public/` over HTTP with any static file server,
such as busybox httpd, nginx, Caddy, etc.

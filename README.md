# Lab-Dip Approval Tracker

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source tools for micro and small businesses in India and the Philippines.

Explainer: https://sreenivas-sadhu-prabhakara.github.io/lab-dip-approval-tracker/

## What it does

Buyers send Pantone references and the lab-dip cycle drags through email and couriers, with no record of which recipe got approved. This tool keeps that cycle on one record:

- **Colour standards** — buyer, reference (Pantone number or buyer swatch code), colour name, fabric quality, received and required-by dates, target CIELAB readings per illuminant, pass formula and tolerance.
- **Trial recipes** linked to a standard — dye class, liquor ratio, process, lines in % owf or g/L held as exact four-decimal amounts. A correction is a new recipe pointing at its parent, with a line-by-line diff. A recipe that has gone to the buyer is locked.
- **Lab dips** — automatic round and option letter, sent date and courier docket, approve / reject / cancel / reopen with dates; a rejection requires the buyer's comments; one approved dip per standard; full dated history.
- **Instrumental check** — ΔE CMC(2:1), CMC(1:1), CIEDE2000 and CIE76 per illuminant against the standard, pass/fail against the tolerance, ΔL\* Δa\* Δb\* ΔC\* ΔH\* with words ("redder, duller"), and a metamerism warning when a dip passes under the primary illuminant but fails under another.
- **Board** — every standard, most urgent first (late → correction due → to chase → with buyer → in lab → not started → approved), with days with the buyer, days left, last buyer comment, average rounds and days to approval.
- **Approved-shade register** — which recipe the buyer approved for which reference, printable and downloadable as CSV.

## Who it's for

Dye houses, process houses, mills with an in-house lab, and merchandisers serving brand buyers.

## The named rules it implements

| Rule | Where it comes from | How the tool uses it |
|---|---|---|
| CIELAB L\*a\*b\* | ISO/CIE 11664-4 | Readings are typed in per named illuminant/observer; only like is compared with like |
| CMC(l:c) colour difference | ISO 105-J03 | CMC(2:1) and CMC(1:1); the buyer's standard is the reference (the formula is not symmetric) |
| CIEDE2000 colour difference | ISO/CIE 11664-6 | kL = kC = kH = 1; tested against every pair in Sharma, Wu & Dalal (2005) |
| CIE76 ΔE\*ab | CIE 1976 | Offered for buyers who still quote it |
| Buyer tolerance | The buyer's own colour manual | Per-standard formula and tolerance; default CMC(2:1) ≤ 1.0 is only a starting point — check current rules |
| OEKO-TEX / ZDHC MRSL declarations | Buyer requirement | Per-line reference to the document you hold; the board counts lines without one. Nothing is checked against any list |

## Install and run

Go 1.25 or later, standard library only.

```sh
go build -o lab-dip-approval-tracker .
./lab-dip-approval-tracker                 # open http://127.0.0.1:8080/
./lab-dip-approval-tracker -addr 127.0.0.1:8137 -data ~/labdips.json
```

Checks:

```sh
gofmt -l .
go vet ./...
go test ./...
```

Data lives in one JSON file (`-data`, default `./lab-dip-approval-tracker-data.json`), written atomically with owner-only permissions. The tool binds to loopback and makes no outbound network call.

Layout: `main.go` (flags), `server.go` (JSON API + embedded `web/`), `store.go` (the JSON file), `internal/labdip/` (all rules, pure, with tests), `docs/` (the Pages explainer).

## Scope and accuracy

- An instrumental pass is advice to the colourist. The buyer's visual decision in the light booth is what counts, and the tool records it as you enter it.
- Formula and tolerance per standard must come from the buyer's colour manual; the defaults (CMC(2:1), 1.0 ΔE, seven-day response window) are this tool's own choice.
- It does **not** read a spectrophotometer, convert between illuminants, compute L\*a\*b\* from spectral data, suggest recipe corrections, or check dyes against the ZDHC MRSL or OEKO-TEX lists.
- No CSV import (export only), no email/courier integration, no multi-user access or login. Recipe amounts are recorded, not costed.
- Decisions made by mistake are reopened, not deleted, so the history stays complete; a standard with lab dips on record cannot be deleted.

## Licence

MIT — see `LICENSE`.

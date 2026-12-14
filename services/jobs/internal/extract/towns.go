package extract

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
)

// towns.json names Romania's municipalities and towns besides Bucharest (319 in all, 2021 census).
//
//go:embed towns.json
var townsJSON []byte

// towns maps a town's folded spellings to its name: with â, and with î as the spelling before 1993 writes it
// ("Rîmnicu Vîlcea").
var towns = func() map[string]string {
	var names []string
	if err := json.Unmarshal(townsJSON, &names); err != nil {
		panic(err)
	}
	byKey := make(map[string]string, 2*len(names))
	for _, name := range names {
		byKey[townKey(name)] = name
		byKey[townKey(strings.ReplaceAll(name, "â", "î"))] = name
	}
	return byKey
}()

var (
	townPrefix = regexp.MustCompile(`^(?:municipiul|mun\.?|orasul|oras|or\.)\s*`)
	targu      = regexp.MustCompile(`^(?:tg\.?|tirgu)\s*`)
	// placeParts splits a list of places: "Lipova, Arad · Bucharest - Dacia One (hybrid)".
	placeParts = regexp.MustCompile(`[·,;/|()\n]| [-–] `)
)

func townKey(value string) string {
	key := strings.Join(strings.Fields(strings.ReplaceAll(Fold(value), "-", " ")), " ")
	return targu.ReplaceAllString(townPrefix.ReplaceAllString(key, ""), "targu ")
}

// Locality returns the first part of a list of places that is a Romanian city or town, by its name, or "".
func Locality(places string) string {
	for _, part := range placeParts.Split(places, -1) {
		if name := CityName(part); name != "" {
			return name
		}
	}
	return ""
}

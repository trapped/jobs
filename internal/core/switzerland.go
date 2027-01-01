package core

import "strings"

// Some employers publish only an office or canton. These aliases work
// in one direction. Asking for Zürich must never select all Swiss roles.
var swissPlaces = func() map[string]bool {
	places := make(map[string]bool)
	for _, p := range strings.Fields(Fold(`Aarau Aargau Adliswil Affoltern Allschwil Amriswil Appenzell Arbon Aubonne Baar Bâle Balsthal
		Basel Basilea Bellinzona Berna Biasca Biel Bienne Bioggio Birmensdorf Breganzona Brig Brugg Bülach Bulle Bütschwil Carouge
		Chiasso Chur Crissier Dällikon Dättwil Dielsdorf Dietikon Dübendorf Ebikon Ecublens Einsiedeln Emmenbrücke Etoy Fehraltorf Frauenfeld
		Freienbach Fribourg Genève Genf Ginevra Glattbrugg Glattpark Gland Gossau Graubünden Gümligen Herisau Horgen Hünenberg Ilanz
		Kloten Kreuzlingen Kriens Küsnacht Küssnacht Lachen Lancy Langenthal Lausanne Lenzburg Liestal Locarno Losanna Lucerne Lugano
		Luzern Mägenwil Männedorf Martigny Meilen Mendrisio Meyrin Monthey Montreux Morges Muotathal Muttenz Neuchâtel Nyon Oensingen Olten Opfikon
		Payerne Pfäffikon Rapperswil Regensdorf Reinach Renens Risch Rolle Romanshorn Rotkreuz Rüti Saignelégier Sarnen
		Rüschlikon Schaffhausen Schindellegi Schlieren Schwerzenbach Schwyz Sion Solothurn Spiez Stäfa Stans Stettbach Sursee
		Thalwil Thun Thurgau Ticino Unterägeri Uster Uzwil Valais Vaud Vernier Vevey Visp Wallisellen Weinfelden
		Wetzikon Winterthur Wittenbach Wohlen Wollerau Yverdon Zofingen Zollikofen Zollikon Zug Zurigo`)) {
		places[p] = true
	}
	return places
}()

// Matching uses only the workplace and eligible areas. A bare regional
// code or a city with a foreign namesake needs additional disambiguation.
func swissLocation(text string) bool {
	has := func(terms ...string) bool {
		for _, term := range terms {
			if strings.Contains(text, " "+term+" ") {
				return true
			}
		}
		return false
	}
	for _, alias := range placeAliases["switzerland"] {
		if alias == "ch" || alias == "suisse" && has("suisse france") {
			continue
		}
		if has(alias) {
			return true
		}
	}
	if has("ch") && !has("chandigarh", "china", "shanghai", "india") {
		return true
	}
	if has("st gallen", "sankt gallen", "saint gall", "st moritz", "muri ag", "wil sg", "zurcher oberland") {
		return true
	}
	if has("geneva", "zurich", "zuerich", "bern", "berne") && !has("lake zurich", "lake geneva", "new bern", "geneva il", "geneva illinois", "geneva ny", "geneva new york", "geneva oh", "geneva ohio", "geneva al", "geneva fl", "zurich ontario", "zurich ks", "zurich mt", "usa", "united states") {
		return true
	}
	if has("baden", "cham", "eschenbach", "hochdorf") && !has("wurttemberg", "baden baden", "germany", "deutschland", "austria", "de", "at", "bayern", "bavaria") {
		return true
	}
	for token := range strings.FieldsSeq(text) {
		if swissPlaces[token] {
			return true
		}
	}
	return false
}
